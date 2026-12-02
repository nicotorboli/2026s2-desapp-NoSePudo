package dto_test

import (
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

func TestAnalyticsResponseDesdeModeloMapeaLosCamposDeMarket(t *testing.T) {
	snapshot := model.AnalyticsSnapshot{
		Market: model.MarketAnalytics{
			TotalVolume:          model.CreditsFromUnits(100),
			Volume24h:            model.CreditsFromUnits(10),
			CreditsInCirculation: model.CreditsFromUnits(5000),
			TotalTrades:          42,
			Trades24h:            3,
			OrdersByStatus:       map[model.OrderStatus]int64{model.StatusFilled: 10, model.StatusPending: 2},
			OrdersBySide:         map[model.OrderSide]int64{model.SideBuy: 6, model.SideSell: 6},
		},
	}

	market := dto.AnalyticsResponseDesdeModelo(snapshot).Market

	if market.TotalVolume != "100.0000" {
		t.Errorf("market.totalVolume = %q", market.TotalVolume)
	}
	if market.Volume24h != "10.0000" {
		t.Errorf("market.volume24h = %q", market.Volume24h)
	}
	if market.CreditsInCirculation != "5000.0000" {
		t.Errorf("market.creditsInCirculation = %q", market.CreditsInCirculation)
	}
	if market.TotalTrades != 42 || market.Trades24h != 3 {
		t.Errorf("totalTrades/trades24h = %d/%d", market.TotalTrades, market.Trades24h)
	}
	if market.OrdersByStatus["FILLED"] != 10 || market.OrdersByStatus["PENDING"] != 2 {
		t.Errorf("ordersByStatus = %+v", market.OrdersByStatus)
	}
	if market.OrdersBySide["BUY"] != 6 || market.OrdersBySide["SELL"] != 6 {
		t.Errorf("ordersBySide = %+v", market.OrdersBySide)
	}
}

func TestAnalyticsResponseDesdeModeloMapeaLosCamposDeScoring(t *testing.T) {
	activatedAt := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)

	snapshot := model.AnalyticsSnapshot{
		Scoring: model.ScoringAnalytics{
			HasActiveStrategy:         true,
			ActiveStrategyID:          7,
			ActiveStrategyActivatedAt: activatedAt,
			ScoreDistribution:         []int64{1, 2, 3},
		},
	}

	scoring := dto.AnalyticsResponseDesdeModelo(snapshot).Scoring

	if scoring.ActiveStrategyID == nil || *scoring.ActiveStrategyID != 7 {
		t.Errorf("activeStrategyId = %v", scoring.ActiveStrategyID)
	}
	if scoring.ActiveStrategyActivatedAt == nil || *scoring.ActiveStrategyActivatedAt != activatedAt.Format(time.RFC3339) {
		t.Errorf("activeStrategyActivatedAt = %v", scoring.ActiveStrategyActivatedAt)
	}
	if len(scoring.ScoreDistribution) != 3 {
		t.Errorf("scoreDistribution = %+v", scoring.ScoreDistribution)
	}
}

func TestAnalyticsResponseDesdeModeloMapeaLosCamposDePlayers(t *testing.T) {
	lastRunAt := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)

	snapshot := model.AnalyticsSnapshot{
		Players: model.PlayerAnalytics{
			ActivePlayers: 123,
			LastSyncRuns: []model.SyncRunSummary{
				{Type: model.SyncTypePlayers, LastRunAt: lastRunAt},
			},
		},
	}

	players := dto.AnalyticsResponseDesdeModelo(snapshot).Players

	if players.ActivePlayers != 123 {
		t.Errorf("activePlayers = %d", players.ActivePlayers)
	}
	if len(players.LastSyncRuns) != 1 || players.LastSyncRuns[0].Type != "players" {
		t.Errorf("lastSyncRuns = %+v", players.LastSyncRuns)
	}
}

func TestAnalyticsResponseDesdeModeloPlataformaVaciaNiNilNiPanic(t *testing.T) {
	response := dto.AnalyticsResponseDesdeModelo(model.AnalyticsSnapshot{})

	if response.Market.OrdersByStatus == nil {
		t.Error("ordersByStatus no debería ser nil para una plataforma vacía")
	}
	if response.Market.OrdersBySide == nil {
		t.Error("ordersBySide no debería ser nil para una plataforma vacía")
	}
	if response.Scoring.ScoreDistribution == nil {
		t.Error("scoreDistribution no debería ser nil para una plataforma vacía")
	}
	if response.Scoring.ActiveStrategyID != nil {
		t.Errorf("activeStrategyId = %v, se esperaba nil sin estrategia activada", response.Scoring.ActiveStrategyID)
	}
	if response.Scoring.ActiveStrategyActivatedAt != nil {
		t.Errorf("activeStrategyActivatedAt = %v, se esperaba nil sin estrategia activada", response.Scoring.ActiveStrategyActivatedAt)
	}
	if response.Players.LastSyncRuns == nil {
		t.Error("lastSyncRuns no debería ser nil para una plataforma vacía")
	}
	if response.Market.TotalVolume != "0.0000" {
		t.Errorf("totalVolume = %q, se esperaba 0.0000", response.Market.TotalVolume)
	}
}
