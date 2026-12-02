package controller

import (
	"context"
	"net/http"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/controller/dto"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/httphandler"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

type AnalyticsService interface {
	Snapshot(ctx context.Context) (model.AnalyticsSnapshot, error)
}

type RestAnalyticsController struct {
	svc AnalyticsService
}

func NewAnalyticsController(svc AnalyticsService) *RestAnalyticsController {
	return &RestAnalyticsController{svc: svc}
}

func (c *RestAnalyticsController) Analytics() httphandler.Endpoint {
	return func(w http.ResponseWriter, req *http.Request) error {
		snapshot, err := c.svc.Snapshot(req.Context())
		if err != nil {
			return err
		}

		return httphandler.Encode(w, http.StatusOK, dto.AnalyticsResponseDesdeModelo(snapshot))
	}
}
