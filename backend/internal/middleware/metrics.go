package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// unmatchedRoute es el label que se usa cuando la petición no matcheó ninguna
// ruta de la tabla. Tiene que ser una constante y nunca r.URL.Path: si no,
// cualquiera que pegue a paths al azar abre una serie de Prometheus nueva por
// path y el registry crece sin techo.
const unmatchedRoute = "unmatched"

// Metrics envuelve el mux de negocio completo (ver Observe), no cada ruta por
// separado: así cuenta también los 404 y 405, que una instrumentación
// por-ruta no ve nunca porque nadie registró un handler para esa ruta.
type Metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

func NewMetrics(registry *prometheus.Registry) *Metrics {
	return &Metrics{
		requests: promauto.With(registry).NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Cantidad de peticiones HTTP, por método, ruta y status.",
		}, []string{"method", "route", "status"}),
		duration: promauto.With(registry).NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds",
			Help: "Duración de las peticiones HTTP, por método y ruta.",
		}, []string{"method", "route"}),
		inFlight: promauto.With(registry).NewGauge(prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "Peticiones HTTP que se están procesando en este momento.",
		}),
	}
}

// Observe envuelve el mux entero. ServeMux.ServeHTTP asigna r.Pattern sobre el
// mismo *http.Request antes de invocar al handler, así que después de que
// next.ServeHTTP retorna, r.Pattern ya tiene el patrón que matcheó (ej.
// "GET /players/{id}", nunca el path concreto, para no explotar la
// cardinalidad). Si no matcheó nada, viene vacío y se usa unmatchedRoute.
func (m *Metrics) Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.inFlight.Inc()
		defer m.inFlight.Dec()

		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		route := r.Pattern
		if route == "" {
			route = unmatchedRoute
		}

		m.requests.WithLabelValues(r.Method, route, strconv.Itoa(wrapped.statusCode)).Inc()
		m.duration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}
