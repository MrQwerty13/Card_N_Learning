package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Seed the legacy passwordless local user (id 1) the way the old
	// pre-login code did — the first registration must claim it.
	if _, err := db.ExecContext(ctx,
		`INSERT INTO users (id, created_at) VALUES (1, ?)`,
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("seed legacy user: %v", err)
	}
	return db
}

func TestMigrateIdempotent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	for _, table := range []string{"users", "decks", "cards", "reviews", "translation_cache", "sessions", "schema_migrations"} {
		var n int
		err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing (n=%d, err=%v)", table, n, err)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	files, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if count != len(files) {
		t.Errorf("migrations applied = %d, want %d", count, len(files))
	}
}

func TestCreateUserClaimAndLogin(t *testing.T) {
	db := openTestDB(t) // seeds the legacy passwordless user id 1
	ctx := context.Background()
	repo := NewUserRepo(db)
	now := time.Now().UTC()

	// A passwordless legacy row is not a registered account yet.
	if n, err := repo.Count(ctx); err != nil || n != 0 {
		t.Fatalf("Count before registration = %d, %v; want 0", n, err)
	}

	// The first registration claims the legacy user.
	u, err := repo.CreateUser(ctx, "owner", "hash-1", now)
	if err != nil {
		t.Fatalf("first CreateUser: %v", err)
	}
	if u.ID != 1 || u.Login != "owner" || u.PasswordHash != "hash-1" {
		t.Fatalf("claimed user = %+v", u)
	}
	got, err := repo.GetByLogin(ctx, "owner")
	if err != nil || got.ID != 1 {
		t.Fatalf("GetByLogin = %+v, %v", got, err)
	}
	if n, err := repo.Count(ctx); err != nil || n != 1 {
		t.Errorf("Count = %d, %v; want 1", n, err)
	}

	// Duplicate login is rejected.
	if _, err := repo.CreateUser(ctx, "owner", "hash-2", now); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("duplicate err = %v, want duplicate", err)
	}

	// A distinct login becomes a new user.
	u3, err := repo.CreateUser(ctx, "guest", "hash-3", now)
	if err != nil || u3.ID != 2 || u3.Login != "guest" {
		t.Fatalf("second user = %+v, %v", u3, err)
	}
	if n, _ := repo.Count(ctx); n != 2 {
		t.Errorf("Count = %d, want 2", n)
	}

	// TouchLogin stamps last-login.
	later := now.Add(time.Hour)
	if err := repo.TouchLogin(ctx, 1, later); err != nil {
		t.Fatalf("TouchLogin: %v", err)
	}
	if u1, _ := repo.GetByID(ctx, 1); !u1.LastLoginAt.Equal(later) {
		t.Errorf("LastLoginAt = %v, want %v", u1.LastLoginAt, later)
	}

	if _, err := repo.GetByID(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing user err = %v", err)
	}
}

func TestSessionRepoLifecycle(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewSessionRepo(db)
	now := time.Now().UTC()
	s := domain.Session{
		TokenHash: "hash-1", UserID: 1,
		CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	if err := repo.Create(ctx, s); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := repo.Get(ctx, "hash-1")
	if err != nil || got.UserID != 1 || !got.ExpiresAt.Equal(s.ExpiresAt) {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := repo.Get(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing session err = %v", err)
	}
	// Expired sessions are swept; live ones stay.
	live := domain.Session{TokenHash: "hash-2", UserID: 1, CreatedAt: now, ExpiresAt: now.Add(2 * time.Hour)}
	if err := repo.Create(ctx, live); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteExpired(ctx, now.Add(time.Hour)); err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if _, err := repo.Get(ctx, "hash-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired session still present")
	}
	if _, err := repo.Get(ctx, "hash-2"); err != nil {
		t.Errorf("live session removed: %v", err)
	}
	if err := repo.Delete(ctx, "hash-2"); err != nil {
		t.Errorf("Delete: %v", err)
	}
	if err := repo.Delete(ctx, "hash-2"); err != nil {
		t.Errorf("second Delete err = %v", err)
	}
}

func TestDeckCRUDAndCounters(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewDeckRepo(db)
	cards := NewCardRepo(db)
	now := time.Now().UTC()

	deck := domain.Deck{UserID: 1, Title: "Тема", Language: domain.LangEN, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, &deck); err != nil || deck.ID == 0 {
		t.Fatalf("Create: %v, id=%d", err, deck.ID)
	}

	// one due card, one not due
	past := now.Add(-time.Hour)
	future := now.Add(24 * time.Hour)
	for _, c := range []domain.Card{
		{UserID: 1, DeckID: deck.ID, Word: "cat", Translation: "кот", Status: domain.StatusNew, Box: 1, NextReviewAt: past, CreatedAt: now, UpdatedAt: now},
		{UserID: 1, DeckID: deck.ID, Word: "dog", Translation: "собака", Status: domain.StatusLearning, Box: 2, NextReviewAt: future, CreatedAt: now, UpdatedAt: now},
	} {
		if err := cards.Create(ctx, &c); err != nil {
			t.Fatalf("card Create: %v", err)
		}
	}

	list, err := repo.List(ctx, 1, now)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v, n=%d", err, len(list))
	}
	if list[0].CardCount != 2 || list[0].DueCount != 1 {
		t.Errorf("counts = %d/%d, want 2/1", list[0].CardCount, list[0].DueCount)
	}

	// another user sees nothing
	if got, err := repo.List(ctx, 2, now); err != nil || len(got) != 0 {
		t.Errorf("other user list = %v, %v", got, err)
	}
	if _, err := repo.Get(ctx, 2, deck.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("other user Get err = %v, want ErrNotFound", err)
	}

	title := "Новое имя"
	if err := repo.Update(ctx, 1, deck.ID, domain.DeckUpdate{Title: &title}, now); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := repo.Get(ctx, 1, deck.ID)
	if err != nil || got.Title != title {
		t.Errorf("Get after update = %+v, %v", got, err)
	}

	if err := repo.Delete(ctx, 1, deck.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Get(ctx, 1, deck.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get after delete err = %v", err)
	}
	if err := repo.Delete(ctx, 1, deck.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second Delete err = %v", err)
	}
}

func TestCardDuplicateWithinDeck(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	deck1 := domain.Deck{UserID: 1, Title: "A", Language: domain.LangDE, CreatedAt: now, UpdatedAt: now}
	deck2 := domain.Deck{UserID: 1, Title: "B", Language: domain.LangDE, CreatedAt: now, UpdatedAt: now}
	_ = NewDeckRepo(db).Create(ctx, &deck1)
	_ = NewDeckRepo(db).Create(ctx, &deck2)
	repo := NewCardRepo(db)

	base := domain.Card{UserID: 1, DeckID: deck1.ID, Translation: "дом", Status: domain.StatusNew, Box: 1, NextReviewAt: now, CreatedAt: now, UpdatedAt: now}
	base.Word = "Haus"
	if err := repo.Create(ctx, &base); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// duplicate: different case and padding → ErrDuplicate
	dup := base
	dup.Word = "  haus  "
	err := repo.Create(ctx, &dup)
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("duplicate err = %v, want ErrDuplicate", err)
	}

	// same word in another deck is fine
	same := base
	same.DeckID = deck2.ID
	if err := repo.Create(ctx, &same); err != nil {
		t.Errorf("same word in other deck: %v", err)
	}
}

func TestCardBatchRollback(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	deck := domain.Deck{UserID: 1, Title: "A", Language: domain.LangEN, CreatedAt: now, UpdatedAt: now}
	_ = NewDeckRepo(db).Create(ctx, &deck)
	repo := NewCardRepo(db)

	mk := func(word string) domain.Card {
		return domain.Card{UserID: 1, DeckID: deck.ID, Word: word, Translation: "т", Status: domain.StatusNew, Box: 1, NextReviewAt: now, CreatedAt: now, UpdatedAt: now}
	}
	batch := []domain.Card{mk("one"), mk("two"), mk("ONE")} // "ONE" clashes with "one"
	if err := repo.CreateBatch(ctx, batch); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("CreateBatch err = %v, want ErrDuplicate", err)
	}
	all, err := repo.ListByDeck(ctx, 1, deck.ID, "")
	if err != nil || len(all) != 0 {
		t.Errorf("rollback failed, cards = %d, err = %v", len(all), err)
	}
}

func TestCardDueOrderAndLimit(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	deck := domain.Deck{UserID: 1, Title: "A", Language: domain.LangEN, CreatedAt: now, UpdatedAt: now}
	_ = NewDeckRepo(db).Create(ctx, &deck)
	repo := NewCardRepo(db)

	times := []time.Time{now.Add(-48 * time.Hour), now.Add(-1 * time.Hour), now, now.Add(time.Hour)}
	words := []string{"oldest", "older", "due", "future"}
	for i, tm := range times {
		c := domain.Card{UserID: 1, DeckID: deck.ID, Word: words[i], Translation: "т",
			Status: domain.StatusNew, Box: 1, NextReviewAt: tm, CreatedAt: now, UpdatedAt: now}
		if err := repo.Create(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}

	due, err := repo.Due(ctx, 1, nil, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 3 {
		t.Fatalf("due = %d, want 3", len(due))
	}
	if due[0].Word != "oldest" || due[1].Word != "older" || due[2].Word != "due" {
		t.Errorf("order = %s, %s, %s", due[0].Word, due[1].Word, due[2].Word)
	}

	limited, err := repo.Due(ctx, 1, nil, now, 2)
	if err != nil || len(limited) != 2 || limited[0].Word != "oldest" {
		t.Errorf("limited = %+v, %v", limited, err)
	}

	onlyDeck, err := repo.Due(ctx, 1, []int64{deck.ID}, now, 0)
	if err != nil || len(onlyDeck) != 3 {
		t.Errorf("deck filter = %d, %v", len(onlyDeck), err)
	}
	other, err := repo.Due(ctx, 1, []int64{999}, now, 0)
	if err != nil || len(other) != 0 {
		t.Errorf("empty deck filter = %d, %v", len(other), err)
	}
}

func TestCardSearchUpdateDelete(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	deck := domain.Deck{UserID: 1, Title: "A", Language: domain.LangFR, CreatedAt: now, UpdatedAt: now}
	_ = NewDeckRepo(db).Create(ctx, &deck)
	repo := NewCardRepo(db)

	for _, c := range []domain.Card{
		{Word: "chat", Translation: "кот", Status: domain.StatusNew, Box: 1},
		{Word: "chien", Translation: "собака", Status: domain.StatusNew, Box: 1},
	} {
		c.UserID, c.DeckID, c.NextReviewAt, c.CreatedAt, c.UpdatedAt = 1, deck.ID, now, now, now
		if err := repo.Create(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}

	byWord, err := repo.ListByDeck(ctx, 1, deck.ID, "CHA")
	if err != nil || len(byWord) != 1 || byWord[0].Word != "chat" {
		t.Errorf("search by word = %+v, %v", byWord, err)
	}
	byTrans, err := repo.ListByDeck(ctx, 1, deck.ID, "СОБАК")
	if err != nil || len(byTrans) != 1 || byTrans[0].Word != "chien" {
		t.Errorf("search by translation = %+v, %v", byTrans, err)
	}

	// update: move + change translation
	var cardID int64
	all, _ := repo.ListByDeck(ctx, 1, deck.ID, "")
	cardID = all[0].ID
	newTrans := "котёнок"
	if err := repo.Update(ctx, 1, cardID, domain.CardUpdate{Translation: &newTrans}, now); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := repo.Get(ctx, 1, cardID)
	if err != nil || got.Translation != newTrans {
		t.Errorf("Get = %+v, %v", got, err)
	}
	if err := repo.Update(ctx, 2, cardID, domain.CardUpdate{Translation: &newTrans}, now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign update err = %v", err)
	}

	// schedule update
	sched := domain.Schedule{Box: 3, Status: domain.StatusLearning, NextReviewAt: now.AddDate(0, 0, 4)}
	if err := repo.UpdateSchedule(ctx, 1, cardID, sched, now); err != nil {
		t.Fatalf("UpdateSchedule: %v", err)
	}
	got, _ = repo.Get(ctx, 1, cardID)
	if got.Box != 3 || got.Status != domain.StatusLearning {
		t.Errorf("schedule = %+v", got)
	}

	if err := repo.Delete(ctx, 1, cardID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := repo.Delete(ctx, 1, cardID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second Delete err = %v", err)
	}
}

func TestDeckDeleteCascadesCards(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	deck := domain.Deck{UserID: 1, Title: "A", Language: domain.LangEN, CreatedAt: now, UpdatedAt: now}
	deckRepo := NewDeckRepo(db)
	_ = deckRepo.Create(ctx, &deck)
	card := domain.Card{UserID: 1, DeckID: deck.ID, Word: "x", Translation: "у", Status: domain.StatusNew, Box: 1, NextReviewAt: now, CreatedAt: now, UpdatedAt: now}
	if err := NewCardRepo(db).Create(ctx, &card); err != nil {
		t.Fatal(err)
	}
	if err := deckRepo.Delete(ctx, 1, deck.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := NewCardRepo(db).Get(ctx, 1, card.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("card survived deck delete: %v", err)
	}
}

func TestCardForeignKeyEnforced(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	repo := NewCardRepo(db)
	bad := domain.Card{UserID: 1, DeckID: 999, Word: "x", Translation: "у", Status: domain.StatusNew, Box: 1, NextReviewAt: now, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, &bad); err == nil {
		t.Fatal("FK violation must fail")
	}
}

func TestTranslationCache(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := NewCacheRepo(db)
	now := time.Now().UTC()

	if _, ok, err := repo.Get(ctx, domain.LangEN, domain.LangRU, "hello"); err != nil || ok {
		t.Errorf("empty cache = %v, %v", ok, err)
	}
	if err := repo.Put(ctx, domain.LangEN, domain.LangRU, "hello", "привет", "fake", now); err != nil {
		t.Fatal(err)
	}
	got, ok, err := repo.Get(ctx, domain.LangEN, domain.LangRU, "hello")
	if err != nil || !ok || got != "привет" {
		t.Errorf("Get = %q, %v, %v", got, ok, err)
	}
	// other direction / language pair is a different key
	if _, ok, _ := repo.Get(ctx, domain.LangRU, domain.LangEN, "hello"); ok {
		t.Error("cross-language hit must not happen")
	}
	// replace works
	if err := repo.Put(ctx, domain.LangEN, domain.LangRU, "hello", "здравствуйте", "fake", now); err != nil {
		t.Fatal(err)
	}
	got, _, _ = repo.Get(ctx, domain.LangEN, domain.LangRU, "hello")
	if got != "здравствуйте" {
		t.Errorf("replaced = %q", got)
	}
}

func TestReviewAdd(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	deck := domain.Deck{UserID: 1, Title: "A", Language: domain.LangEN, CreatedAt: now, UpdatedAt: now}
	_ = NewDeckRepo(db).Create(ctx, &deck)
	card := domain.Card{UserID: 1, DeckID: deck.ID, Word: "x", Translation: "у", Status: domain.StatusNew, Box: 1, NextReviewAt: now, CreatedAt: now, UpdatedAt: now}
	if err := NewCardRepo(db).Create(ctx, &card); err != nil {
		t.Fatal(err)
	}

	repo := NewReviewRepo(db)
	rv := domain.Review{UserID: 1, CardID: card.ID, Result: domain.ResultCorrect, Mode: domain.ModeCards, Direction: domain.DirectionForward, ResponseMS: 1500, CreatedAt: now}
	if err := repo.Add(ctx, &rv); err != nil || rv.ID == 0 {
		t.Fatalf("Add: %v", err)
	}
	if err := repo.AddBatch(ctx, []domain.Review{rv, rv}); err != nil {
		t.Fatalf("AddBatch: %v", err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reviews`).Scan(&n); err != nil || n != 3 {
		t.Errorf("reviews = %d, err = %v", n, err)
	}
}
