// Package ops expone los endpoints de operación del servicio (health,
// métricas Prometheus) — el equivalente a Actuator en este stack. Vive
// deliberadamente fuera de routes()/buildMux, igual que server/docs: no son
// endpoints de negocio, no declaran AccessLevel, y por eso no se auditan ni
// se cuentan en sus propias métricas.
package ops

import (
	"context"
	"net/http"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
)

const (
	livePath    = "/health/live"
	readyPath   = "/health/ready"
	aliasPath   = "/health"
	metricsPath = "/metrics"
)

// readyTimeout acota cuánto puede tardar el chequeo de salud antes de
// reportar el servicio como no listo: un chequeo que cuelga es un chequeo
// fallado.
const readyTimeout = 2 * time.Second

// HealthCheck comprueba una dependencia crítica del servicio (típicamente la
// base). Es una función y no *sql.DB para no filtrar la dependencia de
// persistencia a este paquete.
type HealthCheck func(ctx context.Context) error

// Mount antepone /health/live, /health/ready, /health y /metrics a next:
// todo lo demás cae sin tocarse.
//
// live y ready son preguntas distintas: si la base se cae, el proceso Go
// sigue vivo y sirviendo. Colapsarlas en un único /health que devuelve DOWN
// hace que un orquestador (Docker/Kubernetes) reinicie un proceso sano.
// /health es alias de ready, no un tercer semántico.
func Mount(ready HealthCheck, metrics http.Handler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case livePath:
			serveStatus(w, http.StatusOK, "UP")
		case readyPath, aliasPath:
			serveReady(ready, w, r)
		case metricsPath:
			metrics.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func serveReady(ready HealthCheck, w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()

	if err := ready(ctx); err != nil {
		serveStatus(w, http.StatusServiceUnavailable, "DOWN")
		return
	}

	serveStatus(w, http.StatusOK, "UP")
}

func serveStatus(w http.ResponseWriter, code int, status string) {
	_ = httphandler.Encode(w, code, map[string]string{"status": status})
}
