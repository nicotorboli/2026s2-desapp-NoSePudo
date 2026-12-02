package controller_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type mockAnalyticsService struct {
	snapshotFn func(ctx context.Context) (model.AnalyticsSnapshot, error)
}

func (m *mockAnalyticsService) Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error) {
	if m.snapshotFn != nil {
		return m.snapshotFn(ctx)
	}
	return model.AnalyticsSnapshot{}, nil
}

func serveAnalytics(t *testing.T, svc *mockAnalyticsService) *httptest.ResponseRecorder {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httphandler.Wrap(controller.NewAnalyticsController(svc).Analytics(), logger)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/analytics", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	return recorder
}

func TestAnalyticsControllerAnalyticsOK(t *testing.T) {
	svc := &mockAnalyticsService{
		snapshotFn: func(context.Context) (model.AnalyticsSnapshot, error) {
			return model.AnalyticsSnapshot{Players: model.PlayerAnalytics{ActivePlayers: 7}}, nil
		},
	}

	recorder := serveAnalytics(t, svc)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200: %s", recorder.Code, recorder.Body.String())
	}

	var response dto.AnalyticsResponse
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("no se pudo decodificar la respuesta: %v", err)
	}
	if response.Players.ActivePlayers != 7 {
		t.Errorf("players.activePlayers = %d, se esperaba 7", response.Players.ActivePlayers)
	}
}

func TestAnalyticsControllerAnalyticsPropagaElErrorDelService(t *testing.T) {
	svc := &mockAnalyticsService{
		snapshotFn: func(context.Context) (model.AnalyticsSnapshot, error) {
			return model.AnalyticsSnapshot{}, errors.New("la base no responde")
		},
	}

	recorder := serveAnalytics(t, svc)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, se esperaba 500: %s", recorder.Code, recorder.Body.String())
	}
}
