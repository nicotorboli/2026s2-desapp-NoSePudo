//go:build integration

package repository_test

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

const p2pRepoUnknownToken = "00000000-0000-0000-0000-000000000000"

func p2pRepoAssertPosition(t *testing.T, db *sql.DB, expected model.Position) {
	t.Helper()

	stored := p2pRepoStoredPosition(t, db, expected.UserID, expected.PlayerID)
	if stored != expected {
		t.Errorf("la posición guardada es %+v, se esperaba %+v", stored, expected)
	}
}

func p2pRepoAssertAccount(t *testing.T, db *sql.DB, expected model.Account) {
	t.Helper()

	stored := p2pRepoStoredAccount(t, db, expected.UserID)
	if stored != expected {
		t.Errorf("la cuenta guardada es %+v, se esperaba %+v", stored, expected)
	}
}

func p2pRepoAcceptSetup(t *testing.T, db *sql.DB, repo *repository.P2PRepository) (int64, int64, int64, model.P2PSession) {
	t.Helper()

	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	p2pRepoSeedAccount(t, db, seller, 0, 0)
	buyer := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))

	return seller, buyer, playerID, session
}

func TestP2PRepositoryCreateReservaYRegistraLaOferta(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	actor := fmt.Sprintf("vendedor-%d@test.local", seller)

	created := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, actor)

	if created.ID == 0 || created.Token == "" || created.CreatedAt.IsZero() {
		t.Errorf("la oferta creada no tiene identidad completa: %+v", created)
	}
	if created.Status != model.P2PStatusPending {
		t.Errorf("la oferta quedó en %q, se esperaba %q", created.Status, model.P2PStatusPending)
	}
	if created.BuyerID != nil || created.CompletedAt != nil {
		t.Errorf("la oferta pendiente trae comprador %v o completado %v", created.BuyerID, created.CompletedAt)
	}
	if window := created.ExpiresAt.Sub(created.CreatedAt); window != 5*time.Minute {
		t.Errorf("la oferta vence en %v, se esperaba una ventana de cinco minutos", window)
	}
	if created.SellerEmail != p2pRepoUserEmail(t, db, seller) {
		t.Errorf("el email del vendedor es %q, se esperaba %q", created.SellerEmail, p2pRepoUserEmail(t, db, seller))
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})

	stored := p2pRepoStoredSession(t, repo, created.Token)
	if stored.Status != model.P2PStatusPending || stored.BuyerID != nil {
		t.Errorf("la sesión persistida es %+v", stored)
	}

	if rows := p2pRepoAuditRows(t, db, "PLACE", created.ID); rows != 1 {
		t.Errorf("la creación dejó %d auditorías PLACE, se esperaba 1", rows)
	}
	if actorRead := p2pRepoAuditActor(t, db, "PLACE", created.ID); actorRead != actor {
		t.Errorf("el actor auditado es %q, se esperaba %q", actorRead, actor)
	}
}

func TestP2PRepositoryCreateRechazaUnJugadorInexistente(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	seller := p2pRepoSeedTrader(t, db, seedMarketPlayer(t, db), 10, model.CreditsFromUnits(50))

	if _, err := repo.Create(t.Context(), model.P2PSession{
		SellerID: seller,
		PlayerID: 999999,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, "vendedor@test.local"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("Create devolvió %v, se esperaba ErrNotFound", err)
	}

	if rows := p2pRepoSessionRows(t, db, seller); rows != 0 {
		t.Errorf("quedaron %d sesiones después del rechazo", rows)
	}
	if audits := p2pRepoAuditTotal(t, db); audits != 0 {
		t.Errorf("quedaron %d auditorías después del rechazo", audits)
	}
}

func TestP2PRepositoryCreateRechazaUnJugadorInactivo(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))

	if _, err := db.ExecContext(t.Context(), `UPDATE players SET active = FALSE WHERE id = $1`, playerID); err != nil {
		t.Fatalf("no se pudo desactivar el jugador: %v", err)
	}

	if _, err := repo.Create(t.Context(), model.P2PSession{
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, "vendedor@test.local"); !errors.Is(err, repository.ErrPlayerInactive) {
		t.Errorf("Create devolvió %v, se esperaba ErrPlayerInactive", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 10,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if rows := p2pRepoSessionRows(t, db, seller); rows != 0 {
		t.Errorf("quedaron %d sesiones después del rechazo", rows)
	}
}

func TestP2PRepositoryCreateRevierteSiFaltaLaPosicionDelVendedor(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := seedMarketUser(t, db)

	if _, err := repo.Create(t.Context(), model.P2PSession{
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, "vendedor@test.local"); !errors.Is(err, model.ErrPositionNotFound) {
		t.Errorf("Create devolvió %v, se esperaba ErrPositionNotFound", err)
	}

	if rows := p2pRepoSessionRows(t, db, seller); rows != 0 {
		t.Errorf("quedaron %d sesiones después del rechazo", rows)
	}
	if audits := p2pRepoAuditTotal(t, db); audits != 0 {
		t.Errorf("quedaron %d auditorías después del rechazo", audits)
	}
}

func TestP2PRepositoryCreateRevierteSiNoAlcanzanLosTokens(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 2, model.CreditsFromUnits(10))

	if _, err := repo.Create(t.Context(), model.P2PSession{
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, "vendedor@test.local"); !errors.Is(err, model.ErrInsufficientTokens) {
		t.Errorf("Create devolvió %v, se esperaba ErrInsufficientTokens", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 2,
		CostBasis:         model.CreditsFromUnits(10),
	})
	if rows := p2pRepoSessionRows(t, db, seller); rows != 0 {
		t.Errorf("quedaron %d sesiones después del rechazo", rows)
	}
}

func TestP2PRepositoryCreateFuncionaSinAuditoria(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNewSinAuditoria(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))

	created := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID: seller,
		PlayerID: playerID,
		Quantity: 4,
		Price:    model.CreditsFromUnits(2),
	}, "vendedor@test.local")

	if created.ID == 0 || created.Status != model.P2PStatusPending {
		t.Errorf("la oferta creada sin auditoría es %+v", created)
	}
	if audits := p2pRepoAuditTotal(t, db); audits != 0 {
		t.Errorf("quedaron %d auditorías con el DAO de auditoría nil", audits)
	}
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})
}

func TestP2PRepositoryGetByTokenDevuelveLaSesionConEmails(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	created := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))

	read, err := repo.GetByToken(t.Context(), created.Token)
	if err != nil {
		t.Fatalf("GetByToken devolvió %v", err)
	}
	if read.ID != created.ID || read.Token != created.Token {
		t.Errorf("la sesión leída es %+v, se esperaba la %d", read, created.ID)
	}
	if read.SellerEmail != p2pRepoUserEmail(t, db, seller) {
		t.Errorf("el email del vendedor es %q", read.SellerEmail)
	}
	if read.BuyerID != nil || read.BuyerEmail != "" {
		t.Errorf("la sesión pendiente leída trae comprador %v <%s>", read.BuyerID, read.BuyerEmail)
	}
	if read.PlayerID != playerID || read.Quantity != 4 || read.Price != model.CreditsFromUnits(2) {
		t.Errorf("los datos leídos son %+v", read)
	}

	if _, err := repo.GetByToken(t.Context(), p2pRepoUnknownToken); !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Errorf("GetByToken devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}

func p2pRepoAssertAcceptTrade(t *testing.T, trade model.Trade, session model.P2PSession, seller, buyer, playerID int64) {
	t.Helper()

	total := model.CreditsFromUnits(8)
	if trade.ID == 0 || trade.P2PSessionID == nil || *trade.P2PSessionID != session.ID {
		t.Errorf("la operación registrada no apunta a la sesión %d: %+v", session.ID, trade)
	}
	if trade.BuyerID != buyer || trade.SellerID != seller || trade.PlayerID != playerID {
		t.Errorf("las partes de la operación son %+v", trade)
	}
	if trade.Quantity != 4 || trade.Price != model.CreditsFromUnits(2) || trade.TotalAmount != total {
		t.Errorf("los importes de la operación son %+v", trade)
	}
	if trade.ExecutedAt.IsZero() {
		t.Error("la operación registrada no tiene fecha de ejecución")
	}
}

func p2pRepoAssertAcceptState(t *testing.T, db *sql.DB, seller, buyer, playerID int64) {
	t.Helper()

	total := model.CreditsFromUnits(8)
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		CostBasis:         model.CreditsFromUnits(30),
	})
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            buyer,
		PlayerID:          playerID,
		AvailableQuantity: 4,
		CostBasis:         total,
	})
	p2pRepoAssertAccount(t, db, model.Account{UserID: buyer, AvailableBalance: model.CreditsFromUnits(92)})
	p2pRepoAssertAccount(t, db, model.Account{UserID: seller, AvailableBalance: total})
}

func p2pRepoAssertCompletedSession(t *testing.T, repo *repository.P2PRepository, token string, buyer int64, now time.Time) {
	t.Helper()

	stored := p2pRepoStoredSession(t, repo, token)
	if stored.Status != model.P2PStatusCompleted {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusCompleted)
	}
	if stored.BuyerID == nil || *stored.BuyerID != buyer {
		t.Errorf("el comprador persistido es %v, se esperaba %d", stored.BuyerID, buyer)
	}
	if stored.CompletedAt == nil || !stored.CompletedAt.Equal(now) {
		t.Errorf("la fecha de completado es %v, se esperaba %v", stored.CompletedAt, now)
	}
}

func p2pRepoAssertAcceptLedger(t *testing.T, db *sql.DB, trade model.Trade, buyer, seller int64) {
	t.Helper()

	total := model.CreditsFromUnits(8)
	entries, groups, buyerAmount, sellerAmount := p2pRepoLedgerTotals(t, db, trade.ID, buyer, seller)
	if entries != 2 || groups != 1 {
		t.Errorf("la liquidación dejó %d asientos en %d grupos, se esperaban 2 en uno", entries, groups)
	}
	if buyerAmount != -total || sellerAmount != total {
		t.Errorf("los asientos son %d para el comprador y %d para el vendedor", buyerAmount, sellerAmount)
	}
	if unbalanced := p2pRepoUnbalancedGroups(t, db); len(unbalanced) != 0 {
		t.Errorf("los grupos %v no suman cero", unbalanced)
	}
}

func p2pRepoAssertAcceptAudit(t *testing.T, db *sql.DB, sessionID int64, actor string) {
	t.Helper()

	if rows := p2pRepoTradeRows(t, db, sessionID); rows != 1 {
		t.Errorf("la sesión dejó %d operaciones, se esperaba 1", rows)
	}
	if rows := p2pRepoAuditRows(t, db, "ACCEPT", sessionID); rows != 1 {
		t.Errorf("la sesión dejó %d auditorías ACCEPT, se esperaba 1", rows)
	}
	if actorRead := p2pRepoAuditActor(t, db, "ACCEPT", sessionID); actorRead != actor {
		t.Errorf("el actor auditado es %q, se esperaba %q", actorRead, actor)
	}
}

func TestP2PRepositoryAcceptEntregaLosReservadosYCierraLaSesion(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	seller, buyer, playerID, session := p2pRepoAcceptSetup(t, db, repo)
	now := time.Now().UTC().Truncate(time.Microsecond)
	actor := fmt.Sprintf("comprador-%d@test.local", buyer)

	trade, err := repo.Accept(t.Context(), session.Token, buyer, now, actor)
	if err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}

	p2pRepoAssertAcceptTrade(t, trade, session, seller, buyer, playerID)
	p2pRepoAssertAcceptState(t, db, seller, buyer, playerID)
	p2pRepoAssertCompletedSession(t, repo, session.Token, buyer, now)
	p2pRepoAssertAcceptLedger(t, db, trade, buyer, seller)
	p2pRepoAssertAcceptAudit(t, db, session.ID, actor)
}

func TestP2PRepositoryAcceptReintentadoPorElMismoCompradorNoDuplica(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	seller, buyer, playerID, session := p2pRepoAcceptSetup(t, db, repo)
	now := time.Now().UTC().Truncate(time.Microsecond)

	first, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local")
	if err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}

	buyerAccount := p2pRepoStoredAccount(t, db, buyer)
	buyerPosition := p2pRepoStoredPosition(t, db, buyer, playerID)
	sellerAccount := p2pRepoStoredAccount(t, db, seller)
	sellerPosition := p2pRepoStoredPosition(t, db, seller, playerID)

	second, err := repo.Accept(t.Context(), session.Token, buyer, now.Add(time.Minute), "comprador@test.local")
	if err != nil {
		t.Fatalf("el reintento de Accept devolvió %v", err)
	}

	if second.ID != first.ID || second.TotalAmount != first.TotalAmount ||
		second.Quantity != first.Quantity || !second.ExecutedAt.Equal(first.ExecutedAt) {
		t.Errorf("el reintento devolvió %+v, se esperaba la operación %+v", second, first)
	}

	p2pRepoAssertAccount(t, db, buyerAccount)
	p2pRepoAssertAccount(t, db, sellerAccount)
	p2pRepoAssertPosition(t, db, buyerPosition)
	p2pRepoAssertPosition(t, db, sellerPosition)

	if rows := p2pRepoTradeRows(t, db, session.ID); rows != 1 {
		t.Errorf("el reintento dejó %d operaciones, se esperaba 1", rows)
	}
	entries, _, _, _ := p2pRepoLedgerTotals(t, db, first.ID, buyer, seller)
	if entries != 2 {
		t.Errorf("el reintento dejó %d asientos, se esperaban 2", entries)
	}
	if rows := p2pRepoAuditRows(t, db, "ACCEPT", session.ID); rows != 1 {
		t.Errorf("el reintento dejó %d auditorías ACCEPT, se esperaba 1", rows)
	}
}

func TestP2PRepositoryAcceptRechazaAOtroComprador(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	_, buyer, playerID, session := p2pRepoAcceptSetup(t, db, repo)
	now := time.Now().UTC().Truncate(time.Microsecond)

	if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}

	other := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
	if _, err := repo.Accept(t.Context(), session.Token, other, now.Add(time.Minute), "otro@test.local"); !errors.Is(err, model.ErrP2PSessionAlreadyTaken) {
		t.Errorf("Accept devolvió %v, se esperaba ErrP2PSessionAlreadyTaken", err)
	}

	stored := p2pRepoStoredSession(t, repo, session.Token)
	if stored.BuyerID == nil || *stored.BuyerID != buyer {
		t.Errorf("el comprador persistido es %v, se esperaba %d", stored.BuyerID, buyer)
	}
	p2pRepoAssertAccount(t, db, model.Account{UserID: other, AvailableBalance: model.CreditsFromUnits(100)})
	if p2pRepoHasPosition(t, db, other, playerID) {
		t.Error("el comprador rechazado recibió una posición")
	}
	if rows := p2pRepoTradeRows(t, db, session.ID); rows != 1 {
		t.Errorf("la sesión dejó %d operaciones, se esperaba 1", rows)
	}
}

func TestP2PRepositoryAcceptRechazaLaAutocompra(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	p2pRepoSeedAccount(t, db, seller, 0, 0)
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	now := time.Now().UTC()

	if _, err := repo.Accept(t.Context(), session.Token, seller, now, "vendedor@test.local"); !errors.Is(err, model.ErrP2PSessionSelfTrade) {
		t.Errorf("Accept devolvió %v, se esperaba ErrP2PSessionSelfTrade", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if stored := p2pRepoStoredSession(t, repo, session.Token); stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	if rows := p2pRepoTradeRows(t, db, session.ID); rows != 0 {
		t.Errorf("la autocompra dejó %d operaciones", rows)
	}
	if rows := p2pRepoAuditRows(t, db, "ACCEPT", session.ID); rows != 0 {
		t.Errorf("la autocompra dejó %d auditorías ACCEPT", rows)
	}
}

func TestP2PRepositoryAcceptRechazaLaOfertaVencidaSinMoverNada(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	p2pRepoSeedAccount(t, db, seller, 0, 0)
	buyer := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
	now := time.Now().UTC()
	session := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  seller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-10 * time.Minute),
		ExpiresAt: now.Add(-5 * time.Minute),
	}, "vendedor@test.local")

	if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); !errors.Is(err, model.ErrP2PSessionExpired) {
		t.Errorf("Accept devolvió %v, se esperaba ErrP2PSessionExpired", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if p2pRepoHasPosition(t, db, buyer, playerID) {
		t.Error("el comprador recibió una posición de una oferta vencida")
	}
	p2pRepoAssertAccount(t, db, model.Account{UserID: buyer, AvailableBalance: model.CreditsFromUnits(100)})
	p2pRepoAssertAccount(t, db, model.Account{UserID: seller})
	if stored := p2pRepoStoredSession(t, repo, session.Token); stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	if rows := p2pRepoTradeRows(t, db, session.ID); rows != 0 {
		t.Errorf("la oferta vencida dejó %d operaciones", rows)
	}
	if rows := p2pRepoLedgerRows(t, db); rows != 0 {
		t.Errorf("la oferta vencida dejó %d asientos", rows)
	}
}

func TestP2PRepositoryAcceptRechazaLasSesionesTerminales(t *testing.T) {
	t.Run("cancelada", func(t *testing.T) {
		db := startPostgres(t)
		repo := p2pRepoNew(db)
		seller, buyer, _, session := p2pRepoAcceptSetup(t, db, repo)
		now := time.Now().UTC()

		if err := repo.Cancel(t.Context(), session.Token, seller, now, "vendedor@test.local"); err != nil {
			t.Fatalf("Cancel devolvió %v", err)
		}

		if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); !errors.Is(err, model.ErrP2PSessionNotLive) {
			t.Errorf("Accept devolvió %v, se esperaba ErrP2PSessionNotLive", err)
		}
	})

	t.Run("vencida", func(t *testing.T) {
		db := startPostgres(t)
		repo := p2pRepoNew(db)
		playerID := seedMarketPlayer(t, db)
		seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
		p2pRepoSeedAccount(t, db, seller, 0, 0)
		buyer := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
		now := time.Now().UTC()
		session := p2pRepoCreateOffer(t, repo, model.P2PSession{
			SellerID:  seller,
			PlayerID:  playerID,
			Quantity:  4,
			Price:     model.CreditsFromUnits(2),
			CreatedAt: now.Add(-10 * time.Minute),
			ExpiresAt: now.Add(-5 * time.Minute),
		}, "vendedor@test.local")

		if err := repo.ExpirePending(t.Context(), now); err != nil {
			t.Fatalf("ExpirePending devolvió %v", err)
		}

		if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); !errors.Is(err, model.ErrP2PSessionExpired) {
			t.Errorf("Accept devolvió %v, se esperaba ErrP2PSessionExpired", err)
		}
	})
}

func TestP2PRepositoryAcceptSinSaldoRevierteTodo(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	p2pRepoSeedAccount(t, db, seller, 0, 0)
	buyer := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(5))
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	now := time.Now().UTC()

	if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); !errors.Is(err, model.ErrInsufficientFunds) {
		t.Errorf("Accept devolvió %v, se esperaba ErrInsufficientFunds", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if p2pRepoHasPosition(t, db, buyer, playerID) {
		t.Error("la posición del comprador sobrevivió al rechazo por saldo")
	}
	p2pRepoAssertAccount(t, db, model.Account{UserID: buyer, AvailableBalance: model.CreditsFromUnits(5)})
	p2pRepoAssertAccount(t, db, model.Account{UserID: seller})
	if stored := p2pRepoStoredSession(t, repo, session.Token); stored.Status != model.P2PStatusPending || stored.BuyerID != nil {
		t.Errorf("la sesión quedó como %+v", stored)
	}
	if rows := p2pRepoTradeRows(t, db, session.ID); rows != 0 {
		t.Errorf("el rechazo por saldo dejó %d operaciones", rows)
	}
	if rows := p2pRepoLedgerRows(t, db); rows != 0 {
		t.Errorf("el rechazo por saldo dejó %d asientos", rows)
	}
	if rows := p2pRepoAuditRows(t, db, "ACCEPT", session.ID); rows != 0 {
		t.Errorf("el rechazo por saldo dejó %d auditorías ACCEPT", rows)
	}
}

func TestP2PRepositoryAcceptFuncionaEnAmbosOrdenesDeLock(t *testing.T) {
	casos := []struct {
		nombre         string
		comprarPrimero bool
	}{
		{nombre: "comprador con id menor al vendedor", comprarPrimero: true},
		{nombre: "comprador con id mayor al vendedor", comprarPrimero: false},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			db := startPostgres(t)
			repo := p2pRepoNew(db)
			playerID := seedMarketPlayer(t, db)

			var seller, buyer int64
			if caso.comprarPrimero {
				buyer = p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
				seller = p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
			} else {
				seller = p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
				buyer = p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
			}
			p2pRepoSeedAccount(t, db, seller, 0, 0)

			if caso.comprarPrimero && buyer >= seller {
				t.Fatalf("el comprador %d no tiene id menor al vendedor %d", buyer, seller)
			}
			if !caso.comprarPrimero && buyer <= seller {
				t.Fatalf("el comprador %d no tiene id mayor al vendedor %d", buyer, seller)
			}

			session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
			now := time.Now().UTC()

			if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); err != nil {
				t.Fatalf("Accept devolvió %v", err)
			}

			p2pRepoAssertAccount(t, db, model.Account{UserID: buyer, AvailableBalance: model.CreditsFromUnits(92)})
			p2pRepoAssertAccount(t, db, model.Account{UserID: seller, AvailableBalance: model.CreditsFromUnits(8)})
			p2pRepoAssertPosition(t, db, model.Position{
				UserID:            buyer,
				PlayerID:          playerID,
				AvailableQuantity: 4,
				CostBasis:         model.CreditsFromUnits(8),
			})
		})
	}
}

func TestP2PRepositoryAcceptFusionaLaPosicionExistenteDelComprador(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	p2pRepoSeedAccount(t, db, seller, 0, 0)
	buyer := p2pRepoSeedBuyer(t, db, model.CreditsFromUnits(100))
	seedMarketPosition(t, db, model.Position{
		UserID:            buyer,
		PlayerID:          playerID,
		AvailableQuantity: 2,
		CostBasis:         model.CreditsFromUnits(3),
	})
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	now := time.Now().UTC()

	if _, err := repo.Accept(t.Context(), session.Token, buyer, now, "comprador@test.local"); err != nil {
		t.Fatalf("Accept devolvió %v", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            buyer,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		CostBasis:         model.CreditsFromUnits(11),
	})
}

func TestP2PRepositoryCancelLiberaLaReservaYRegistraElEstado(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	now := time.Now().UTC().Truncate(time.Microsecond)
	actor := fmt.Sprintf("vendedor-%d@test.local", seller)

	if err := repo.Cancel(t.Context(), session.Token, seller, now, actor); err != nil {
		t.Fatalf("Cancel devolvió %v", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 10,
		CostBasis:         model.CreditsFromUnits(50),
	})

	stored := p2pRepoStoredSession(t, repo, session.Token)
	if stored.Status != model.P2PStatusCancelled {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusCancelled)
	}
	if stored.CompletedAt == nil || !stored.CompletedAt.Equal(now) {
		t.Errorf("la fecha de cancelación es %v, se esperaba %v", stored.CompletedAt, now)
	}
	if stored.BuyerID != nil {
		t.Errorf("la sesión cancelada trae comprador %v", stored.BuyerID)
	}

	if rows := p2pRepoAuditRows(t, db, "CANCEL", session.ID); rows != 1 {
		t.Errorf("la cancelación dejó %d auditorías CANCEL, se esperaba 1", rows)
	}
	if actorRead := p2pRepoAuditActor(t, db, "CANCEL", session.ID); actorRead != actor {
		t.Errorf("el actor auditado es %q, se esperaba %q", actorRead, actor)
	}
}

func TestP2PRepositoryCancelRechazaAQuienNoEsElVendedor(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	intruder := seedMarketUser(t, db)

	err := repo.Cancel(t.Context(), session.Token, intruder, time.Now().UTC(), "intruso@test.local")
	if err == nil {
		t.Fatal("Cancel aceptó a alguien que no es el vendedor")
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if stored := p2pRepoStoredSession(t, repo, session.Token); stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	if rows := p2pRepoAuditRows(t, db, "CANCEL", session.ID); rows != 0 {
		t.Errorf("la cancelación rechazada dejó %d auditorías CANCEL", rows)
	}
}

func TestP2PRepositoryCancelRechazaUnaSesionTerminal(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	seller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	session := p2pRepoOffer(t, repo, seller, playerID, 4, model.CreditsFromUnits(2))
	now := time.Now().UTC()

	if err := repo.Cancel(t.Context(), session.Token, seller, now, "vendedor@test.local"); err != nil {
		t.Fatalf("Cancel devolvió %v", err)
	}
	if err := repo.Cancel(t.Context(), session.Token, seller, now.Add(time.Minute), "vendedor@test.local"); !errors.Is(err, model.ErrP2PSessionNotLive) {
		t.Errorf("el segundo Cancel devolvió %v, se esperaba ErrP2PSessionNotLive", err)
	}

	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            seller,
		PlayerID:          playerID,
		AvailableQuantity: 10,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if rows := p2pRepoAuditRows(t, db, "CANCEL", session.ID); rows != 1 {
		t.Errorf("la sesión dejó %d auditorías CANCEL, se esperaba 1", rows)
	}
}

func TestP2PRepositoryCancelDeUnTokenInexistente(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	seller := seedMarketUser(t, db)

	err := repo.Cancel(t.Context(), p2pRepoUnknownToken, seller, time.Now().UTC(), "vendedor@test.local")
	if !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Errorf("Cancel devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}

func TestP2PRepositoryExpirePendingVenceSoloLasPendientesVencidas(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	now := time.Now().UTC().Truncate(time.Microsecond)

	dueSeller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	due := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  dueSeller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-20 * time.Minute),
		ExpiresAt: now.Add(-10 * time.Minute),
	}, "vendedor-vencido@test.local")

	futureSeller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	future := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  futureSeller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now,
		ExpiresAt: now.Add(10 * time.Minute),
	}, "vendedor-futuro@test.local")

	cancelledSeller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	cancelled := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  cancelledSeller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-20 * time.Minute),
		ExpiresAt: now.Add(-10 * time.Minute),
	}, "vendedor-cancelado@test.local")
	if err := repo.Cancel(t.Context(), cancelled.Token, cancelledSeller, now, "vendedor-cancelado@test.local"); err != nil {
		t.Fatalf("Cancel devolvió %v", err)
	}

	if err := repo.ExpirePending(t.Context(), now); err != nil {
		t.Fatalf("ExpirePending devolvió %v", err)
	}

	expired := p2pRepoStoredSession(t, repo, due.Token)
	if expired.Status != model.P2PStatusExpired {
		t.Errorf("la sesión vencida quedó en %q, se esperaba %q", expired.Status, model.P2PStatusExpired)
	}
	if expired.CompletedAt == nil || !expired.CompletedAt.Equal(now) {
		t.Errorf("la fecha de vencimiento es %v, se esperaba %v", expired.CompletedAt, now)
	}
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            dueSeller,
		PlayerID:          playerID,
		AvailableQuantity: 10,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if rows := p2pRepoAuditRows(t, db, "EXPIRE", due.ID); rows != 1 {
		t.Errorf("la sesión vencida dejó %d auditorías EXPIRE, se esperaba 1", rows)
	}
	if actorRead := p2pRepoAuditActor(t, db, "EXPIRE", due.ID); actorRead != "system/p2p-expiration" {
		t.Errorf("el actor auditado es %q, se esperaba system/p2p-expiration", actorRead)
	}

	if stored := p2pRepoStoredSession(t, repo, future.Token); stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión futura quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            futureSeller,
		PlayerID:          playerID,
		AvailableQuantity: 6,
		ReservedQuantity:  4,
		CostBasis:         model.CreditsFromUnits(50),
	})

	if stored := p2pRepoStoredSession(t, repo, cancelled.Token); stored.Status != model.P2PStatusCancelled {
		t.Errorf("la sesión cancelada quedó en %q, se esperaba %q", stored.Status, model.P2PStatusCancelled)
	}

	auditsBefore := p2pRepoAuditTotal(t, db)
	if err := repo.ExpirePending(t.Context(), now); err != nil {
		t.Fatalf("el segundo ExpirePending devolvió %v", err)
	}
	if auditsAfter := p2pRepoAuditTotal(t, db); auditsAfter != auditsBefore {
		t.Errorf("el segundo ExpirePending agregó %d auditorías", auditsAfter-auditsBefore)
	}
	if stored := p2pRepoStoredSession(t, repo, due.Token); stored.Status != model.P2PStatusExpired {
		t.Errorf("el segundo ExpirePending cambió la sesión a %q", stored.Status)
	}

	if unbalanced := p2pRepoUnbalancedGroups(t, db); len(unbalanced) != 0 {
		t.Errorf("los grupos %v no suman cero", unbalanced)
	}
}

func TestP2PRepositoryExpirePendingVenceAunqueFalteLaPosicionDelVendedor(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	now := time.Now().UTC()
	seller := p2pRepoSeedTrader(t, db, playerID, 4, model.CreditsFromUnits(20))
	session := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  seller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-20 * time.Minute),
		ExpiresAt: now.Add(-10 * time.Minute),
	}, "vendedor@test.local")

	if _, err := db.ExecContext(t.Context(),
		`DELETE FROM user_positions WHERE user_id = $1 AND player_id = $2`, seller, playerID,
	); err != nil {
		t.Fatalf("no se pudo borrar la posición: %v", err)
	}

	if err := repo.ExpirePending(t.Context(), now); err != nil {
		t.Fatalf("ExpirePending devolvió %v", err)
	}

	if stored := p2pRepoStoredSession(t, repo, session.Token); stored.Status != model.P2PStatusExpired {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusExpired)
	}
	if rows := p2pRepoAuditRows(t, db, "EXPIRE", session.ID); rows != 1 {
		t.Errorf("la sesión dejó %d auditorías EXPIRE, se esperaba 1", rows)
	}
}

func TestP2PRepositoryExpirePendingAislaElErrorConSavepoint(t *testing.T) {
	db := startPostgres(t)
	repo := p2pRepoNew(db)
	playerID := seedMarketPlayer(t, db)
	now := time.Now().UTC()

	brokenSeller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	broken := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  brokenSeller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-20 * time.Minute),
		ExpiresAt: now.Add(-10 * time.Minute),
	}, "vendedor-roto@test.local")

	saneSeller := p2pRepoSeedTrader(t, db, playerID, 10, model.CreditsFromUnits(50))
	sane := p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID:  saneSeller,
		PlayerID:  playerID,
		Quantity:  4,
		Price:     model.CreditsFromUnits(2),
		CreatedAt: now.Add(-15 * time.Minute),
		ExpiresAt: now.Add(-5 * time.Minute),
	}, "vendedor-sano@test.local")

	if _, err := db.ExecContext(t.Context(),
		`UPDATE user_positions SET reserved_quantity = 0 WHERE user_id = $1 AND player_id = $2`,
		brokenSeller, playerID,
	); err != nil {
		t.Fatalf("no se pudo corromper la reserva: %v", err)
	}

	err := repo.ExpirePending(t.Context(), now)
	if err == nil {
		t.Fatal("ExpirePending no devolvió el error de la sesión que no pudo liberar")
	}

	if stored := p2pRepoStoredSession(t, repo, broken.Token); stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión rota quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	if rows := p2pRepoAuditRows(t, db, "EXPIRE", broken.ID); rows != 0 {
		t.Errorf("la sesión rota dejó %d auditorías EXPIRE", rows)
	}

	if stored := p2pRepoStoredSession(t, repo, sane.Token); stored.Status != model.P2PStatusExpired {
		t.Errorf("la sesión sana quedó en %q, se esperaba %q", stored.Status, model.P2PStatusExpired)
	}
	p2pRepoAssertPosition(t, db, model.Position{
		UserID:            saneSeller,
		PlayerID:          playerID,
		AvailableQuantity: 10,
		CostBasis:         model.CreditsFromUnits(50),
	})
	if rows := p2pRepoAuditRows(t, db, "EXPIRE", sane.ID); rows != 1 {
		t.Errorf("la sesión sana dejó %d auditorías EXPIRE, se esperaba 1", rows)
	}

	if unbalanced := p2pRepoUnbalancedGroups(t, db); len(unbalanced) != 0 {
		t.Errorf("los grupos %v no suman cero", unbalanced)
	}
}
