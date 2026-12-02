package middleware_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/logger"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
)

// recordedLog es donde terminan los records: lo comparten capturingHandler y
// cualquier derivado que salga de su WithAttrs, así que un record logueado a
// través de un logger.With(...) también queda capturado acá.
type recordedLog struct {
	records []slog.Record
}

// capturingHandler guarda los records que se loguean para poder inspeccionar
// sus atributos, en vez de parsear la salida formateada. A diferencia de un
// no-op, WithAttrs tiene que propagar los atributos: Authentication publica
// el actor exactamente así, con logger.FromContext(ctx).With("actor", id), y
// si WithAttrs los descartara el actor nunca aparecería en ningún record.
type capturingHandler struct {
	log   *recordedLog
	attrs []slog.Attr
}

func newCapturingHandler() (*capturingHandler, *recordedLog) {
	log := &recordedLog{}
	return &capturingHandler{log: log}, log
}

func (h *capturingHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *capturingHandler) Handle(_ context.Context, r slog.Record) error {
	r.AddAttrs(h.attrs...)
	h.log.records = append(h.log.records, r)
	return nil
}

func (h *capturingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	combined := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	combined = append(combined, h.attrs...)
	combined = append(combined, attrs...)
	return &capturingHandler{log: h.log, attrs: combined}
}

func (h *capturingHandler) WithGroup(_ string) slog.Handler { return h }

// attrValues devuelve todas las apariciones de key en el record: slog no
// deduplica atributos, así que una clave repetida tiene que poder detectarse.
func attrValues(r slog.Record, key string) []slog.Value {
	var found []slog.Value
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == key {
			found = append(found, a.Value)
		}
		return true
	})
	return found
}

func attrValue(t *testing.T, r slog.Record, key string) slog.Value {
	t.Helper()
	values := attrValues(r, key)
	if len(values) != 1 {
		t.Fatalf("la clave %q aparece %d veces en el record, se esperaba 1", key, len(values))
	}
	return values[0]
}

// asAuthenticated envuelve next igual que Authentication.require: publica el
// actor en el contexto Y decora el logger del contexto con "actor" — las dos
// cosas a la vez, antes de delegar. Tiene que correr POR FUERA de Audit (como
// en chainFor, donde Authentication envuelve a audited) y DESPUÉS de que
// httphandler.Wrap ya puso el logger base en el contexto — si decorara antes
// de Wrap, Wrap lo pisaría, igual que pisaría cualquier logger que no venga
// de la cadena de decoradores real.
func asAuthenticated(id int64, next httphandler.Endpoint) httphandler.Endpoint {
	return func(w http.ResponseWriter, req *http.Request) error {
		ctx := middleware.WithActor(req.Context(), middleware.Actor{ID: id})
		ctx = logger.Into(ctx, logger.FromContext(ctx).With("actor", id))
		return next(w, req.WithContext(ctx))
	}
}

func serveAudited(t *testing.T, operation string, endpoint httphandler.Endpoint, path string, actorID *int64) *recordedLog {
	t.Helper()

	handler, log := newCapturingHandler()
	audited := middleware.NewAudit().Log(operation)(endpoint)
	if actorID != nil {
		audited = asAuthenticated(*actorID, audited)
	}
	wrapped := httphandler.Wrap(audited, slog.New(handler))

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	wrapped.ServeHTTP(httptest.NewRecorder(), request)

	return log
}

func serviceInvokedRecord(t *testing.T, log *recordedLog) slog.Record {
	t.Helper()

	for _, r := range log.records {
		if r.Message == "service invoked" {
			return r
		}
	}
	t.Fatal(`no se logueó "service invoked"`)
	return slog.Record{}
}

func okEndpoint(w http.ResponseWriter, _ *http.Request) error {
	return httphandler.Encode(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Escenario: con actor autenticado, "actor" aparece en el record exactamente
// una vez, con su ID — lo publica el logger que Authentication ya decoró, no
// Audit, que si lo re-emitiera duplicaría la clave (slog no deduplica).
func TestAuditLogsTheAuthenticatedActorExactlyOnce(t *testing.T) {
	actorID := int64(42)
	handler := serveAudited(t, "GET /players", okEndpoint, "/players?limit=10", &actorID)

	record := serviceInvokedRecord(t, handler)

	if v := attrValue(t, record, "operation"); v.String() != "GET /players" {
		t.Errorf("operation = %v, se esperaba GET /players", v)
	}
	if v := attrValue(t, record, "actor"); v.String() != "42" {
		t.Errorf("actor = %v, se esperaba 42", v)
	}
	if len(attrValues(record, "duration_ms")) != 1 {
		t.Error("falta duration_ms")
	}
}

// Escenario: sin actor publicado (ruta anónima) se loguea "anonymous" en vez
// de omitir el campo.
func TestAuditLogsAnonymousWithoutAnActor(t *testing.T) {
	handler := serveAudited(t, "GET /players", okEndpoint, "/players", nil)

	record := serviceInvokedRecord(t, handler)

	if v := attrValue(t, record, "actor"); v.String() != "anonymous" {
		t.Errorf("actor = %v, se esperaba anonymous", v)
	}
	if v := attrValue(t, record, "status"); v.Int64() != http.StatusOK {
		t.Errorf("status = %v, se esperaba 200", v)
	}
	if v := attrValue(t, record, "failed"); v.Bool() {
		t.Error("failed = true, se esperaba false")
	}
}

// Escenario: un endpoint que devuelve un APIError se audita con el status que
// ese error declara, no un genérico 500.
func TestAuditDerivesStatusFromAPIError(t *testing.T) {
	endpoint := func(http.ResponseWriter, *http.Request) error {
		return httphandler.NewError(http.StatusBadRequest, "parámetro inválido", nil)
	}

	handler := serveAudited(t, "GET /players", endpoint, "/players", nil)

	record := serviceInvokedRecord(t, handler)

	if v := attrValue(t, record, "status"); v.Int64() != http.StatusBadRequest {
		t.Errorf("status = %v, se esperaba 400", v)
	}
	if v := attrValue(t, record, "failed"); !v.Bool() {
		t.Error("failed = false, se esperaba true")
	}
}

// Escenario: un error que no es APIError se audita como 500, y la operación
// se audita igual aunque el endpoint falle.
func TestAuditDerivesInternalServerErrorFromABareError(t *testing.T) {
	endpoint := func(http.ResponseWriter, *http.Request) error {
		return errors.New("algo salió mal")
	}

	actorID := int64(7)
	handler := serveAudited(t, "POST /orders/buy", endpoint, "/orders/buy", &actorID)

	record := serviceInvokedRecord(t, handler)

	if v := attrValue(t, record, "status"); v.Int64() != http.StatusInternalServerError {
		t.Errorf("status = %v, se esperaba 500", v)
	}
	if v := attrValue(t, record, "actor"); v.String() != "7" {
		t.Errorf("actor = %v, se esperaba 7", v)
	}
}

// Escenario: de los query params, los de la lista blanca se loguean con su
// valor y los demás sólo con la clave — nunca con el valor real.
func TestAuditWhitelistsQueryParamsByKey(t *testing.T) {
	handler := serveAudited(t, "GET /players", okEndpoint, "/players?league=Premier+League&foo=secreto", nil)

	record := serviceInvokedRecord(t, handler)

	params, ok := attrValue(t, record, "params").Any().(map[string]string)
	if !ok {
		t.Fatalf("params no es un map[string]string")
	}

	if params["league"] != "Premier League" {
		t.Errorf(`params["league"] = %q, se esperaba "Premier League"`, params["league"])
	}
	if value, present := params["foo"]; !present || value == "secreto" {
		t.Errorf(`params["foo"] = %q, no debería llevar el valor real`, value)
	}
}
