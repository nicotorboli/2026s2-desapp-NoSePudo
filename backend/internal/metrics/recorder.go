package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// PrometheusRecorder implementa service.MetricsRecorder con contadores de
// eventos de negocio, nunca con un gauge que consulte la base: ese dato ya lo
// sirve el endpoint de analítica, que se consulta cuando alguien lo pide y no
// en cada scrape.
type PrometheusRecorder struct {
	ordersPlaced   *prometheus.CounterVec
	tradesExecuted prometheus.Counter
	rankingQueries prometheus.Counter
	syncRuns       *prometheus.CounterVec
}

func NewPrometheusRecorder(registry *prometheus.Registry) *PrometheusRecorder {
	return &PrometheusRecorder{
		ordersPlaced: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "market_orders_placed_total",
			Help: "Cantidad de órdenes colocadas en el mercado, por lado.",
		}, []string{"side"}),
		tradesExecuted: promauto.With(registry).NewCounter(prometheus.CounterOpts{
			Name: "market_trades_executed_total",
			Help: "Cantidad de operaciones ejecutadas en el mercado.",
		}),
		rankingQueries: promauto.With(registry).NewCounter(prometheus.CounterOpts{
			Name: "scoring_ranking_queries_total",
			Help: "Cantidad de consultas al ranking de jugadores.",
		}),
		syncRuns: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "sync_runs_total",
			Help: "Cantidad de corridas de sincronización, por tipo y resultado.",
		}, []string{"type", "result"}),
	}
}

func (r *PrometheusRecorder) OrderPlaced(side string) {
	r.ordersPlaced.WithLabelValues(side).Inc()
}

func (r *PrometheusRecorder) TradeExecuted(count int) {
	if count <= 0 {
		return
	}
	r.tradesExecuted.Add(float64(count))
}

func (r *PrometheusRecorder) RankingQueried() {
	r.rankingQueries.Inc()
}

func (r *PrometheusRecorder) SyncRunFinished(syncType string, failed bool) {
	result := "success"
	if failed {
		result = "failure"
	}
	r.syncRuns.WithLabelValues(syncType, result).Inc()
}
