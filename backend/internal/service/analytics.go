package service

import (
	"context"
	"fmt"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type AnalyticsRepository interface {
	Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error)
}

type AnalyticsService struct {
	analytics AnalyticsRepository
}

func NewAnalyticsService(analytics AnalyticsRepository) *AnalyticsService {
	return &AnalyticsService{analytics: analytics}
}

func (s *AnalyticsService) Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error) {
	snapshot, err := s.analytics.Snapshot(ctx)
	if err != nil {
		return model.AnalyticsSnapshot{}, fmt.Errorf("obtener la analítica de la plataforma: %w", err)
	}

	return snapshot, nil
}
