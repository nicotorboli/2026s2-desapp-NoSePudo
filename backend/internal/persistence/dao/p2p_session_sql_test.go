//go:build integration

package dao_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
)

const p2pDaoUnknownToken = "00000000-0000-0000-0000-000000000000"

func p2pDaoInsert(t *testing.T, sessionDao *dao.P2PSessionSql, tx *sql.Tx, session model.P2PSession) model.P2PSession {
	t.Helper()

	stored, err := sessionDao.Insert(t.Context(), tx, session)
	if err != nil {
		t.Fatalf("Insert devolvió %v", err)
	}

	return stored
}

func p2pDaoUpdateStatus(t *testing.T, db *sql.DB, sessionDao *dao.P2PSessionSql, session model.P2PSession) {
	t.Helper()

	tx := beginTx(t, db)
	if err := sessionDao.UpdateStatus(t.Context(), tx, session); err != nil {
		t.Fatalf("UpdateStatus devolvió %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("no se pudo confirmar el cambio de estado: %v", err)
	}
}

func p2pDaoPending(t *testing.T, sessionDao *dao.P2PSessionSql, sellerID, playerID, quantity int64, price model.Credits) model.P2PSession {
	t.Helper()

	return p2pDaoInsert(t, sessionDao, nil, model.P2PSession{
		SellerID: sellerID,
		PlayerID: playerID,
		Quantity: quantity,
		Price:    price,
	})
}

func p2pDaoAt(t *testing.T, sessionDao *dao.P2PSessionSql, sellerID, playerID int64, createdAt, expiresAt time.Time) model.P2PSession {
	t.Helper()

	return p2pDaoInsert(t, sessionDao, nil, model.P2PSession{
		SellerID:  sellerID,
		PlayerID:  playerID,
		Quantity:  2,
		Price:     model.CreditsFromUnits(1),
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	})
}

func TestP2PSessionSqlInsertUsaPendienteYVencimientoDeCincoMinutos(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)

	stored := p2pDaoPending(t, sessionDao, seedUser(t, db), seedPlayer(t, db), 4, model.CreditsFromUnits(2))

	if stored.ID == 0 {
		t.Error("la sesión insertada no tiene identificador")
	}
	if stored.Token == "" {
		t.Error("la sesión insertada no tiene token")
	}
	if stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
	if stored.CreatedAt.IsZero() {
		t.Error("la sesión insertada no tiene fecha de creación")
	}
	if expires := stored.ExpiresAt.Sub(stored.CreatedAt); expires != 5*time.Minute {
		t.Errorf("la sesión vence en %v, se esperaba una ventana de cinco minutos", expires)
	}
	if stored.BuyerID != nil || stored.CompletedAt != nil {
		t.Errorf("la sesión pendiente trae comprador %v o completado %v", stored.BuyerID, stored.CompletedAt)
	}
}

func TestP2PSessionSqlInsertRespetaLasFechasExplicitas(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	createdAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	expiresAt := createdAt.Add(20 * time.Minute)

	stored := p2pDaoInsert(t, sessionDao, nil, model.P2PSession{
		SellerID:  seedUser(t, db),
		PlayerID:  seedPlayer(t, db),
		Quantity:  3,
		Price:     model.CreditsFromUnits(1),
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	})

	if !stored.CreatedAt.Equal(createdAt) {
		t.Errorf("la fecha de creación es %v, se esperaba %v", stored.CreatedAt, createdAt)
	}
	if !stored.ExpiresAt.Equal(expiresAt) {
		t.Errorf("la fecha de vencimiento es %v, se esperaba %v", stored.ExpiresAt, expiresAt)
	}
	if stored.Status != model.P2PStatusPending {
		t.Errorf("la sesión quedó en %q, se esperaba %q", stored.Status, model.P2PStatusPending)
	}
}

func TestP2PSessionSqlGetByTokenDevuelveLaSesionPendiente(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	sellerID := seedUser(t, db)
	playerID := seedPlayer(t, db)
	stored := p2pDaoPending(t, sessionDao, sellerID, playerID, 4, model.CreditsFromUnits(2))
	sellerEmail := p2pDaoEmail(t, db, sellerID)

	read, err := sessionDao.GetByToken(t.Context(), stored.Token)
	if err != nil {
		t.Fatalf("GetByToken devolvió %v", err)
	}

	if read.ID != stored.ID || read.Token != stored.Token {
		t.Errorf("la sesión leída es %+v, se esperaba la %d con token %s", read, stored.ID, stored.Token)
	}
	if read.SellerID != sellerID || read.SellerEmail != sellerEmail {
		t.Errorf("el vendedor leído es %d <%s>, se esperaba %d <%s>", read.SellerID, read.SellerEmail, sellerID, sellerEmail)
	}
	if read.PlayerID != playerID || read.Quantity != 4 || read.Price != model.CreditsFromUnits(2) {
		t.Errorf("los datos del jugador leídos son %+v", read)
	}
	if read.Status != model.P2PStatusPending {
		t.Errorf("la sesión leída quedó en %q, se esperaba %q", read.Status, model.P2PStatusPending)
	}
	if read.BuyerID != nil || read.BuyerEmail != "" || read.CompletedAt != nil {
		t.Errorf("la sesión pendiente leída trae comprador %v <%s> o completado %v", read.BuyerID, read.BuyerEmail, read.CompletedAt)
	}
	if !read.CreatedAt.Equal(stored.CreatedAt) || !read.ExpiresAt.Equal(stored.ExpiresAt) {
		t.Errorf("las fechas leídas son %v y %v, se esperaban %v y %v",
			read.CreatedAt, read.ExpiresAt, stored.CreatedAt, stored.ExpiresAt)
	}
}

func TestP2PSessionSqlGetByTokenDevuelveCompradorYCompletado(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	sellerID := seedUser(t, db)
	buyerID := seedUser(t, db)
	playerID := seedPlayer(t, db)
	stored := p2pDaoPending(t, sessionDao, sellerID, playerID, 4, model.CreditsFromUnits(2))
	completedAt := time.Date(2026, 3, 1, 12, 0, 0, 123456000, time.UTC)

	completed := stored
	completed.Status = model.P2PStatusCompleted
	completed.BuyerID = &buyerID
	completed.CompletedAt = &completedAt
	p2pDaoUpdateStatus(t, db, sessionDao, completed)

	read, err := sessionDao.GetByToken(t.Context(), stored.Token)
	if err != nil {
		t.Fatalf("GetByToken devolvió %v", err)
	}

	if read.Status != model.P2PStatusCompleted {
		t.Errorf("la sesión leída quedó en %q, se esperaba %q", read.Status, model.P2PStatusCompleted)
	}
	if read.BuyerID == nil || *read.BuyerID != buyerID {
		t.Errorf("el comprador leído es %v, se esperaba %d", read.BuyerID, buyerID)
	}
	if read.BuyerEmail != p2pDaoEmail(t, db, buyerID) {
		t.Errorf("el email del comprador es %q", read.BuyerEmail)
	}
	if read.CompletedAt == nil || !read.CompletedAt.Equal(completedAt) {
		t.Errorf("la fecha de completado es %v, se esperaba %v", read.CompletedAt, completedAt)
	}
}

func TestP2PSessionSqlGetByTokenInexistente(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)

	if _, err := sessionDao.GetByToken(t.Context(), p2pDaoUnknownToken); !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Errorf("GetByToken devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}

func TestP2PSessionSqlLockByTokenDentroDeLaTransaccion(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	stored := p2pDaoPending(t, sessionDao, seedUser(t, db), seedPlayer(t, db), 4, model.CreditsFromUnits(2))

	tx := beginTx(t, db)
	locked, err := sessionDao.LockByToken(t.Context(), tx, stored.Token)
	if err != nil {
		t.Fatalf("LockByToken devolvió %v", err)
	}
	if locked.ID != stored.ID || locked.Token != stored.Token || locked.Status != model.P2PStatusPending {
		t.Errorf("la sesión bloqueada es %+v", locked)
	}

	if _, lockErr := sessionDao.LockByToken(t.Context(), tx, p2pDaoUnknownToken); !errors.Is(lockErr, model.ErrP2PSessionNotFound) {
		t.Errorf("LockByToken de un token inexistente devolvió %v, se esperaba ErrP2PSessionNotFound", lockErr)
	}
}

func TestP2PSessionSqlLockByTokenSinTransaccionEsRechazado(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)

	if _, err := sessionDao.LockByToken(t.Context(), nil, p2pDaoUnknownToken); err == nil {
		t.Error("LockByToken aceptó una transacción nil")
	}
}

func TestP2PSessionSqlUpdateStatusPersisteEstadoCompradorYCompletado(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	buyerID := seedUser(t, db)
	stored := p2pDaoPending(t, sessionDao, seedUser(t, db), seedPlayer(t, db), 4, model.CreditsFromUnits(2))
	completedAt := time.Date(2026, 3, 1, 12, 0, 0, 654321000, time.UTC)

	completed := stored
	completed.Status = model.P2PStatusCompleted
	completed.BuyerID = &buyerID
	completed.CompletedAt = &completedAt
	p2pDaoUpdateStatus(t, db, sessionDao, completed)

	read, err := sessionDao.GetByToken(t.Context(), stored.Token)
	if err != nil {
		t.Fatalf("GetByToken devolvió %v", err)
	}
	if read.Status != model.P2PStatusCompleted {
		t.Errorf("el estado persistido es %q, se esperaba %q", read.Status, model.P2PStatusCompleted)
	}
	if read.BuyerID == nil || *read.BuyerID != buyerID {
		t.Errorf("el comprador persistido es %v, se esperaba %d", read.BuyerID, buyerID)
	}
	if read.CompletedAt == nil || !read.CompletedAt.Equal(completedAt) {
		t.Errorf("la fecha de completado persistida es %v, se esperaba %v", read.CompletedAt, completedAt)
	}
}

func TestP2PSessionSqlUpdateStatusInexistente(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)

	err := sessionDao.UpdateStatus(t.Context(), nil, model.P2PSession{ID: 999999, Status: model.P2PStatusCancelled})
	if !errors.Is(err, model.ErrP2PSessionNotFound) {
		t.Errorf("UpdateStatus devolvió %v, se esperaba ErrP2PSessionNotFound", err)
	}
}

func TestP2PSessionSqlListPendingExpiredSoloLasVencidasEnOrden(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	sellerID := seedUser(t, db)
	playerID := seedPlayer(t, db)
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)

	oldest := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-30*time.Minute), now.Add(-20*time.Minute))
	middle := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-20*time.Minute), now.Add(-10*time.Minute))
	exact := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-5*time.Minute), now)
	p2pDaoAt(t, sessionDao, sellerID, playerID, now, now.Add(10*time.Minute))

	cancelled := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-30*time.Minute), now.Add(-20*time.Minute))
	cancelled.Status = model.P2PStatusCancelled
	p2pDaoUpdateStatus(t, db, sessionDao, cancelled)

	expired := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-30*time.Minute), now.Add(-20*time.Minute))
	expired.Status = model.P2PStatusExpired
	p2pDaoUpdateStatus(t, db, sessionDao, expired)

	buyerID := seedUser(t, db)
	completedAt := now.Add(-15 * time.Minute)
	completed := p2pDaoAt(t, sessionDao, sellerID, playerID, now.Add(-30*time.Minute), now.Add(-20*time.Minute))
	completed.Status = model.P2PStatusCompleted
	completed.BuyerID = &buyerID
	completed.CompletedAt = &completedAt
	p2pDaoUpdateStatus(t, db, sessionDao, completed)

	tx := beginTx(t, db)
	list, err := sessionDao.ListPendingExpired(t.Context(), tx, now)
	if err != nil {
		t.Fatalf("ListPendingExpired devolvió %v", err)
	}

	want := []model.P2PSession{oldest, middle, exact}
	if len(list) != len(want) {
		t.Fatalf("ListPendingExpired devolvió %d sesiones, se esperaban %d: %+v", len(list), len(want), list)
	}
	for i := range want {
		if list[i].ID != want[i].ID {
			t.Errorf("en la posición %d vino la sesión %d, se esperaba la %d", i, list[i].ID, want[i].ID)
		}
	}
}

func TestP2PSessionSqlListPendingExpiredSinTransaccionEsRechazado(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)

	if _, err := sessionDao.ListPendingExpired(t.Context(), nil, time.Now()); err == nil {
		t.Error("ListPendingExpired aceptó una transacción nil")
	}
}

func TestP2PSessionSqlListPendingExpiredSinVencidas(t *testing.T) {
	db := startPostgres(t)
	sessionDao := dao.NewP2PSessionDao(db)
	sellerID := seedUser(t, db)
	playerID := seedPlayer(t, db)
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	p2pDaoAt(t, sessionDao, sellerID, playerID, now, now.Add(10*time.Minute))

	tx := beginTx(t, db)
	list, err := sessionDao.ListPendingExpired(t.Context(), tx, now)
	if err != nil {
		t.Fatalf("ListPendingExpired devolvió %v", err)
	}
	if len(list) != 0 {
		t.Errorf("ListPendingExpired devolvió %+v, se esperaba vacío", list)
	}
}

func p2pDaoEmail(t *testing.T, db *sql.DB, userID int64) string {
	t.Helper()

	user, err := dao.NewUserDao(db).GetByID(t.Context(), userID)
	if err != nil {
		t.Fatalf("GetByID del usuario %d devolvió %v", userID, err)
	}

	return user.Email
}
