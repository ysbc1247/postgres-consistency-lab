//go:build integration

package api_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/api"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
)

func TestSSEReplaysInOrderFromLastEventID(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	runtime := platform.New(pool)
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = runtime.Close(shutdown)
		pool.Close()
	}()

	first, err := runtime.Control.Publish(ctx, "", "", "test.sse.first", map[string]int{"order": 1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := runtime.Control.Publish(ctx, "", "", "test.sse.second", map[string]int{"order": 2})
	if err != nil {
		t.Fatal(err)
	}
	var eventIDs []int64
	defer func() {
		for _, id := range eventIDs {
			_, _ = pool.Exec(context.Background(), `delete from lab_control.experiment_events where event_id = $1`, id)
		}
	}()
	eventIDs = append(eventIDs, first.ID, second.ID)

	server := httptest.NewServer(api.NewPlatformServer(runtime, slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer server.Close()
	replayed := readSSEEvent(t, ctx, server.URL, first.ID)
	if replayed.id != second.ID || replayed.eventType != "test.sse.second" {
		t.Fatalf("first reconnect event = %+v, want id=%d", replayed, second.ID)
	}

	third, err := runtime.Control.Publish(ctx, "", "", "test.sse.third", map[string]int{"order": 3})
	if err != nil {
		t.Fatal(err)
	}
	eventIDs = append(eventIDs, third.ID)
	reconnected := readSSEEvent(t, ctx, server.URL, second.ID)
	if reconnected.id != third.ID || reconnected.eventType != "test.sse.third" {
		t.Fatalf("second reconnect event = %+v, want id=%d", reconnected, third.ID)
	}
}

type sseEvent struct {
	id        int64
	eventType string
}

func readSSEEvent(t *testing.T, parent context.Context, baseURL string, lastEventID int64) sseEvent {
	t.Helper()
	requestCtx, cancel := context.WithCancel(parent)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, baseURL+"/api/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Last-Event-ID", strconv.FormatInt(lastEventID, 10))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("SSE status=%d", response.StatusCode)
	}

	event := sseEvent{}
	reader := bufio.NewReader(response.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if event.id == 0 {
				t.Fatal("SSE record did not include an ID")
			}
			return event
		}
		if value, found := strings.CutPrefix(line, "id: "); found {
			event.id, err = strconv.ParseInt(value, 10, 64)
			if err != nil {
				t.Fatal(fmt.Errorf("parse SSE ID: %w", err))
			}
		}
		if value, found := strings.CutPrefix(line, "event: "); found {
			event.eventType = value
		}
	}
}
