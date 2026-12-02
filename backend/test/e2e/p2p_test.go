package e2e_test

import (
	"net/http"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
)

// Escenario: el vendedor publica una oferta con inventario comprado en el
// mercado y cualquiera con credencial puede consultarla; un token mal formado
// o desconocido no llega nunca a la oferta.
func TestP2PLaOfertaSeCreaYSeConsulta(t *testing.T) {
	stack := newStack(t)
	playerID := p2pE2EPrepareMarket(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	tercero := stack.accessTokenFor(t, "tercero@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")

	p2pE2EBuyFromMarket(t, stack, vendedor, playerID, 10)

	oferta := p2pE2ECreateSession(t, stack, vendedor, playerID, 5, "1.5000")
	p2pE2EAssertOfertaPendiente(t, oferta, vendedorID, playerID, 5, "1.5000", "7.5000")

	patrimonio := p2pE2EPortfolioOf(t, stack, vendedor, vendedorID)
	p2pE2EAssertPosition(t, patrimonio, playerID, 10, 5, 5)
	p2pE2EAssertCash(t, patrimonio, "990.0000", "0.0000")

	for nombre, credencial := range map[string]string{
		"vendedor":  vendedor,
		"comprador": comprador,
		"tercero":   tercero,
	} {
		t.Run(nombre, func(t *testing.T) {
			status, consultada := p2pE2EGet(t, stack, credencial, oferta.Token)
			if status != http.StatusOK {
				t.Fatalf("la consulta como %s devolvió %d", nombre, status)
			}
			if consultada.Token != oferta.Token {
				t.Errorf("token = %q, se esperaba %q", consultada.Token, oferta.Token)
			}
			if consultada.Status != string(model.P2PStatusPending) || consultada.Buyer != nil {
				t.Errorf("la consulta como %s devolvió status %q y buyer %+v", nombre, consultada.Status, consultada.Buyer)
			}
		})
	}

	status, _ := stack.get(t, "/p2p/sessions/no-es-un-uuid", "Bearer "+vendedor)
	if status != http.StatusBadRequest {
		t.Errorf("un token mal formado devolvió %d, se esperaba 400", status)
	}

	status, _ = stack.get(t, "/p2p/sessions/11111111-1111-4111-8111-111111111111", "Bearer "+vendedor)
	if status != http.StatusNotFound {
		t.Errorf("un token desconocido devolvió %d, se esperaba 404", status)
	}
}

// Escenario: el comprador acepta y el intercambio mueve saldo y tokens de las
// dos partes, deja la sesión completa y una liquidación que suma cero.
func TestP2PElCompradorAceptaYSeLiquidaLaOperacion(t *testing.T) {
	stack := newStack(t)
	playerID := p2pE2EPrepareMarket(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	p2pE2EBuyFromMarket(t, stack, vendedor, playerID, 10)
	oferta := p2pE2ECreateSession(t, stack, vendedor, playerID, 5, "1.5000")

	status, trade := p2pE2EAccept(t, stack, comprador, oferta.Token)
	if status != http.StatusOK {
		t.Fatalf("la aceptación devolvió %d", status)
	}
	p2pE2EAssertTrade(t, trade, oferta.Token, compradorID, vendedorID, playerID, 5, "1.5000", "7.5000")

	status, completada := p2pE2EGet(t, stack, vendedor, oferta.Token)
	if status != http.StatusOK || completada.Status != string(model.P2PStatusCompleted) {
		t.Fatalf("la sesión quedó en %q con status %d", completada.Status, status)
	}
	if completada.Buyer == nil || completada.Buyer.ID != compradorID || completada.Buyer.Email != "comprador@nosepudo.test" {
		t.Errorf("buyer = %+v, se esperaba al comprador %d", completada.Buyer, compradorID)
	}
	if completada.CompletedAt == nil {
		t.Error("la sesión completada no registra completedAt")
	}

	patrimonioComprador := p2pE2EPortfolioOf(t, stack, comprador, compradorID)
	p2pE2EAssertCash(t, patrimonioComprador, "992.5000", "0.0000")
	p2pE2EAssertPosition(t, patrimonioComprador, playerID, 5, 5, 0)

	patrimonioVendedor := p2pE2EPortfolioOf(t, stack, vendedor, vendedorID)
	p2pE2EAssertCash(t, patrimonioVendedor, "997.5000", "0.0000")
	p2pE2EAssertPosition(t, patrimonioVendedor, playerID, 5, 5, 0)

	if count := p2pE2ETradeCount(t, stack, oferta.ID); count != 1 {
		t.Errorf("se registraron %d operaciones para la sesión, se esperaba 1", count)
	}
	if unbalanced := stack.unbalancedSettlements(t); unbalanced != 0 {
		t.Errorf("hay %d liquidaciones que no suman cero", unbalanced)
	}
	if tokens := stack.tokensOfPlayer(t, playerID); tokens != 100 {
		t.Errorf("el jugador %d terminó con %d tokens, se esperaban exactamente 100", playerID, tokens)
	}
}

// Escenario: repetir la aceptación con el mismo comprador no vuelve a mover
// nada, un tercero ya no puede tomarla y el vendedor tampoco puede aceptarse a
// sí mismo.
func TestP2PLaOfertaNoSePuedeAceptarDosVecesNiPorUnTercero(t *testing.T) {
	stack := newStack(t)
	playerID := p2pE2EPrepareMarket(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	tercero := stack.accessTokenFor(t, "tercero@nosepudo.test", "una-contraseña-larga")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	p2pE2EBuyFromMarket(t, stack, vendedor, playerID, 10)
	oferta := p2pE2ECreateSession(t, stack, vendedor, playerID, 5, "1.5000")

	status, trade := p2pE2EAccept(t, stack, comprador, oferta.Token)
	if status != http.StatusOK {
		t.Fatalf("la primera aceptación devolvió %d", status)
	}

	status, repetida := p2pE2EAccept(t, stack, comprador, oferta.Token)
	if status != http.StatusOK {
		t.Fatalf("la aceptación repetida devolvió %d", status)
	}
	if repetida.TradeID != trade.TradeID {
		t.Errorf("la aceptación repetida devolvió la operación %d, se esperaba %d", repetida.TradeID, trade.TradeID)
	}
	if count := p2pE2ETradeCount(t, stack, oferta.ID); count != 1 {
		t.Errorf("se registraron %d operaciones, se esperaba 1", count)
	}
	p2pE2EAssertCash(t, p2pE2EPortfolioOf(t, stack, comprador, compradorID), "992.5000", "0.0000")

	status, _ = stack.post(t, "/p2p/sessions/"+oferta.Token+"/accept", "Bearer "+tercero, map[string]any{})
	if status != http.StatusConflict {
		t.Errorf("un tercero sobre una oferta tomada devolvió %d, se esperaba 409", status)
	}

	propia := p2pE2ECreateSession(t, stack, vendedor, playerID, 2, "1.0000")
	status, _ = stack.post(t, "/p2p/sessions/"+propia.Token+"/accept", "Bearer "+vendedor, map[string]any{})
	if status != http.StatusConflict {
		t.Errorf("el vendedor aceptando su propia oferta devolvió %d, se esperaba 409", status)
	}

	status, pendiente := p2pE2EGet(t, stack, vendedor, propia.Token)
	if status != http.StatusOK || pendiente.Status != string(model.P2PStatusPending) {
		t.Errorf("la oferta propia quedó en %q con status %d, se esperaba PENDING", pendiente.Status, status)
	}
	if count := p2pE2ETradeCount(t, stack, propia.ID); count != 0 {
		t.Errorf("el auto-trade registró %d operaciones", count)
	}
}

// Escenario: sólo el vendedor cancela, la cancelación libera los tokens
// reservados y repetirla ya no está permitida.
func TestP2PLaCancelacionLiberaLosTokensDelVendedor(t *testing.T) {
	stack := newStack(t)
	playerID := p2pE2EPrepareMarket(t, stack, 1)[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")

	p2pE2EBuyFromMarket(t, stack, vendedor, playerID, 10)
	oferta := p2pE2ECreateSession(t, stack, vendedor, playerID, 5, "1.5000")

	status, _ := stack.post(t, "/p2p/sessions/"+oferta.Token+"/cancel", "Bearer "+comprador, map[string]any{})
	if status != http.StatusForbidden {
		t.Errorf("la cancelación de un tercero devolvió %d, se esperaba 403", status)
	}
	p2pE2EAssertPosition(t, p2pE2EPortfolioOf(t, stack, vendedor, vendedorID), playerID, 10, 5, 5)

	status, _ = stack.post(t, "/p2p/sessions/"+oferta.Token+"/cancel", "Bearer "+vendedor, map[string]any{})
	if status != http.StatusNoContent {
		t.Fatalf("la cancelación del vendedor devolvió %d, se esperaba 204", status)
	}

	status, cancelada := p2pE2EGet(t, stack, vendedor, oferta.Token)
	if status != http.StatusOK || cancelada.Status != string(model.P2PStatusCancelled) {
		t.Errorf("la sesión quedó en %q con status %d, se esperaba CANCELLED", cancelada.Status, status)
	}
	if cancelada.CompletedAt == nil {
		t.Error("la sesión cancelada no registra completedAt")
	}
	p2pE2EAssertPosition(t, p2pE2EPortfolioOf(t, stack, vendedor, vendedorID), playerID, 10, 10, 0)

	status, _ = stack.post(t, "/p2p/sessions/"+oferta.Token+"/cancel", "Bearer "+vendedor, map[string]any{})
	if status != http.StatusConflict {
		t.Errorf("la cancelación repetida devolvió %d, se esperaba 409", status)
	}
}

// Escenario: ni una oferta vencida, ni un comprador sin créditos, ni un jugador
// inactivo mueven saldo, tokens ni registran operaciones.
func TestP2PLosRechazosNoMuevenSaldoNiTokens(t *testing.T) {
	stack := newStack(t)
	players := p2pE2EPrepareMarket(t, stack, 2)
	playerID := players[0]

	vendedor := stack.accessTokenFor(t, "vendedor@nosepudo.test", "una-contraseña-larga")
	comprador := stack.accessTokenFor(t, "comprador@nosepudo.test", "una-contraseña-larga")
	vendedorID := stack.userIDOf(t, "vendedor@nosepudo.test")
	compradorID := stack.userIDOf(t, "comprador@nosepudo.test")

	p2pE2EBuyFromMarket(t, stack, vendedor, playerID, 10)

	vencida := p2pE2ECreateSession(t, stack, vendedor, playerID, 2, "1.0000")
	if _, err := stack.db.ExecContext(t.Context(),
		`UPDATE p2p_sessions SET expires_at = NOW() - INTERVAL '1 minute' WHERE token = $1`,
		vencida.Token,
	); err != nil {
		t.Fatalf("no se pudo vencer la oferta: %v", err)
	}

	status, _ := stack.post(t, "/p2p/sessions/"+vencida.Token+"/accept", "Bearer "+comprador, map[string]any{})
	if status != http.StatusGone {
		t.Errorf("aceptar una oferta vencida devolvió %d, se esperaba 410", status)
	}
	if count := p2pE2ETradeCount(t, stack, vencida.ID); count != 0 {
		t.Errorf("la oferta vencida registró %d operaciones", count)
	}
	_, sigue := p2pE2EGet(t, stack, vendedor, vencida.Token)
	if sigue.Status != string(model.P2PStatusPending) {
		t.Errorf("la oferta vencida quedó en %q y no debía cambiar de estado", sigue.Status)
	}

	cara := p2pE2ECreateSession(t, stack, vendedor, playerID, 5, "500.0000")
	status, _ = stack.post(t, "/p2p/sessions/"+cara.Token+"/accept", "Bearer "+comprador, map[string]any{})
	if status != http.StatusUnprocessableEntity {
		t.Errorf("aceptar sin créditos devolvió %d, se esperaba 422", status)
	}
	if count := p2pE2ETradeCount(t, stack, cara.ID); count != 0 {
		t.Errorf("la aceptación sin créditos registró %d operaciones", count)
	}

	patrimonioComprador := p2pE2EPortfolioOf(t, stack, comprador, compradorID)
	p2pE2EAssertCash(t, patrimonioComprador, "1000.0000", "0.0000")
	if _, found := p2pE2EPositionOf(t, patrimonioComprador, playerID); found {
		t.Error("el comprador sin créditos quedó con una posición del jugador")
	}

	patrimonioVendedor := p2pE2EPortfolioOf(t, stack, vendedor, vendedorID)
	p2pE2EAssertPosition(t, patrimonioVendedor, playerID, 10, 3, 7)

	if _, err := stack.db.ExecContext(t.Context(),
		`UPDATE players SET active = FALSE WHERE id = $1`, players[1],
	); err != nil {
		t.Fatalf("no se pudo desactivar el jugador: %v", err)
	}
	status, _ = stack.post(t, "/p2p/sessions", "Bearer "+vendedor, map[string]any{
		"playerId":      players[1],
		"quantity":      1,
		"pricePerToken": "1.0000",
	})
	if status != http.StatusNotFound {
		t.Errorf("una oferta sobre un jugador inactivo devolvió %d, se esperaba 404", status)
	}

	status, _ = stack.post(t, "/p2p/sessions", "Bearer "+vendedor, map[string]any{
		"playerId":      999999,
		"quantity":      1,
		"pricePerToken": "1.0000",
	})
	if status != http.StatusNotFound {
		t.Errorf("una oferta sobre un jugador desconocido devolvió %d, se esperaba 404", status)
	}

	if unbalanced := stack.unbalancedSettlements(t); unbalanced != 0 {
		t.Errorf("hay %d liquidaciones que no suman cero", unbalanced)
	}
}

func TestP2PLasRutasDelP2PExigenCredencial(t *testing.T) {
	stack := newStack(t)

	const sessionToken = "11111111-1111-4111-8111-111111111111"

	status, _ := stack.post(t, "/p2p/sessions", "", map[string]any{
		"playerId":      1,
		"quantity":      1,
		"pricePerToken": "1.0000",
	})
	if status != http.StatusUnauthorized {
		t.Errorf("crear una oferta sin credencial devolvió %d, se esperaba 401", status)
	}

	casos := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/p2p/sessions/" + sessionToken},
		{http.MethodPost, "/p2p/sessions/" + sessionToken + "/accept"},
		{http.MethodPost, "/p2p/sessions/" + sessionToken + "/cancel"},
	}

	for _, caso := range casos {
		t.Run(caso.method+" "+caso.path, func(t *testing.T) {
			if caso.method == http.MethodGet {
				status, _ := stack.get(t, caso.path, "")
				if status != http.StatusUnauthorized {
					t.Errorf("sin credencial devolvió %d, se esperaba 401", status)
				}
				return
			}

			status, _ := stack.post(t, caso.path, "", map[string]any{})
			if status != http.StatusUnauthorized {
				t.Errorf("sin credencial devolvió %d, se esperaba 401", status)
			}
		})
	}
}
