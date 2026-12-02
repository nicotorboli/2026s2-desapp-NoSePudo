package model

import "time"

const AnalyticsScoreDistributionBuckets = 10

type MarketAnalytics struct {
	OrdersByStatus       map[OrderStatus]int64
	OrdersBySide         map[OrderSide]int64
	TotalVolume          Credits
	Volume24h            Credits
	CreditsInCirculation Credits
	TotalTrades          int64
	Trades24h            int64
}

type ScoringAnalytics struct {
	ActiveStrategyActivatedAt time.Time
	ScoreDistribution         []int64
	ActiveStrategyID          int
	HasActiveStrategy         bool
}

type SyncRunSummary struct {
	LastRunAt time.Time
	Type      SyncType
}

type PlayerAnalytics struct {
	LastSyncRuns  []SyncRunSummary
	ActivePlayers int64
}

type AnalyticsSnapshot struct {
	Players PlayerAnalytics
	Scoring ScoringAnalytics
	Market  MarketAnalytics
}
