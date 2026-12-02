package repository

import (
	"context"
	"fmt"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type AnalyticsDAO interface {
	TradeVolume(ctx context.Context) (model.MarketAnalytics, error)
	OrdersByStatus(ctx context.Context) (map[model.OrderStatus]int64, error)
	OrdersBySide(ctx context.Context) (map[model.OrderSide]int64, error)
	CreditsInCirculation(ctx context.Context) (model.Credits, error)
	ActivePlayers(ctx context.Context) (int64, error)
	ScoreDistribution(ctx context.Context, buckets int) ([]int64, error)
	ActiveStrategy(ctx context.Context) (model.StrategyActivation, bool, error)
	LastSyncRuns(ctx context.Context) ([]model.SyncRunSummary, error)
}

type AnalyticsRepository struct {
	dao AnalyticsDAO
}

func NewAnalyticsRepository(analyticsDAO AnalyticsDAO) *AnalyticsRepository {
	return &AnalyticsRepository{dao: analyticsDAO}
}

func (r *AnalyticsRepository) Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error) {
	market, err := r.marketAnalytics(ctx)
	if err != nil {
		return model.AnalyticsSnapshot{}, err
	}

	scoring, err := r.scoringAnalytics(ctx)
	if err != nil {
		return model.AnalyticsSnapshot{}, err
	}

	players, err := r.playerAnalytics(ctx)
	if err != nil {
		return model.AnalyticsSnapshot{}, err
	}

	return model.AnalyticsSnapshot{
		Market:  market,
		Scoring: scoring,
		Players: players,
	}, nil
}

func (r *AnalyticsRepository) marketAnalytics(ctx context.Context) (model.MarketAnalytics, error) {
	analytics, err := r.dao.TradeVolume(ctx)
	if err != nil {
		return model.MarketAnalytics{}, fmt.Errorf("repository calcular el volumen operado: %w", err)
	}

	analytics.OrdersByStatus, err = r.dao.OrdersByStatus(ctx)
	if err != nil {
		return model.MarketAnalytics{}, fmt.Errorf("repository contar órdenes por estado: %w", err)
	}

	analytics.OrdersBySide, err = r.dao.OrdersBySide(ctx)
	if err != nil {
		return model.MarketAnalytics{}, fmt.Errorf("repository contar órdenes por lado: %w", err)
	}

	analytics.CreditsInCirculation, err = r.dao.CreditsInCirculation(ctx)
	if err != nil {
		return model.MarketAnalytics{}, fmt.Errorf("repository sumar los créditos en circulación: %w", err)
	}

	return analytics, nil
}

func (r *AnalyticsRepository) scoringAnalytics(ctx context.Context) (model.ScoringAnalytics, error) {
	distribution, err := r.dao.ScoreDistribution(ctx, model.AnalyticsScoreDistributionBuckets)
	if err != nil {
		return model.ScoringAnalytics{}, fmt.Errorf("repository calcular la distribución de scores: %w", err)
	}

	activation, found, err := r.dao.ActiveStrategy(ctx)
	if err != nil {
		return model.ScoringAnalytics{}, fmt.Errorf("repository obtener la estrategia activa: %w", err)
	}

	scoring := model.ScoringAnalytics{ScoreDistribution: distribution}
	if found {
		scoring.HasActiveStrategy = true
		scoring.ActiveStrategyID = activation.StrategyID
		scoring.ActiveStrategyActivatedAt = activation.ActivatedAt
	}

	return scoring, nil
}

func (r *AnalyticsRepository) playerAnalytics(ctx context.Context) (model.PlayerAnalytics, error) {
	activePlayers, err := r.dao.ActivePlayers(ctx)
	if err != nil {
		return model.PlayerAnalytics{}, fmt.Errorf("repository contar jugadores activos: %w", err)
	}

	lastSyncRuns, err := r.dao.LastSyncRuns(ctx)
	if err != nil {
		return model.PlayerAnalytics{}, fmt.Errorf("repository obtener la última corrida por tipo: %w", err)
	}

	return model.PlayerAnalytics{
		ActivePlayers: activePlayers,
		LastSyncRuns:  lastSyncRuns,
	}, nil
}
