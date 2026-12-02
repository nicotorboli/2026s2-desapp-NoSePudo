//go:build integration

package repository_test

import (
	"database/sql"
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/model"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/dao"
	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/persistence/repository"
)

func p2pRepoNew(db *sql.DB) *repository.P2PRepository {
	return repository.NewP2PRepository(
		db,
		dao.NewP2PSessionDao(db),
		dao.NewPositionDao(db),
		dao.NewAccountDao(db),
		dao.NewTradeDao(db),
		dao.NewLedgerDao(db),
		dao.NewAuditDao(db),
		dao.NewPlayerDao(db),
		dao.NewUserDao(db),
	)
}

func p2pRepoNewSinAuditoria(db *sql.DB) *repository.P2PRepository {
	return repository.NewP2PRepository(
		db,
		dao.NewP2PSessionDao(db),
		dao.NewPositionDao(db),
		dao.NewAccountDao(db),
		dao.NewTradeDao(db),
		dao.NewLedgerDao(db),
		nil,
		dao.NewPlayerDao(db),
		dao.NewUserDao(db),
	)
}

func p2pRepoSeedAccount(t *testing.T, db *sql.DB, userID int64, available, reserved model.Credits) {
	t.Helper()

	seedMarketAccount(t, db, model.Account{
		UserID:           userID,
		AvailableBalance: available,
		ReservedBalance:  reserved,
	})
}

func p2pRepoSeedTrader(t *testing.T, db *sql.DB, playerID, tokens int64, costBasis model.Credits) int64 {
	t.Helper()

	userID := seedMarketUser(t, db)
	seedMarketPosition(t, db, model.Position{
		UserID:            userID,
		PlayerID:          playerID,
		AvailableQuantity: tokens,
		CostBasis:         costBasis,
	})

	return userID
}

func p2pRepoSeedBuyer(t *testing.T, db *sql.DB, balance model.Credits) int64 {
	t.Helper()

	userID := seedMarketUser(t, db)
	p2pRepoSeedAccount(t, db, userID, balance, 0)

	return userID
}

func p2pRepoUserEmail(t *testing.T, db *sql.DB, userID int64) string {
	t.Helper()

	user, err := dao.NewUserDao(db).GetByID(t.Context(), userID)
	if err != nil {
		t.Fatalf("GetByID del usuario %d devolvió %v", userID, err)
	}

	return user.Email
}

func p2pRepoCreateOffer(t *testing.T, repo *repository.P2PRepository, session model.P2PSession, actor string) model.P2PSession {
	t.Helper()

	created, err := repo.Create(t.Context(), session, actor)
	if err != nil {
		t.Fatalf("Create devolvió %v", err)
	}

	return created
}

func p2pRepoOffer(t *testing.T, repo *repository.P2PRepository, sellerID, playerID, quantity int64, price model.Credits) model.P2PSession {
	t.Helper()

	return p2pRepoCreateOffer(t, repo, model.P2PSession{
		SellerID: sellerID,
		PlayerID: playerID,
		Quantity: quantity,
		Price:    price,
	}, "vendedor@test.local")
}

func p2pRepoStoredSession(t *testing.T, repo *repository.P2PRepository, token string) model.P2PSession {
	t.Helper()

	session, err := repo.GetByToken(t.Context(), token)
	if err != nil {
		t.Fatalf("GetByToken devolvió %v", err)
	}

	return session
}

func p2pRepoStoredAccount(t *testing.T, db *sql.DB, userID int64) model.Account {
	t.Helper()

	account, err := dao.NewAccountDao(db).GetByUser(t.Context(), userID)
	if err != nil {
		t.Fatalf("GetByUser devolvió %v", err)
	}

	return account
}

func p2pRepoStoredPosition(t *testing.T, db *sql.DB, userID, playerID int64) model.Position {
	t.Helper()

	positions, err := dao.NewPositionDao(db).ListByUser(t.Context(), userID)
	if err != nil {
		t.Fatalf("ListByUser devolvió %v", err)
	}

	for _, position := range positions {
		if position.PlayerID == playerID {
			return position
		}
	}

	t.Fatalf("no existe una posición del usuario %d en el jugador %d", userID, playerID)

	return model.Position{}
}

func p2pRepoHasPosition(t *testing.T, db *sql.DB, userID, playerID int64) bool {
	t.Helper()

	positions, err := dao.NewPositionDao(db).ListByUser(t.Context(), userID)
	if err != nil {
		t.Fatalf("ListByUser devolvió %v", err)
	}

	for _, position := range positions {
		if position.PlayerID == playerID {
			return true
		}
	}

	return false
}

func p2pRepoTradeRows(t *testing.T, db *sql.DB, sessionID int64) int {
	t.Helper()

	var rows int
	err := db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM market_trades WHERE p2p_session_id = $1`, sessionID,
	).Scan(&rows)
	if err != nil {
		t.Fatalf("no se pudieron contar las operaciones p2p: %v", err)
	}

	return rows
}

func p2pRepoSessionRows(t *testing.T, db *sql.DB, sellerID int64) int {
	t.Helper()

	var rows int
	err := db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM p2p_sessions WHERE seller_id = $1`, sellerID,
	).Scan(&rows)
	if err != nil {
		t.Fatalf("no se pudieron contar las sesiones p2p: %v", err)
	}

	return rows
}

func p2pRepoAuditRows(t *testing.T, db *sql.DB, action string, entityID int64) int {
	t.Helper()

	var rows int
	err := db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM player_audit_logs
		 WHERE entity_type = 'p2p_session' AND action = $1 AND entity_id = $2`,
		action, entityID,
	).Scan(&rows)
	if err != nil {
		t.Fatalf("no se pudieron contar las auditorías p2p: %v", err)
	}

	return rows
}

func p2pRepoAuditTotal(t *testing.T, db *sql.DB) int {
	t.Helper()

	var rows int
	err := db.QueryRowContext(t.Context(),
		`SELECT COUNT(*) FROM player_audit_logs WHERE entity_type = 'p2p_session'`,
	).Scan(&rows)
	if err != nil {
		t.Fatalf("no se pudieron contar las auditorías p2p: %v", err)
	}

	return rows
}

func p2pRepoAuditActor(t *testing.T, db *sql.DB, action string, entityID int64) string {
	t.Helper()

	var actor string
	err := db.QueryRowContext(t.Context(),
		`SELECT actor FROM player_audit_logs
		 WHERE entity_type = 'p2p_session' AND action = $1 AND entity_id = $2
		 ORDER BY id DESC LIMIT 1`,
		action, entityID,
	).Scan(&actor)
	if err != nil {
		t.Fatalf("no se pudo leer el actor de la auditoría p2p: %v", err)
	}

	return actor
}

func p2pRepoUnbalancedGroups(t *testing.T, db *sql.DB) []int64 {
	t.Helper()

	groups, err := dao.NewLedgerDao(db).UnbalancedSettlementGroups(t.Context())
	if err != nil {
		t.Fatalf("UnbalancedSettlementGroups devolvió %v", err)
	}

	return groups
}

func p2pRepoLedgerTotals(t *testing.T, db *sql.DB, tradeID, buyerID, sellerID int64) (int, int, model.Credits, model.Credits) {
	t.Helper()

	var (
		entries int
		groups  int
		buyer   int64
		seller  int64
	)
	err := db.QueryRowContext(t.Context(),
		`SELECT COUNT(*), COUNT(DISTINCT settlement_group),
		        COALESCE(SUM(amount) FILTER (WHERE user_id = $2), 0),
		        COALESCE(SUM(amount) FILTER (WHERE user_id = $3), 0)
		 FROM ledger_entries WHERE trade_id = $1`,
		tradeID, buyerID, sellerID,
	).Scan(&entries, &groups, &buyer, &seller)
	if err != nil {
		t.Fatalf("no se pudieron leer los asientos p2p: %v", err)
	}

	return entries, groups, model.Credits(buyer), model.Credits(seller)
}

func p2pRepoLedgerRows(t *testing.T, db *sql.DB) int {
	t.Helper()

	var rows int
	err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM ledger_entries`).Scan(&rows)
	if err != nil {
		t.Fatalf("no se pudieron contar los asientos: %v", err)
	}

	return rows
}
