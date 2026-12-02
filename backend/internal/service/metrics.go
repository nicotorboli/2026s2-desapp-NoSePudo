package service

// MetricsRecorder son los eventos de negocio que el service sabe que
// ocurrieron. El nombre de cada método es el evento, no la métrica: cómo se
// cuenta queda del lado de la implementación, afuera de este paquete.
type MetricsRecorder interface {
	OrderPlaced(side string)
	TradeExecuted(count int)
	RankingQueried()
	SyncRunFinished(syncType string, failed bool)
}

// noopMetricsRecorder es el valor por defecto cuando no se cablea un
// MetricsRecorder real: evita sembrar un chequeo de nil en cada call site.
type noopMetricsRecorder struct{}

func (noopMetricsRecorder) OrderPlaced(side string)                      {}
func (noopMetricsRecorder) TradeExecuted(count int)                      {}
func (noopMetricsRecorder) RankingQueried()                              {}
func (noopMetricsRecorder) SyncRunFinished(syncType string, failed bool) {}
