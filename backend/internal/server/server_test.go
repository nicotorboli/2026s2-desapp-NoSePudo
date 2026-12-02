package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/adapters"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/logger"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/middleware"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/server"
)

type mockPlayerService struct{}

func (m *mockPlayerService) ListPlayers(ctx context.Context, filter dto.PlayerFilterDTO) (dto.PaginatedResponse[dto.PlayerListItemResponse], error) {
	return dto.PaginatedResponse[dto.PlayerListItemResponse]{
		Items: []dto.PlayerListItemResponse{
			{ID: 1, Name: "Test Player", Club: "Test Club", League: "Test League", Position: "Attacker"},
		},
		Page:       1,
		Limit:      20,
		Total:      1,
		TotalPages: 1,
	}, nil
}

func (m *mockPlayerService) GetPlayerByID(ctx context.Context, id int64) (dto.PlayerDetailResponse, error) {
	return dto.PlayerDetailResponse{ID: id, Name: "Test Player"}, nil
}

type mockSyncRunService struct{}

func (m *mockSyncRunService) Trigger(ctx context.Context, typ model.SyncType, actorID *int64) (dto.SyncRunResponse, error) {
	return dto.SyncRunResponse{Status: "running"}, nil
}

func (m *mockSyncRunService) GetRun(ctx context.Context, id int64) (dto.SyncRunResponse, error) {
	return dto.SyncRunResponse{}, nil
}

func (m *mockSyncRunService) ListRuns(ctx context.Context, typ *model.SyncType, offset, limit int) (dto.SyncRunPageResponse, error) {
	return dto.SyncRunPageResponse{}, nil
}

func (m *mockSyncRunService) ListSchedules(ctx context.Context) ([]dto.SyncScheduleResponse, error) {
	return nil, nil
}

func (m *mockSyncRunService) UpdateSchedule(ctx context.Context, typ model.SyncType, enabled bool, intervalMinutes int, actorID int64) (dto.SyncScheduleResponse, error) {
	return dto.SyncScheduleResponse{}, nil
}

type mockPlayerStatisticsService struct{}

func (m *mockPlayerStatisticsService) GetPlayerStatistics(ctx context.Context, id int64) ([]dto.PlayerStatisticsResponse, error) {
	return []dto.PlayerStatisticsResponse{{Goals: 5, Rating: 7.8}}, nil
}

type mockAuthService struct{}

func (m *mockAuthService) Register(ctx context.Context, email, password string) (model.User, error) {
	return model.User{}, nil
}

func (m *mockAuthService) Login(ctx context.Context, email, password string) (model.Session, error) {
	return model.Session{}, nil
}

func (m *mockAuthService) Refresh(ctx context.Context, presentedID string, userID int64, sessionID string) (model.Session, error) {
	return model.Session{}, nil
}

func (m *mockAuthService) Logout(ctx context.Context, userID int64, sessionID string) error {
	return nil
}

type mockScoringService struct{}

func (m *mockScoringService) ListStrategies() []dto.ScoringStrategyResponse { return nil }

func (m *mockScoringService) ActiveStrategy(ctx context.Context) (dto.ActiveStrategyResponse, bool, error) {
	return dto.ActiveStrategyResponse{}, false, nil
}

func (m *mockScoringService) ActivateStrategy(ctx context.Context, strategyID int, actorID int64) error {
	return nil
}

func (m *mockScoringService) SetLeagueCoefficient(ctx context.Context, leagueCode string, coefficient float64, actorID int64) error {
	return nil
}

func (m *mockScoringService) GetLeagueCoefficient(ctx context.Context, leagueCode string) (dto.LeagueCoefficientResponse, bool, error) {
	return dto.LeagueCoefficientResponse{}, false, nil
}

func (m *mockScoringService) GetScore(ctx context.Context, playerID int64) (dto.PlayerScoreResponse, error) {
	return dto.PlayerScoreResponse{}, nil
}

func (m *mockScoringService) GetScoreHistory(ctx context.Context, playerID int64) ([]dto.PlayerScoreResponse, error) {
	return nil, nil
}

func (m *mockScoringService) ListRanking(ctx context.Context, filter dto.PlayerFilterDTO, sortOrder string, offset int) (dto.PlayerRankingPageResponse, error) {
	return dto.PlayerRankingPageResponse{}, nil
}

// stubTokenVerifier acepta o rechaza sin firmar nada. Lo que estos casos
// prueban es el ruteo y la cadena que se le aplica a cada nivel, no cómo se
// verifica una credencial.
type stubTokenVerifier struct {
	err error
}

func (s *stubTokenVerifier) Verify(string) (adapters.Claims, error) {
	if s.err != nil {
		return adapters.Claims{}, s.err
	}
	return adapters.Claims{Subject: 42, Privilege: model.PrivilegeUser, Kind: adapters.KindAccess}, nil
}

// newTestServer arma el servidor con todos los controllers mockeados. Todo
// caso lo usa, así que agregar un controller se arregla en un solo lugar.
func newTestServer() *server.Server {
	return newTestServerWith(&stubTokenVerifier{})
}

func newTestServerWith(verifier middleware.TokenVerifier) *server.Server {
	registry := prometheus.NewRegistry()

	return server.NewServer(
		"127.0.0.1:8080",
		logger.NewLog(),
		&controller.Container{
			Player: controller.NewPlayerController(&mockPlayerService{}),
			Sync: controller.NewSyncController(
				&mockPlayerStatisticsService{},
				&mockSyncRunService{},
			),
			Scoring: controller.NewScoringController(&mockScoringService{}),
			Auth:    controller.NewAuthController(&mockAuthService{}),
			Market:  controller.NewMarketController(nil, nil),
		},
		middleware.NewContainer(verifier),
		filepath.Join("..", "..", "api", "openapi.yaml"),
		middleware.NewMetrics(registry),
		func(context.Context) error { return nil },
		promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
	)
}

func TestServer_ServeHTTP_GetPlayers(t *testing.T) {
	srv := newTestServer()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/players", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
}

func TestServer_ServeHTTP_RutasAnonimas(t *testing.T) {
	cases := []struct {
		method  string
		pattern string
		body    string
		want    int
	}{
		{http.MethodPost, "/auth/register", `{"email":"a@b.com","password":"password123"}`, http.StatusCreated},
		{http.MethodPost, "/auth/login", `{"email":"a@b.com","password":"password123"}`, http.StatusOK},
		{http.MethodGet, "/players", "", http.StatusOK},
	}

	for _, c := range cases {
		t.Run(c.pattern, func(t *testing.T) {
			srv := newTestServer()

			req := httptest.NewRequestWithContext(t.Context(), c.method, c.pattern, strings.NewReader(c.body))
			w := httptest.NewRecorder()

			srv.ServeHTTP(w, req)

			if w.Code != c.want {
				t.Fatalf("expected status %d, got %d", c.want, w.Code)
			}
		})
	}
}

func TestServer_ServeHTTP_NotFound(t *testing.T) {
	srv := newTestServer()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/unknown-route", nil)
	w := httptest.NewRecorder()

	srv.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", w.Code)
	}
}
