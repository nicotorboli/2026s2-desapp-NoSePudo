package middleware_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Escenario: un request a una ruta que matcheó se cuenta con el patrón de la
// ruta como label, no con el path concreto.
func TestMetricsCountsAMatchedRouteByItsPattern(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := middleware.NewMetrics(registry)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /players/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	instrumented := metrics.Observe(mux)
	instrumented.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/players/7", nil))

	got := counterValue(t, registry, "http_requests_total", map[string]string{
		"method": "GET", "route": "GET /players/{id}", "status": "200",
	})
	if got != 1 {
		t.Errorf("http_requests_total = %v, se esperaba 1", got)
	}
}

// Escenario: un request que no matchea ninguna ruta se cuenta con el label
// constante "unmatched", nunca con el path crudo, para no explotar la
// cardinalidad.
func TestMetricsCountsAnUnmatchedRouteAsUnmatched(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := middleware.NewMetrics(registry)

	mux := http.NewServeMux()

	instrumented := metrics.Observe(mux)
	instrumented.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/no-existe", nil))

	got := counterValue(t, registry, "http_requests_total", map[string]string{
		"method": "GET", "route": "unmatched", "status": "404",
	})
	if got != 1 {
		t.Errorf("http_requests_total = %v, se esperaba 1", got)
	}
}

// Escenario: un endpoint que devuelve un APIError se cuenta con el status que
// ese error declara, porque Metrics envuelve a httphandler.Wrap y ve el
// status final que éste ya escribió.
func TestMetricsCountsTheStatusWrittenByAnAPIError(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := middleware.NewMetrics(registry)

	endpoint := func(http.ResponseWriter, *http.Request) error {
		return httphandler.NewError(http.StatusBadRequest, "parámetro inválido", nil)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /players", httphandler.Wrap(endpoint, discardLogger()))

	instrumented := metrics.Observe(mux)
	instrumented.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/players", nil))

	got := counterValue(t, registry, "http_requests_total", map[string]string{
		"method": "GET", "route": "GET /players", "status": "400",
	})
	if got != 1 {
		t.Errorf("http_requests_total = %v, se esperaba 1", got)
	}
}

// counterValue busca, dentro de lo que gatherea el registry, el CounterVec
// name con exactamente esos labels, y devuelve su valor.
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
