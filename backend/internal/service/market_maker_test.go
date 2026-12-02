//go:build integration

package service_test

import (
	"errors"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/service"
)

func TestBootstrapEmiteCienTokensYLosOfreceALaCotizacionInicial(t *testing.T) {
	fixture := newMarketFixture(t)
	superuser := fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	if total := fixture.tokensOfPlayer(t, playerID); total != service.TokensPerPlayer {
		t.Errorf("se emitieron %d tokens, se esperaban %d", total, service.TokensPerPlayer)
	}

	position := fixture.position(t, superuser, playerID)
	if position.ReservedQuantity != service.TokensPerPlayer {
		t.Errorf("el creador de mercado tiene %d tokens reservados, se esperaban %d: están comprometidos en su oferta",
			position.ReservedQuantity, service.TokensPerPlayer)
	}
	if position.AvailableQuantity != 0 {
		t.Errorf("el creador de mercado tiene %d tokens libres, se esperaba cero", position.AvailableQuantity)
	}
	if position.CostBasis != 0 {
		t.Errorf("el costo de la posición emitida es %d, se esperaba cero: los tokens se emitieron, no se compraron", position.CostBasis)
	}

	order, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva")
	}
	if order.Side != model.SideSell {
		t.Errorf("la oferta es %s, se esperaba SELL", order.Side)
	}
	if order.Quantity != service.TokensPerPlayer {
		t.Errorf("la oferta es por %d tokens, se esperaban %d", order.Quantity, service.TokensPerPlayer)
	}
	if order.Price != model.CreditsFromUnits(1) {
		t.Errorf("la oferta está a %d, se esperaba 1 crédito", order.Price)
	}

	if quotes := fixture.countQuotes(t, playerID); quotes != 1 {
		t.Errorf("hay %d cotizaciones, se esperaba solo la inicial", quotes)
	}
}

func TestBootstrapRepetidoNoDuplicaNada(t *testing.T) {
	fixture := newMarketFixture(t)
	superuser := fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	for corrida := range 3 {
		if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
			t.Fatalf("la corrida %d de Bootstrap devolvió %v", corrida+1, err)
		}
	}

	if total := fixture.tokensOfPlayer(t, playerID); total != service.TokensPerPlayer {
		t.Errorf("hay %d tokens tras tres corridas, se esperaban %d: la emisión es idempotente",
			total, service.TokensPerPlayer)
	}
	if quotes := fixture.countQuotes(t, playerID); quotes != 1 {
		t.Errorf("hay %d cotizaciones tras tres corridas, se esperaba una sola inicial", quotes)
	}
	if orders := fixture.countOrders(t, superuser); orders != 1 {
		t.Errorf("hay %d órdenes del creador de mercado, se esperaba una sola viva", orders)
	}
}

func TestBootstrapNoReponeLoQueYaSeVendio(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)
	buyer := fixture.seedUser(t, model.CreditsFromUnits(1000))

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("el primer Bootstrap devolvió %v", err)
	}

	if _, err := fixture.market.PlaceOrder(t.Context(), buyCommand(buyer, playerID, 30)); err != nil {
		t.Fatalf("la compra devolvió %v", err)
	}

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("el segundo Bootstrap devolvió %v", err)
	}

	if total := fixture.tokensOfPlayer(t, playerID); total != service.TokensPerPlayer {
		t.Errorf("hay %d tokens tras vender 30, se esperaban %d: una venta los mueve, no los destruye",
			total, service.TokensPerPlayer)
	}
	if quantity := fixture.position(t, buyer, playerID).AvailableQuantity; quantity != 30 {
		t.Errorf("el comprador tiene %d tokens, se esperaban 30", quantity)
	}

	order, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el creador de mercado se quedó sin oferta viva tras una venta parcial")
	}
	if order.RemainingQuantity() != 70 {
		t.Errorf("la oferta viva tiene %d tokens pendientes, se esperaban 70", order.RemainingQuantity())
	}

	fixture.assertNoReservationOutlivesItsOrder(t, "tras un rebootstrap con inventario parcialmente vendido")
}

func TestRecordQuoteRepreciaLaOfertaDelCreadorDeMercado(t *testing.T) {
	fixture := newMarketFixture(t)
	superuser := fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	original, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva")
	}

	nuevoPrecio := model.CreditsFromUnits(7)
	if err := fixture.marketMaker.RecordQuote(t.Context(), playerID, nuevoPrecio, "rendimiento", "1"); err != nil {
		t.Fatalf("RecordQuote devolvió %v", err)
	}

	repreciada, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("tras recotizar no quedó una oferta viva: el inventario quedaría sin ofrecer")
	}
	if repreciada.ID == original.ID {
		t.Error("la oferta vieja sigue viva: tenía que cancelarse y reponerse")
	}
	if repreciada.Price != nuevoPrecio {
		t.Errorf("la oferta quedó a %d, se esperaba el precio nuevo de 7", repreciada.Price)
	}
	if repreciada.Quantity != service.TokensPerPlayer {
		t.Errorf("la oferta repuesta es por %d tokens, se esperaban los %d disponibles",
			repreciada.Quantity, service.TokensPerPlayer)
	}

	if fixture.orderStatus(t, original.ID) != model.StatusCancelled {
		t.Error("la oferta original no quedó CANCELLED")
	}

	position := fixture.position(t, superuser, playerID)
	if position.ReservedQuantity != service.TokensPerPlayer || position.AvailableQuantity != 0 {
		t.Errorf("la posición quedó en %d disponibles y %d reservados tras recotizar",
			position.AvailableQuantity, position.ReservedQuantity)
	}

	fixture.assertNoReservationOutlivesItsOrder(t, "tras recotizar")
}

func TestRecordQuoteNoTocaLasOrdenesDeLosUsuarios(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)
	usuario := fixture.seedUser(t, model.CreditsFromUnits(1000))

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	mitadDeCredito := model.Credits(model.CreditScale / 2)

	propia, err := fixture.market.PlaceOrder(t.Context(), withPrice(buyCommand(usuario, playerID, 4), mitadDeCredito))
	if err != nil {
		t.Fatalf("la orden del usuario devolvió %v", err)
	}
	if propia.Order.Status != model.StatusPending {
		t.Fatalf("la orden del usuario quedó en %s: tiene que quedar en reposo para que haya algo que la recotización pueda romper", propia.Order.Status)
	}

	if err = fixture.marketMaker.RecordQuote(t.Context(), playerID, model.CreditsFromUnits(9), "rendimiento", "1"); err != nil {
		t.Fatalf("RecordQuote devolvió %v", err)
	}

	if estado := fixture.orderStatus(t, propia.Order.ID); estado == model.StatusCancelled {
		t.Error("la recotización canceló una orden de un usuario regular")
	}

	ordenes, err := fixture.market.ListOpenOrders(t.Context(), usuario, nil)
	if err != nil {
		t.Fatalf("ListOpenOrders devolvió %v", err)
	}
	if len(ordenes) != 1 {
		t.Errorf("al usuario le quedaron %d órdenes vivas, se esperaba la suya intacta", len(ordenes))
	}
}

func TestRecordScoreQuoteGuardaElPrecioCalculado(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	if err := fixture.marketMaker.RecordScoreQuote(t.Context(), playerID, 0.5, nil, "rateada"); err != nil {
		t.Fatalf("RecordScoreQuote devolvió %v", err)
	}

	quote, err := fixture.daos.Quote.GetLatestByPlayer(t.Context(), nil, playerID)
	if err != nil {
		t.Fatalf("GetLatestByPlayer devolvió %v", err)
	}
	expected := model.DefaultPricePolicy().Price(0.5)
	if quote.Price != expected {
		t.Errorf("el precio cotizado es %d, se esperaba %d", quote.Price, expected)
	}
	if quote.Strategy != "rateada" {
		t.Errorf("la estrategia es %q, se esperaba rateada", quote.Strategy)
	}
}

func TestRecordScoreQuoteRepreciaLaOfertaDelCreador(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	original, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva")
	}

	if err := fixture.marketMaker.RecordScoreQuote(t.Context(), playerID, 0.5, nil, "rateada"); err != nil {
		t.Fatalf("RecordScoreQuote devolvió %v", err)
	}

	expected := model.DefaultPricePolicy().Price(0.5)
	repreciada, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("tras recotizar por score no quedó una oferta viva")
	}
	if repreciada.ID == original.ID {
		t.Error("la oferta vieja sigue viva: tenía que cancelarse y reponerse")
	}
	if repreciada.Price != expected {
		t.Errorf("la oferta quedó a %d, se esperaba %d", repreciada.Price, expected)
	}
	if fixture.orderStatus(t, original.ID) != model.StatusCancelled {
		t.Error("la oferta original no quedó CANCELLED")
	}
}

func TestRecordScoreQuoteConScoreCeroCobraLaBase(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	if err := fixture.marketMaker.RecordScoreQuote(t.Context(), playerID, 0, nil, "rateada"); err != nil {
		t.Fatalf("RecordScoreQuote devolvió %v", err)
	}

	order, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("tras recotizar no quedó una oferta viva")
	}
	if order.Price != model.DefaultPricePolicy().Base {
		t.Errorf("la oferta quedó a %d, se esperaba la base %d", order.Price, model.DefaultPricePolicy().Base)
	}
}

func TestRecordScoreQuotesGuardaUnaCotizacionPorJugador(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)

	players := make([]int64, 0, 3)
	scores := make(map[int64]float64, 3)
	for _, score := range []float64{0, 0.5, 1} {
		playerID := fixture.seedPlayer(t)
		players = append(players, playerID)
		scores[playerID] = score
	}

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	quotes := make([]service.ScoreQuote, 0, len(players))
	for _, playerID := range players {
		quotes = append(quotes, service.ScoreQuote{
			Strategy: "rateada",
			PlayerID: playerID,
			Score:    scores[playerID],
		})
	}

	if err := fixture.marketMaker.RecordScoreQuotes(t.Context(), quotes); err != nil {
		t.Fatalf("RecordScoreQuotes devolvió %v", err)
	}

	policy := model.DefaultPricePolicy()
	for _, playerID := range players {
		if total := fixture.countQuotes(t, playerID); total != 2 {
			t.Errorf("el jugador %d tiene %d cotizaciones, se esperaban la inicial y la del lote", playerID, total)
		}

		history, err := fixture.daos.Quote.ListByPlayer(t.Context(), playerID)
		if err != nil {
			t.Fatalf("ListByPlayer del jugador %d devolvió %v", playerID, err)
		}
		if len(history) != 2 {
			t.Fatalf("el jugador %d tiene %d cotizaciones, se esperaban 2", playerID, len(history))
		}
		quote := history[0]
		if quote.ScoreID != nil {
			t.Errorf("la cotización del jugador %d tiene score %d, se esperaba sin score", playerID, *quote.ScoreID)
		}
		if quote.Strategy != "rateada" {
			t.Errorf("la estrategia del jugador %d es %q, se esperaba rateada", playerID, quote.Strategy)
		}
		if quote.StrategyVersion != "1" {
			t.Errorf("la versión del jugador %d es %q, se esperaba 1", playerID, quote.StrategyVersion)
		}

		expected := policy.Price(scores[playerID])
		if quote.Price != expected {
			t.Errorf("el precio del jugador %d es %d, se esperaba %d", playerID, quote.Price, expected)
		}

		order, found := fixture.liveMarketMakerOrder(t, playerID)
		if !found {
			t.Fatalf("el jugador %d quedó sin oferta viva tras el lote", playerID)
		}
		if order.Price != expected {
			t.Errorf("la oferta del jugador %d quedó a %d, se esperaba %d", playerID, order.Price, expected)
		}
	}
}

func TestRecordScoreQuotesRepreciaTodasLasOfertasDelLote(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)

	players := []int64{fixture.seedPlayer(t), fixture.seedPlayer(t)}
	scores := make(map[int64]float64, len(players))
	for i, playerID := range players {
		scores[playerID] = 0.25 * float64(i+1)
	}

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	originals := make(map[int64]model.Order, len(players))
	for _, playerID := range players {
		original, found := fixture.liveMarketMakerOrder(t, playerID)
		if !found {
			t.Fatalf("el creador de mercado no dejó una oferta viva para el jugador %d", playerID)
		}
		originals[playerID] = original
	}

	quotes := make([]service.ScoreQuote, 0, len(players))
	for _, playerID := range players {
		quotes = append(quotes, service.ScoreQuote{
			Strategy: "rateada",
			PlayerID: playerID,
			Score:    scores[playerID],
		})
	}

	if err := fixture.marketMaker.RecordScoreQuotes(t.Context(), quotes); err != nil {
		t.Fatalf("RecordScoreQuotes devolvió %v", err)
	}

	for _, playerID := range players {
		original := originals[playerID]
		repreciada, found := fixture.liveMarketMakerOrder(t, playerID)
		if !found {
			t.Fatalf("tras recotizar el lote no quedó una oferta viva para el jugador %d", playerID)
		}
		if repreciada.ID == original.ID {
			t.Errorf("la oferta vieja del jugador %d sigue viva: tenía que cancelarse y reponerse", playerID)
		}

		expected := model.DefaultPricePolicy().Price(scores[playerID])
		if repreciada.Price != expected {
			t.Errorf("la oferta del jugador %d quedó a %d, se esperaba %d", playerID, repreciada.Price, expected)
		}
		if fixture.orderStatus(t, original.ID) != model.StatusCancelled {
			t.Errorf("la oferta original del jugador %d no quedó CANCELLED", playerID)
		}
	}
}

func TestRecordScoreQuotesSaltaAlJugadorSinPosicion(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	primero := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	segundo := fixture.seedPlayer(t)

	original, found := fixture.liveMarketMakerOrder(t, primero)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva para el jugador sembrado antes del bootstrap")
	}

	quotes := []service.ScoreQuote{
		{Strategy: "rateada", PlayerID: primero, Score: 0.5},
		{Strategy: "rateada", PlayerID: segundo, Score: 0.75},
	}

	if err := fixture.marketMaker.RecordScoreQuotes(t.Context(), quotes); err != nil {
		t.Fatalf("RecordScoreQuotes con un jugador sin posición devolvió %v", err)
	}

	repreciada, found := fixture.liveMarketMakerOrder(t, primero)
	if !found {
		t.Fatal("el jugador con posición quedó sin oferta viva tras el lote")
	}
	if repreciada.ID == original.ID {
		t.Error("la oferta vieja del jugador con posición sigue viva: tenía que cancelarse y reponerse")
	}

	expected := model.DefaultPricePolicy().Price(0.5)
	if repreciada.Price != expected {
		t.Errorf("la oferta del jugador con posición quedó a %d, se esperaba %d", repreciada.Price, expected)
	}

	if _, found := fixture.liveMarketMakerOrder(t, segundo); found {
		t.Error("el jugador sin posición quedó con una oferta viva del creador de mercado")
	}

	if total := fixture.countQuotes(t, segundo); total != 1 {
		t.Errorf("el jugador sin posición tiene %d cotizaciones, se esperaba solo la del lote", total)
	}

	var posiciones int
	if err := fixture.db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM user_positions WHERE player_id = $1`, segundo,
	).Scan(&posiciones); err != nil {
		t.Fatalf("no se pudieron contar las posiciones del jugador sin bootstrap: %v", err)
	}
	if posiciones != 0 {
		t.Errorf("el jugador sin bootstrap tiene %d posiciones, se esperaba ninguna", posiciones)
	}
}

func TestRecordScoreQuotesReponeElInventarioSinOfertaViva(t *testing.T) {
	fixture := newMarketFixture(t)
	superuser := fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	fixture.seedPosition(t, superuser, playerID, 7, 0)

	score := 0.5
	quotes := []service.ScoreQuote{{Strategy: "rateada", PlayerID: playerID, Score: score}}

	if err := fixture.marketMaker.RecordScoreQuotes(t.Context(), quotes); err != nil {
		t.Fatalf("RecordScoreQuotes con inventario sin oferta viva devolvió %v", err)
	}

	order, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el inventario disponible quedó sin oferta viva: tenía que reponerse al precio nuevo")
	}
	if order.Side != model.SideSell {
		t.Errorf("la oferta repuesta es %s, se esperaba SELL", order.Side)
	}

	expected := model.DefaultPricePolicy().Price(score)
	if order.Price != expected {
		t.Errorf("la oferta repuesta quedó a %d, se esperaba %d", order.Price, expected)
	}
	if order.Quantity != 7 {
		t.Errorf("la oferta repuesta es por %d tokens, se esperaban los 7 disponibles", order.Quantity)
	}

	position := fixture.position(t, superuser, playerID)
	if position.AvailableQuantity != 0 {
		t.Errorf("la posición quedó con %d tokens libres, se esperaba cero", position.AvailableQuantity)
	}
	if position.ReservedQuantity != 7 {
		t.Errorf("la posición quedó con %d tokens reservados, se esperaban 7", position.ReservedQuantity)
	}

	if total := fixture.countQuotes(t, playerID); total != 1 {
		t.Errorf("hay %d cotizaciones, se esperaba solo la del lote", total)
	}
}

func TestRecordScoreQuotesConLoteVacioNoHaceNada(t *testing.T) {
	fixture := newMarketFixture(t)
	superuser := fixture.seedSuperuser(t)
	playerID := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	original, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva")
	}

	vacio := []service.ScoreQuote{}
	for _, lote := range [][]service.ScoreQuote{nil, vacio} {
		if err := fixture.marketMaker.RecordScoreQuotes(t.Context(), lote); err != nil {
			t.Fatalf("RecordScoreQuotes con un lote vacío devolvió %v", err)
		}
	}

	if total := fixture.countQuotes(t, playerID); total != 1 {
		t.Errorf("hay %d cotizaciones tras dos lotes vacíos, se esperaba solo la inicial", total)
	}
	if orders := fixture.countOrders(t, superuser); orders != 1 {
		t.Errorf("hay %d órdenes del creador de mercado tras dos lotes vacíos, se esperaba una sola", orders)
	}

	order, found := fixture.liveMarketMakerOrder(t, playerID)
	if !found {
		t.Fatal("el lote vacío dejó al creador de mercado sin oferta viva")
	}
	if order.ID != original.ID {
		t.Errorf("la oferta viva cambió de %d a %d con un lote vacío", original.ID, order.ID)
	}
	if order.Price != original.Price {
		t.Errorf("la oferta viva pasó de %d a %d con un lote vacío", original.Price, order.Price)
	}
}

func TestRecordScoreQuotesRevierteElLoteSiUnJugadorEstaInactivo(t *testing.T) {
	fixture := newMarketFixture(t)
	fixture.seedSuperuser(t)
	activo := fixture.seedPlayer(t)
	inactivo := fixture.seedPlayer(t)

	if err := fixture.marketMaker.Bootstrap(t.Context()); err != nil {
		t.Fatalf("Bootstrap devolvió %v", err)
	}

	original, found := fixture.liveMarketMakerOrder(t, activo)
	if !found {
		t.Fatal("el creador de mercado no dejó una oferta viva para el jugador activo")
	}

	fixture.deactivatePlayer(t, inactivo)

	quotes := []service.ScoreQuote{
		{Strategy: "rateada", PlayerID: activo, Score: 0.5},
		{Strategy: "rateada", PlayerID: inactivo, Score: 0.5},
	}

	err := fixture.marketMaker.RecordScoreQuotes(t.Context(), quotes)
	if !errors.Is(err, repository.ErrPlayerInactive) {
		t.Fatalf("RecordScoreQuotes con un jugador inactivo devolvió %v, se esperaba ErrPlayerInactive", err)
	}

	if total := fixture.countQuotes(t, activo); total != 1 {
		t.Errorf("el jugador activo tiene %d cotizaciones, se esperaba solo la inicial: el lote tenía que revertirse entero", total)
	}

	order, found := fixture.liveMarketMakerOrder(t, activo)
	if !found {
		t.Fatal("el jugador activo quedó sin oferta viva tras revertir el lote")
	}
	if order.ID != original.ID {
		t.Errorf("la oferta del jugador activo cambió de %d a %d: el lote no se revirtió", original.ID, order.ID)
	}
	if order.Price != original.Price {
		t.Errorf("la oferta del jugador activo pasó de %d a %d: el lote no se revirtió", original.Price, order.Price)
	}

	fixture.assertNoReservationOutlivesItsOrder(t, "tras revertir un lote con un jugador inactivo")
}
