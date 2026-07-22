package lab

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario/transaction/lostupdate"
)

type Service struct {
	runners map[string]scenario.Runner
}

func New(pool *pgxpool.Pool) *Service {
	runner := lostupdate.New(pool)
	return &Service{
		runners: map[string]scenario.Runner{
			runner.Metadata().ID: runner,
		},
	}
}

func (service *Service) Strategies(scenarioID string) ([]string, error) {
	metadata, ok := scenario.Lookup(scenarioID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", scenario.ErrUnknownScenario, scenarioID)
	}
	if metadata.Status != scenario.StatusImplemented {
		return nil, fmt.Errorf("%w: %s", scenario.ErrNotImplemented, scenarioID)
	}
	if runner, ok := service.runners[scenarioID]; ok {
		return append([]string(nil), runner.Strategies()...), nil
	}
	return append([]string(nil), metadata.Strategies...), nil
}

func (service *Service) Run(ctx context.Context, scenarioID, strategy string) (scenario.Result, error) {
	runner, err := service.runner(scenarioID)
	if err != nil {
		return scenario.Result{}, err
	}
	return runner.Run(ctx, strategy)
}

func (service *Service) runner(scenarioID string) (scenario.Runner, error) {
	metadata, ok := scenario.Lookup(scenarioID)
	if !ok {
		return nil, fmt.Errorf("%w: %s", scenario.ErrUnknownScenario, scenarioID)
	}
	if metadata.Status != scenario.StatusImplemented {
		return nil, fmt.Errorf("%w: %s", scenario.ErrNotImplemented, scenarioID)
	}
	runner, ok := service.runners[scenarioID]
	if !ok {
		return nil, fmt.Errorf("runner registration missing for implemented scenario %s", scenarioID)
	}
	return runner, nil
}
