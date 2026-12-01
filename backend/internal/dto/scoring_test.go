package dto

import (
	"strings"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

func TestLeagueCoefficientDesdeModelo(t *testing.T) {
	coefficient := model.LeagueCoefficient{
		LeagueCode:    "PL",
		Coefficient:   1.5,
		EffectiveFrom: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC),
	}

	got := LeagueCoefficientDesdeModelo(coefficient)

	if got.LeagueCode != "PL" || got.Coefficient != 1.5 {
		t.Fatalf("league = %q, coefficient = %v", got.LeagueCode, got.Coefficient)
	}
	if got.EffectiveFrom == nil || *got.EffectiveFrom != "2026-11-02T10:00:00Z" {
		t.Fatalf("effectiveFrom = %v", got.EffectiveFrom)
	}
}

func TestSetLeagueCoefficientRequestValida(t *testing.T) {
	casos := map[string]struct {
		request  SetLeagueCoefficientRequest
		conError bool
	}{
		"coeficiente positivo": {request: SetLeagueCoefficientRequest{Coefficient: 1.5}},
		"coeficiente cero":     {request: SetLeagueCoefficientRequest{Coefficient: 0}, conError: true},
		"coeficiente negativo": {request: SetLeagueCoefficientRequest{Coefficient: -1}, conError: true},
	}

	for nombre, caso := range casos {
		t.Run(nombre, func(t *testing.T) {
			err := caso.request.Validate()
			if !caso.conError {
				if err != nil {
					t.Fatalf("Validate devolvió %v, se esperaba nil", err)
				}
				return
			}
			if err == nil {
				t.Fatal("Validate devolvió nil, se esperaba un error")
			}
			if !strings.Contains(err.Error(), "coefficient") {
				t.Errorf("el error %q no menciona coefficient", err)
			}
		})
	}
}
