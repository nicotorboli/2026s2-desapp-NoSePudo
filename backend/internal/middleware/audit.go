package middleware

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/logger"
)

const anonymousActor = "anonymous"

// redactedParamValue reemplaza el valor de un query param que no está en la
// lista blanca: la clave se audita igual, el valor nunca.
const redactedParamValue = "<omitted>"

// auditableParams es la lista blanca de query params que la auditoría puede
// registrar con su valor real. Lo que no está acá se loguea sólo por su
// clave, para que un param nuevo no filtre su valor por defecto. Tomada de
// los query params que la API realmente usa (dto.PlayerFilterDesdeQuery,
// controller/scoring.go, controller/market.go, controller/sync.go).
var auditableParams = map[string]struct{}{
	"league":          {},
	"club":            {},
	"position":        {},
	"search":          {},
	"page":            {},
	"limit":           {},
	"includeInactive": {},
	"sort":            {},
	"offset":          {},
	"market":          {},
	"playerId":        {},
	"date":            {},
	"type":            {},
}

type Audit struct{}

func NewAudit() *Audit { return &Audit{} }

// Log registra cada invocación a un servicio publicado: quién la hizo, qué
// operación fue, con qué parámetros, qué resultado tuvo y cuánto tardó. Va
// antes del switch de AccessLevel en chainFor, así corre con el actor ya
// publicado por Authentication cuando la ruta lo exige.
func (a *Audit) Log(operation string) Decorator {
	return func(next httphandler.Endpoint) httphandler.Endpoint {
		return func(w http.ResponseWriter, req *http.Request) error {
			start := time.Now()
			wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

			err := next(wrapped, req)

			ctx := req.Context()
			args := []any{
				"operation", operation,
				"method", req.Method,
				"path", req.URL.Path,
				"params", auditParams(req.URL.Query()),
				"status", auditStatus(err, wrapped.statusCode),
				"failed", err != nil,
				"duration_ms", time.Since(start).Milliseconds(),
			}

			// authentication.go ya decora el logger del contexto con "actor"
			// cuando hay credencial. Repetirlo acá duplicaría la clave en el
			// mismo record, porque slog no deduplica atributos. Sólo se
			// agrega cuando no hay actor publicado.
			if _, authenticated := ActorFromContext(ctx); !authenticated {
				args = append(args, "actor", anonymousActor)
			}

			logger.FromContext(ctx).Info("service invoked", args...)

			return err
		}
	}
}

// auditParams filtra los query params contra la lista blanca: los permitidos
// se loguean con su valor, el resto sólo con la clave.
func auditParams(query url.Values) map[string]string {
	params := make(map[string]string, len(query))
	for key, values := range query {
		if _, allowed := auditableParams[key]; allowed {
			params[key] = values[0]
			continue
		}
		params[key] = redactedParamValue
	}
	return params
}

// auditStatus deriva el mismo status que httphandler.Wrap va a escribir, sin
// que Wrap tenga que exponer nada nuevo: un APIError expone su propio código,
// cualquier otro error no manejado se traduce a 500, y sin error el status es
// el que ya escribió el endpoint (capturado por el responseWriter envuelto).
func auditStatus(err error, written int) int {
	if err == nil {
		return written
	}
	if apiErr, ok := errors.AsType[httphandler.APIError](err); ok {
		return apiErr.StatusCode()
	}
	return http.StatusInternalServerError
}
