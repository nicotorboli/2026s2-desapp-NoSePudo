package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

type mockAnalyticsRepository struct {
	snapshotFn func(ctx context.Context) (model.AnalyticsSnapshot, error)
}

func (m *mockAnalyticsRepository) Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error) {
	if m.snapshotFn != nil {
		return m.snapshotFn(ctx)
	}
	return model.AnalyticsSnapshot{}, nil
}

func TestAnalyticsServiceSnapshotDevuelveElArmadoDelRepository(t *testing.T) {
	want := model.AnalyticsSnapshot{
		Market:  model.MarketAnalytics{TotalTrades: 5},
		Scoring: model.ScoringAnalytics{HasActiveStrategy: true, ActiveStrategyID: 1},
		Players: model.PlayerAnalytics{ActivePlayers: 10},
	}
	repo := &mockAnalyticsRepository{
		snapshotFn: func(ctx context.Context) (model.AnalyticsSnapshot, error) {
			return want, nil
		},
	}

	svc := service.NewAnalyticsService(repo)

	got, err := svc.Snapshot(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("snapshot = %+v, se esperaba %+v", got, want)
	}
}

func TestAnalyticsServiceSnapshotPropagaElErrorDelRepository(t *testing.T) {
	repoErr := errors.New("la base no responde")
	repo := &mockAnalyticsRepository{
		snapshotFn: func(ctx context.Context) (model.AnalyticsSnapshot, error) {
			return model.AnalyticsSnapshot{}, repoErr
		},
	}

	svc := service.NewAnalyticsService(repo)

	_, err := svc.Snapshot(t.Context())
	if !errors.Is(err, repoErr) {
		t.Errorf("error = %v, se esperaba que envuelva %v", err, repoErr)
	}
}
