package service

import (
	"testing"

	"github.com/nicotorboli/2026s2-desapp-NoSePudo/backend/internal/dto"
)

func TestCopyRankingItem_DeepCopiesScoreAndPrice(t *testing.T) {
	score := 1.5
	price := "10.0000"
	original := dto.PlayerRankingItemResponse{ID: 1, Score: &score, Price: &price}

	copied := copyRankingItem(original)

	if copied.Score == original.Score || copied.Price == original.Price {
		t.Fatal("Score/Price deberían apuntar a copias nuevas, no a los punteros originales")
	}

	*copied.Score = 999
	*copied.Price = "999.0000"

	if *original.Score != 1.5 || *original.Price != "10.0000" {
		t.Fatal("mutar la copia afectó al original")
	}
}

func TestCopyRankingItem_NilPointersStayNil(t *testing.T) {
	original := dto.PlayerRankingItemResponse{ID: 1}

	copied := copyRankingItem(original)

	if copied.Score != nil || copied.Price != nil {
		t.Fatalf("Score/Price deberían seguir nil, got %v %v", copied.Score, copied.Price)
	}
}

func TestRankingPage_CopiesOnlyTheRequestedSlice(t *testing.T) {
	items := make([]dto.PlayerRankingItemResponse, 100)
	for i := range items {
		score := float64(i)
		items[i] = dto.PlayerRankingItemResponse{ID: int64(i), Score: &score}
	}

	page, total := rankingPage(items, 10, 5)

	if total != 100 {
		t.Fatalf("total esperado 100, got %d", total)
	}
	if len(page) != 5 {
		t.Fatalf("esperaba 5 elementos, got %d", len(page))
	}
	if page[0].Score == items[10].Score {
		t.Fatal("la página no debería compartir puntero con el slice original")
	}

	*page[0].Score = -1
	if *items[10].Score != 10 {
		t.Fatalf("mutar la página afectó al slice de origen (y por extensión, al cache): %v", *items[10].Score)
	}
}

func TestRankingPage_OffsetBeyondTotalReturnsEmptyPage(t *testing.T) {
	items := make([]dto.PlayerRankingItemResponse, 3)
	for i := range items {
		items[i] = dto.PlayerRankingItemResponse{ID: int64(i)}
	}

	page, total := rankingPage(items, 10, 5)

	if total != 3 {
		t.Fatalf("total esperado 3, got %d", total)
	}
	if len(page) != 0 {
		t.Fatalf("esperaba una página vacía, got %d elementos", len(page))
	}
}

func TestRankingPage_EndClampedToTotal(t *testing.T) {
	items := make([]dto.PlayerRankingItemResponse, 3)
	for i := range items {
		items[i] = dto.PlayerRankingItemResponse{ID: int64(i)}
	}

	page, total := rankingPage(items, 1, 10)

	if total != 3 {
		t.Fatalf("total esperado 3, got %d", total)
	}
	if len(page) != 2 {
		t.Fatalf("esperaba 2 elementos (offset 1 de 3), got %d", len(page))
	}
}
