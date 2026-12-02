package dto

import (
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type SyncRunSummaryResponse struct {
	Type      string `json:"type"`
	LastRunAt string `json:"lastRunAt"`
}

type MarketAnalyticsResponse struct {
	OrdersByStatus       map[string]int64 `json:"ordersByStatus"`
	OrdersBySide         map[string]int64 `json:"ordersBySide"`
	TotalVolume          string           `json:"totalVolume"`
	Volume24h            string           `json:"volume24h"`
	CreditsInCirculation string           `json:"creditsInCirculation"`
	TotalTrades          int64            `json:"totalTrades"`
	Trades24h            int64            `json:"trades24h"`
}

type ScoringAnalyticsResponse struct {
	ActiveStrategyID          *int    `json:"activeStrategyId"`
	ActiveStrategyActivatedAt *string `json:"activeStrategyActivatedAt"`
	ScoreDistribution         []int64 `json:"scoreDistribution"`
}

type PlayerAnalyticsResponse struct {
	LastSyncRuns  []SyncRunSummaryResponse `json:"lastSyncRuns"`
	ActivePlayers int64                    `json:"activePlayers"`
}

type AnalyticsResponse struct {
	Market  MarketAnalyticsResponse  `json:"market"`
	Scoring ScoringAnalyticsResponse `json:"scoring"`
	Players PlayerAnalyticsResponse  `json:"players"`
}

func AnalyticsResponseDesdeModelo(snapshot model.AnalyticsSnapshot) AnalyticsResponse {
	return AnalyticsResponse{
		Market:  marketAnalyticsDesdeModelo(snapshot.Market),
		Scoring: scoringAnalyticsDesdeModelo(snapshot.Scoring),
		Players: playerAnalyticsDesdeModelo(snapshot.Players),
	}
}

func marketAnalyticsDesdeModelo(market model.MarketAnalytics) MarketAnalyticsResponse {
	ordersByStatus := make(map[string]int64, len(market.OrdersByStatus))
	for status, count := range market.OrdersByStatus {
		ordersByStatus[string(status)] = count
	}

	ordersBySide := make(map[string]int64, len(market.OrdersBySide))
	for side, count := range market.OrdersBySide {
		ordersBySide[string(side)] = count
	}

	return MarketAnalyticsResponse{
		TotalVolume:          CreditsADecimal(market.TotalVolume),
		Volume24h:            CreditsADecimal(market.Volume24h),
		CreditsInCirculation: CreditsADecimal(market.CreditsInCirculation),
		OrdersByStatus:       ordersByStatus,
		OrdersBySide:         ordersBySide,
		TotalTrades:          market.TotalTrades,
		Trades24h:            market.Trades24h,
	}
}

func scoringAnalyticsDesdeModelo(scoring model.ScoringAnalytics) ScoringAnalyticsResponse {
	distribution := scoring.ScoreDistribution
	if distribution == nil {
		distribution = []int64{}
	}

	response := ScoringAnalyticsResponse{ScoreDistribution: distribution}
	if scoring.HasActiveStrategy {
		strategyID := scoring.ActiveStrategyID
		response.ActiveStrategyID = &strategyID

		activatedAt := scoring.ActiveStrategyActivatedAt.Format(time.RFC3339)
		response.ActiveStrategyActivatedAt = &activatedAt
	}

	return response
}

func playerAnalyticsDesdeModelo(players model.PlayerAnalytics) PlayerAnalyticsResponse {
	lastSyncRuns := make([]SyncRunSummaryResponse, 0, len(players.LastSyncRuns))
	for _, run := range players.LastSyncRuns {
		lastSyncRuns = append(lastSyncRuns, SyncRunSummaryResponse{
			Type:      string(run.Type),
			LastRunAt: run.LastRunAt.Format(time.RFC3339),
		})
	}

	return PlayerAnalyticsResponse{
		ActivePlayers: players.ActivePlayers,
		LastSyncRuns:  lastSyncRuns,
	}
}
