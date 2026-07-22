package actor

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Session struct {
	PID                  int32   `json:"pid"`
	ActorID              string  `json:"actorId,omitempty"`
	WorkloadID           string  `json:"workloadId,omitempty"`
	Managed              bool    `json:"managed"`
	ApplicationName      string  `json:"applicationName"`
	State                string  `json:"state"`
	BackendType          string  `json:"backendType"`
	WaitEventType        string  `json:"waitEventType,omitempty"`
	WaitEvent            string  `json:"waitEvent,omitempty"`
	TransactionAgeMillis int64   `json:"transactionAgeMillis,omitempty"`
	QueryAgeMillis       int64   `json:"queryAgeMillis,omitempty"`
	WaitDurationMillis   int64   `json:"waitDurationMillis,omitempty"`
	BlockerPIDs          []int32 `json:"blockerPids"`
	QueryPreview         string  `json:"queryPreview"`
}

type Lock struct {
	PID           int32  `json:"pid"`
	ActorID       string `json:"actorId,omitempty"`
	LockType      string `json:"lockType"`
	Mode          string `json:"mode"`
	Granted       bool   `json:"granted"`
	Relation      string `json:"relation,omitempty"`
	Page          *int32 `json:"page,omitempty"`
	Tuple         *int16 `json:"tuple,omitempty"`
	VirtualXID    string `json:"virtualXid,omitempty"`
	TransactionID string `json:"transactionId,omitempty"`
}

type WaitEdge struct {
	BlockerPID     int32  `json:"blockerPid"`
	BlockedPID     int32  `json:"blockedPid"`
	BlockerActorID string `json:"blockerActorId,omitempty"`
	BlockedActorID string `json:"blockedActorId,omitempty"`
	WaitEvent      string `json:"waitEvent,omitempty"`
	WaitMillis     int64  `json:"waitMillis"`
}

type LockSnapshot struct {
	CollectedAt time.Time  `json:"collectedAt"`
	Sessions    []Session  `json:"sessions"`
	Locks       []Lock     `json:"locks"`
	Edges       []WaitEdge `json:"edges"`
}

var whitespace = regexp.MustCompile(`\s+`)

func (manager *Manager) ObserveLocks(ctx context.Context) (LockSnapshot, error) {
	snapshot := LockSnapshot{CollectedAt: time.Now(), Sessions: make([]Session, 0), Locks: make([]Lock, 0), Edges: make([]WaitEdge, 0)}
	rows, err := manager.pool.Query(ctx, `
		select a.pid,
			coalesce(r.actor_id, ''),
			a.application_name,
			a.state,
			a.backend_type,
			coalesce(a.wait_event_type, ''),
			coalesce(a.wait_event, ''),
			case when a.xact_start is null then 0 else greatest(0, extract(epoch from (clock_timestamp() - a.xact_start)) * 1000)::bigint end,
			case when a.query_start is null then 0 else greatest(0, extract(epoch from (clock_timestamp() - a.query_start)) * 1000)::bigint end,
			pg_blocking_pids(a.pid),
			coalesce(a.query, '')
		from pg_stat_activity a
		left join lab_control.actors r on r.backend_pid = a.pid
			and r.cleanup_state = 'active' and r.state in ('open', 'in_transaction', 'holding', 'failed')
		where a.datname = current_database() and a.pid <> pg_backend_pid()
		order by a.pid
	`)
	if err != nil {
		return LockSnapshot{}, fmt.Errorf("inspect PostgreSQL activity: %w", err)
	}
	actorByPID := make(map[int32]string)
	for rows.Next() {
		var session Session
		var blockers []int32
		var query string
		if err := rows.Scan(&session.PID, &session.ActorID, &session.ApplicationName, &session.State,
			&session.BackendType, &session.WaitEventType, &session.WaitEvent,
			&session.TransactionAgeMillis, &session.QueryAgeMillis, &blockers, &query); err != nil {
			rows.Close()
			return LockSnapshot{}, fmt.Errorf("scan PostgreSQL activity: %w", err)
		}
		session.Managed = session.ActorID != "" || strings.HasPrefix(session.ApplicationName, "pcl/workload/")
		session.BlockerPIDs = blockers
		if session.WaitEvent != "" {
			session.WaitDurationMillis = session.QueryAgeMillis
		}
		session.QueryPreview = sanitizeQuery(query)
		if strings.HasPrefix(session.ApplicationName, "pcl/workload/") {
			parts := strings.Split(session.ApplicationName, "/")
			if len(parts) >= 3 {
				session.WorkloadID = parts[2]
			}
		}
		if session.ActorID != "" {
			actorByPID[session.PID] = session.ActorID
		}
		snapshot.Sessions = append(snapshot.Sessions, session)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return LockSnapshot{}, err
	}
	rows.Close()

	for _, session := range snapshot.Sessions {
		for _, blocker := range session.BlockerPIDs {
			snapshot.Edges = append(snapshot.Edges, WaitEdge{
				BlockerPID: blocker, BlockedPID: session.PID,
				BlockerActorID: actorByPID[blocker], BlockedActorID: session.ActorID,
				WaitEvent: session.WaitEvent, WaitMillis: session.WaitDurationMillis,
			})
		}
	}

	lockRows, err := manager.pool.Query(ctx, `
		select l.pid, coalesce(r.actor_id, ''), l.locktype, l.mode, l.granted,
			coalesce(l.relation::regclass::text, ''), l.page, l.tuple,
			coalesce(l.virtualxid, ''), coalesce(l.transactionid::text, '')
		from pg_locks l
		left join lab_control.actors r on r.backend_pid = l.pid
			and r.cleanup_state = 'active' and r.state in ('open', 'in_transaction', 'holding', 'failed')
		join pg_stat_activity a on a.pid = l.pid and a.datname = current_database()
		where r.actor_id is not null or a.application_name like 'pcl/workload/%' or not l.granted
		order by l.granted, l.pid, l.locktype, l.mode
	`)
	if err != nil {
		return LockSnapshot{}, fmt.Errorf("inspect PostgreSQL locks: %w", err)
	}
	defer lockRows.Close()
	for lockRows.Next() {
		var lock Lock
		if err := lockRows.Scan(&lock.PID, &lock.ActorID, &lock.LockType, &lock.Mode, &lock.Granted,
			&lock.Relation, &lock.Page, &lock.Tuple, &lock.VirtualXID, &lock.TransactionID); err != nil {
			return LockSnapshot{}, fmt.Errorf("scan PostgreSQL lock: %w", err)
		}
		snapshot.Locks = append(snapshot.Locks, lock)
	}
	return snapshot, lockRows.Err()
}

func sanitizeQuery(query string) string {
	query = whitespace.ReplaceAllString(strings.TrimSpace(query), " ")
	if len(query) > 240 {
		query = query[:240] + "…"
	}
	return query
}
