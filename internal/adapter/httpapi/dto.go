package httpapi

import (
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

// --- responses ---

type deckJSON struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Language  string    `json:"language"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CardCount int       `json:"card_count"`
	DueCount  int       `json:"due_count"`
}

func toDeckJSON(d domain.DeckWithCounts) deckJSON {
	return deckJSON{
		ID: d.ID, Title: d.Title, Language: string(d.Language),
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
		CardCount: d.CardCount, DueCount: d.DueCount,
	}
}

func toDeckBriefJSON(d domain.Deck) deckJSON {
	return deckJSON{
		ID: d.ID, Title: d.Title, Language: string(d.Language),
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

type cardJSON struct {
	ID           int64     `json:"id"`
	DeckID       int64     `json:"deck_id"`
	Word         string    `json:"word"`
	Translation  string    `json:"translation"`
	Example      string    `json:"example"`
	Note         string    `json:"note"`
	Status       string    `json:"status"`
	Box          int       `json:"box"`
	NextReviewAt time.Time `json:"next_review_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func toCardJSON(c domain.Card) cardJSON {
	return cardJSON{
		ID: c.ID, DeckID: c.DeckID, Word: c.Word, Translation: c.Translation,
		Example: c.Example, Note: c.Note, Status: string(c.Status), Box: c.Box,
		NextReviewAt: c.NextReviewAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// --- requests ---

type createDeckReq struct {
	Title    string `json:"title"`
	Language string `json:"language"`
}

type renameDeckReq struct {
	Title string `json:"title"`
}

type createCardReq struct {
	Word        string `json:"word"`
	Translation string `json:"translation"`
	Example     string `json:"example"`
	Note        string `json:"note"`
}

// updateCardReq uses pointers so that an omitted field means "keep current".
type updateCardReq struct {
	DeckID      *int64  `json:"deck_id"`
	Word        *string `json:"word"`
	Translation *string `json:"translation"`
	Example     *string `json:"example"`
	Note        *string `json:"note"`
}

func (u updateCardReq) toDomain() domain.CardUpdate {
	return domain.CardUpdate{
		DeckID: u.DeckID, Word: u.Word, Translation: u.Translation,
		Example: u.Example, Note: u.Note,
	}
}
