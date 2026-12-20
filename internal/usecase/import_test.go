package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

func TestParseImportLinesFormats(t *testing.T) {
	text := `
hello                     - привет
world;мир
plain
  spaced word   -   перевод   через пробелы
take-off - взлет
écoles;школы
Straße;улица
`
	got, err := ParseImportLines(text)
	if err != nil {
		t.Fatalf("ParseImportLines: %v", err)
	}
	want := []ParsedLine{
		{Word: "hello", Translation: "привет", HasTranslation: true},
		{Word: "world", Translation: "мир", HasTranslation: true},
		{Word: "plain", Translation: "", HasTranslation: false},
		{Word: "spaced word", Translation: "перевод через пробелы", HasTranslation: true},
		{Word: "take-off", Translation: "взлет", HasTranslation: true},
		{Word: "écoles", Translation: "школы", HasTranslation: true},
		{Word: "Straße", Translation: "улица", HasTranslation: true},
	}
	if len(got) != len(want) {
		t.Fatalf("lines = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Word != w.Word || got[i].Translation != w.Translation || got[i].HasTranslation != w.HasTranslation {
			t.Errorf("line %d = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestParseImportLinesEdgeCases(t *testing.T) {
	// CRLF and trailing spaces
	got, err := ParseImportLines("cat;кот\r\n   \r\ndog - собака   \r\n")
	if err != nil || len(got) != 2 || got[0].Word != "cat" || got[1].Word != "dog" {
		t.Errorf("CRLF parse = %+v, %v", got, err)
	}

	// "word;" → translation missing
	got, err = ParseImportLines("word;")
	if err != nil || len(got) != 1 || got[0].HasTranslation {
		t.Errorf("empty semicolon = %+v, %v", got, err)
	}

	// separator without a word → line skipped
	got, err = ParseImportLines("; value\nreal;ok")
	if err != nil || len(got) != 1 || got[0].Word != "real" {
		t.Errorf("no-word line = %+v, %v", got, err)
	}

	// no words at all → validation error
	if _, err := ParseImportLines("  \n\n "); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("blank text err = %v", err)
	}
	if _, err := ParseImportLines(""); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty text err = %v", err)
	}
}

func TestParseImportLinesLimit(t *testing.T) {
	// make every line unique so we test only the line limit
	lines := make([]string, 0, domain.MaxImportLines+1)
	for i := 0; i <= domain.MaxImportLines; i++ {
		lines = append(lines, "w"+strings.Repeat("o", i))
	}
	if _, err := ParseImportLines(strings.Join(lines, "\n")); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("201 lines err = %v", err)
	}
	// exactly 200 lines is fine
	if _, err := ParseImportLines(strings.Join(lines[:domain.MaxImportLines], "\n")); err != nil {
		t.Errorf("200 lines err = %v", err)
	}
}

func newImportService(t *testing.T) (*ImportService, *DeckService, *CardService, *fakeDecks, *fakeCards, *countingTranslator) {
	t.Helper()
	decks := newFakeDecks()
	cards := newFakeCards()
	clock := &fakeClock{t: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	tr := &countingTranslator{}
	translateSvc := NewTranslateService(newFakeCache(), tr, "test", clock, time.Second)
	svc := NewImportService(decks, cards, translateSvc, clock)
	return svc, NewDeckService(decks, cards, clock), NewCardService(decks, cards, clock), decks, cards, tr
}

func TestImportPreviewAutoTranslatesAndMarksDuplicates(t *testing.T) {
	ctx := context.Background()
	imports, deckSvc, cardSvc, _, _, _ := newImportService(t)

	deck, err := deckSvc.Create(ctx, 1, "D", domain.LangEN)
	if err != nil {
		t.Fatal(err)
	}
	// an existing card to trigger the deck-duplicate mark
	if _, err := cardSvc.Add(ctx, 1, deck.ID, "existing", "существует", "", ""); err != nil {
		t.Fatal(err)
	}

	text := "hello\nworld - мир\nEXISTING\nhello"
	rows, err := imports.Preview(ctx, 1, deck.ID, text)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("rows = %d", len(rows))
	}

	// "hello" had no translation → auto-translated by the provider
	if rows[0].Translation != "hello!" || !rows[0].HasTranslation {
		t.Errorf("auto-translated row = %+v", rows[0])
	}
	// "world - мир" parsed as-is, no provider call needed
	if rows[1].Translation != "мир" || !rows[1].Selected {
		t.Errorf("parsed row = %+v", rows[1])
	}
	// "EXISTING" matches the deck card (case-insensitive)
	if !rows[2].Duplicate || rows[2].Selected {
		t.Errorf("deck duplicate = %+v", rows[2])
	}
	// second "hello" repeats the first line
	if !rows[3].Duplicate || rows[3].Selected {
		t.Errorf("batch duplicate = %+v", rows[3])
	}
	// the first occurrence of a batch duplicate is flagged too
	if !rows[0].Duplicate {
		t.Errorf("first duplicate occurrence not flagged: %+v", rows[0])
	}
	// all missing translations were filled (the exact provider call count
	// varies with the translation cache and is covered by translate tests)
	for i, row := range rows {
		if row.Translation == "" {
			t.Errorf("row %d has no translation: %+v", i, row)
		}
	}
}

func TestImportPreviewTranslateFailure(t *testing.T) {
	ctx := context.Background()
	imports, deckSvc, _, _, _, tr := newImportService(t)
	deck, _ := deckSvc.Create(ctx, 1, "D", domain.LangEN)

	tr.mu.Lock()
	tr.fail = true
	tr.mu.Unlock()

	rows, err := imports.Preview(ctx, 1, deck.ID, "mystery")
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if rows[0].Error == "" || rows[0].Translation != "" {
		t.Errorf("failed row = %+v", rows[0])
	}
	// the row stays selected so the user can type the translation
	if !rows[0].Selected {
		t.Errorf("failed row must stay selected: %+v", rows[0])
	}
}

func TestImportPreviewValidation(t *testing.T) {
	ctx := context.Background()
	imports, deckSvc, _, _, _, _ := newImportService(t)
	deck, _ := deckSvc.Create(ctx, 1, "D", domain.LangEN)

	if _, err := imports.Preview(ctx, 1, 999, "word"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing deck err = %v", err)
	}
	if _, err := imports.Preview(ctx, 1, deck.ID, "  "); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("blank text err = %v", err)
	}
}

func TestImportCommit(t *testing.T) {
	ctx := context.Background()
	imports, deckSvc, cardSvc, _, _, _ := newImportService(t)
	deck, _ := deckSvc.Create(ctx, 1, "D", domain.LangEN)

	n, err := imports.Commit(ctx, 1, deck.ID, []CommitRow{
		{Word: " cat ", Translation: " кот "},
		{Word: "dog", Translation: "собака"},
	})
	if err != nil || n != 2 {
		t.Fatalf("Commit = %d, %v", n, err)
	}
	cards, err := cardSvc.List(ctx, 1, deck.ID, "")
	if err != nil || len(cards) != 2 {
		t.Fatalf("saved cards = %d, %v", len(cards), err)
	}
	for _, c := range cards {
		if c.Status != domain.StatusNew || c.Box != 1 {
			t.Errorf("card schedule = %s/%d", c.Status, c.Box)
		}
	}

	// committing again hits duplicates (both against the deck and the batch)
	_, err = imports.Commit(ctx, 1, deck.ID, []CommitRow{{Word: "CAT", Translation: "x"}})
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("deck duplicate err = %v", err)
	}
	_, err = imports.Commit(ctx, 1, deck.ID, []CommitRow{
		{Word: "new1", Translation: "т1"},
		{Word: "NEW1", Translation: "т2"},
	})
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("batch duplicate err = %v", err)
	}
}

func TestImportCommitValidation(t *testing.T) {
	ctx := context.Background()
	imports, deckSvc, _, _, _, _ := newImportService(t)
	deck, _ := deckSvc.Create(ctx, 1, "D", domain.LangEN)

	if _, err := imports.Commit(ctx, 1, deck.ID, nil); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("empty rows err = %v", err)
	}
	if _, err := imports.Commit(ctx, 1, 999, []CommitRow{{Word: "a", Translation: "b"}}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing deck err = %v", err)
	}
	// empty translation → validation with the row number
	_, err := imports.Commit(ctx, 1, deck.ID, []CommitRow{
		{Word: "ok", Translation: "т"},
		{Word: "bad", Translation: "  "},
	})
	if !errors.Is(err, domain.ErrValidation) || !strings.Contains(err.Error(), "row 2") {
		t.Errorf("empty translation err = %v", err)
	}
	// too many rows
	big := make([]CommitRow, domain.MaxImportLines+1)
	for i := range big {
		big[i] = CommitRow{Word: "w" + strings.Repeat("x", i), Translation: "т"}
	}
	if _, err := imports.Commit(ctx, 1, deck.ID, big); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("too many err = %v", err)
	}
}
