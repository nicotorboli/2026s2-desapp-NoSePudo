package ops_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/server/ops"
)

// alwaysUp y alwaysDown son los dos HealthCheck que ejercitan /health/ready.
func alwaysUp(context.Context) error   { return nil }
func alwaysDown(context.Context) error { return errors.New("la base no responde") }

var neverCalled ops.HealthCheck = func(context.Context) error {
	panic("no debería invocarse el chequeo de salud")
}

func noopMetrics() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func serve(t *testing.T, mount http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	mount.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return recorder
}

// Escenario: /health/live responde 200 siempre, sin invocar ningún chequeo —
// "vivo" no depende de la base.
func TestLiveRespondsUpWithoutInvokingTheCheck(t *testing.T) {
	mount := ops.Mount(neverCalled, noopMetrics(), http.NotFoundHandler())

	recorder := serve(t, mount, "/health/live")

	if recorder.Code != http.StatusOK {
		t.Errorf("status = %d, se esperaba 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != `{"status":"UP"}`+"\n" {
		t.Errorf("body = %q", body)
	}
}

// Escenario: /health/ready refleja al HealthCheck cuando la dependencia está bien.
func TestReadyRespondsUpWhenTheCheckSucceeds(t *testing.T) {
	mount := ops.Mount(alwaysUp, noopMetrics(), http.NotFoundHandler())

	recorder := serve(t, mount, "/health/ready")

	if recorder.Code != http.StatusOK {
		t.Errorf("status = %d, se esperaba 200", recorder.Code)
	}
}

// Escenario: /health/ready refleja al HealthCheck cuando la dependencia falla.
func TestReadyRespondsDownWhenTheCheckFails(t *testing.T) {
	mount := ops.Mount(alwaysDown, noopMetrics(), http.NotFoundHandler())

	recorder := serve(t, mount, "/health/ready")

	if recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, se esperaba 503", recorder.Code)
	}
	if body := recorder.Body.String(); body != `{"status":"DOWN"}`+"\n" {
		t.Errorf("body = %q", body)
	}
}

// Escenario: /health es alias de /health/ready, no un tercer semántico.
func TestHealthIsAnAliasOfReady(t *testing.T) {
	up := ops.Mount(alwaysUp, noopMetrics(), http.NotFoundHandler())
	if recorder := serve(t, up, "/health"); recorder.Code != http.StatusOK {
		t.Errorf("status = %d, se esperaba 200", recorder.Code)
	}

	down := ops.Mount(alwaysDown, noopMetrics(), http.NotFoundHandler())
	if recorder := serve(t, down, "/health"); recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, se esperaba 503", recorder.Code)
	}
}

// Escenario: cualquier otra ruta cae a next sin tocarse.
func TestAnyOtherPathFallsThroughToNext(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusTeapot)
	})

	mount := ops.Mount(neverCalled, noopMetrics(), next)

	recorder := serve(t, mount, "/players")

	if !reached {
		t.Error("next no corrió")
	}
	if recorder.Code != http.StatusTeapot {
		t.Errorf("status = %d, se esperaba el que puso next", recorder.Code)
	}
}

// Escenario: /metrics delega en el handler de Prometheus que se le pasó.
func TestMetricsDelegatesToThePassedHandler(t *testing.T) {
	served := false
	metrics := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served = true
		w.WriteHeader(http.StatusOK)
	})

	mount := ops.Mount(neverCalled, metrics, http.NotFoundHandler())

	serve(t, mount, "/metrics")

	if !served {
		t.Error("el handler de métricas no corrió")
	}
}
