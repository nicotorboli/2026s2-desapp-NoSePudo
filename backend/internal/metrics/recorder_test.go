package metrics_test

import (
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/metrics"
)

func TestOrderPlacedIncrementsTheCounterWithItsSideLabel(t *testing.T) {
	registry := prometheus.NewRegistry()
	recorder := metrics.NewPrometheusRecorder(registry)

	recorder.OrderPlaced("buy")
	recorder.OrderPlaced("buy")
	recorder.OrderPlaced("sell")

	if got := counterValue(t, registry, "market_orders_placed_total", map[string]string{"side": "buy"}); got != 2 {
		t.Errorf("market_orders_placed_total{side=buy} = %v, se esperaba 2", got)
	}
	if got := counterValue(t, registry, "market_orders_placed_total", map[string]string{"side": "sell"}); got != 1 {
		t.Errorf("market_orders_placed_total{side=sell} = %v, se esperaba 1", got)
	}
}

func TestTradeExecutedAddsTheGivenCount(t *testing.T) {
	registry := prometheus.NewRegistry()
	recorder := metrics.NewPrometheusRecorder(registry)

	recorder.TradeExecuted(0)
	if got := counterValue(t, registry, "market_trades_executed_total", nil); got != 0 {
		t.Errorf("market_trades_executed_total = %v, se esperaba 0", got)
	}

	recorder.TradeExecuted(3)
	if got := counterValue(t, registry, "market_trades_executed_total", nil); got != 3 {
		t.Errorf("market_trades_executed_total = %v, se esperaba 3", got)
	}
}

func TestRankingQueriedIncrementsTheCounter(t *testing.T) {
	registry := prometheus.NewRegistry()
	recorder := metrics.NewPrometheusRecorder(registry)

	recorder.RankingQueried()
	recorder.RankingQueried()

	if got := counterValue(t, registry, "scoring_ranking_queries_total", nil); got != 2 {
		t.Errorf("scoring_ranking_queries_total = %v, se esperaba 2", got)
	}
}

func TestSyncRunFinishedLabelsSuccessOrFailure(t *testing.T) {
	registry := prometheus.NewRegistry()
	recorder := metrics.NewPrometheusRecorder(registry)

	recorder.SyncRunFinished("players", false)
	recorder.SyncRunFinished("players", true)
	recorder.SyncRunFinished("players", true)

	if got := counterValue(t, registry, "sync_runs_total", map[string]string{"type": "players", "result": "success"}); got != 1 {
		t.Errorf("sync_runs_total{result=success} = %v, se esperaba 1", got)
	}
	if got := counterValue(t, registry, "sync_runs_total", map[string]string{"type": "players", "result": "failure"}); got != 2 {
		t.Errorf("sync_runs_total{result=failure} = %v, se esperaba 2", got)
	}
}

func counterValue(t *testing.T, registry *prometheus.Registry, name string, labels map[string]string) float64 {
	t.Helper()

	families, err := registry.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, m := range family.GetMetric() {
			if metricMatchesLabels(m, labels) {
				return m.GetCounter().GetValue()
			}
		}
	}

	t.Fatalf("no se encontró %s con labels %v", name, labels)
	return 0
}

func metricMatchesLabels(m *dto.Metric, labels map[string]string) bool {
	if len(m.GetLabel()) != len(labels) {
		return false
	}
	for _, pair := range m.GetLabel() {
		if labels[pair.GetName()] != pair.GetValue() {
			return false
		}
	}
	return true
}
