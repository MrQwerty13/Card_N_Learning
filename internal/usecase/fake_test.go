package usecase

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
)

// fakeClock is a controllable port.Clock for tests.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// fakeDecks is an in-memory port.DeckRepository.
type fakeDecks struct {
	mu       sync.Mutex
	nextID   int64
	decks    map[int64]domain.Deck
	onDelete func(userID, deckID int64) // mirrors ON DELETE CASCADE
}

func newFakeDecks() *fakeDecks {
	return &fakeDecks{nextID: 1, decks: map[int64]domain.Deck{}}
}

func (f *fakeDecks) Create(_ context.Context, deck *domain.Deck) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	deck.ID = f.nextID
	f.nextID++
	f.decks[deck.ID] = *deck
	return nil
}

func (f *fakeDecks) Get(_ context.Context, userID, deckID int64) (domain.Deck, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.decks[deckID]
	if !ok || d.UserID != userID {
		return domain.Deck{}, domain.ErrNotFound
	}
	return d, nil
}

func (f *fakeDecks) List(_ context.Context, userID int64, _ time.Time) ([]domain.DeckWithCounts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.DeckWithCounts
	for _, d := range f.decks {
		if d.UserID == userID {
			out = append(out, domain.DeckWithCounts{Deck: d})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

func (f *fakeDecks) Update(_ context.Context, userID, deckID int64, upd domain.DeckUpdate, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.decks[deckID]
	if !ok || d.UserID != userID {
		return domain.ErrNotFound
	}
	if upd.Title != nil {
		d.Title = *upd.Title
	}
	d.UpdatedAt = at
	f.decks[deckID] = d
	return nil
}

func (f *fakeDecks) Delete(_ context.Context, userID, deckID int64) error {
	f.mu.Lock()
	d, ok := f.decks[deckID]
	if !ok || d.UserID != userID {
		f.mu.Unlock()
		return domain.ErrNotFound
	}
	delete(f.decks, deckID)
	hook := f.onDelete
	f.mu.Unlock()
	if hook != nil {
		hook(userID, deckID)
	}
	return nil
}

// fakeCards is an in-memory port.CardRepository.
type fakeCards struct {
	mu            sync.Mutex
	nextID        int64
	cards         map[int64]domain.Card
	onCardDeleted func(cardID int64) // mirrors ON DELETE CASCADE to reviews
}

func newFakeCards() *fakeCards {
	return &fakeCards{nextID: 1, cards: map[int64]domain.Card{}}
}

func (f *fakeCards) insert(card *domain.Card) error {
	for _, c := range f.cards {
		if c.DeckID == card.DeckID && domain.NormalizeWord(c.Word) == domain.NormalizeWord(card.Word) {
			return domain.ErrDuplicate
		}
	}
	card.ID = f.nextID
	f.nextID++
	f.cards[card.ID] = *card
	return nil
}

func (f *fakeCards) Create(_ context.Context, card *domain.Card) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.insert(card)
}

func (f *fakeCards) CreateBatch(_ context.Context, cards []domain.Card) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	added := make([]int64, 0, len(cards))
	for i := range cards {
		if err := f.insert(&cards[i]); err != nil {
			for _, id := range added {
				delete(f.cards, id)
			}
			return err
		}
		added = append(added, cards[i].ID)
	}
	return nil
}

func (f *fakeCards) Get(_ context.Context, userID, cardID int64) (domain.Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cards[cardID]
	if !ok || c.UserID != userID {
		return domain.Card{}, domain.ErrNotFound
	}
	return c, nil
}

func (f *fakeCards) ListByDeck(_ context.Context, userID, deckID int64, query string) ([]domain.Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := strings.ToLower(strings.TrimSpace(query))
	var out []domain.Card
	for _, c := range f.cards {
		if c.UserID != userID || c.DeckID != deckID {
			continue
		}
		if q != "" &&
			!strings.Contains(domain.NormalizeWord(c.Word), strings.ToLower(domain.NormalizeWord(q))) &&
			!strings.Contains(strings.ToLower(c.Translation), q) {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeCards) ListAll(_ context.Context, userID int64) ([]domain.Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.Card
	for _, c := range f.cards {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeCards) Due(_ context.Context, userID int64, deckIDs []int64, now time.Time, limit int) ([]domain.Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	deckSet := map[int64]bool{}
	for _, id := range deckIDs {
		deckSet[id] = true
	}
	var out []domain.Card
	for _, c := range f.cards {
		if c.UserID != userID || c.NextReviewAt.After(now) {
			continue
		}
		if len(deckIDs) > 0 && !deckSet[c.DeckID] {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NextReviewAt.Before(out[j].NextReviewAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeCards) CountWord(_ context.Context, userID, deckID int64, normalizedWord string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.cards {
		if c.UserID == userID && c.DeckID == deckID && domain.NormalizeWord(c.Word) == normalizedWord {
			n++
		}
	}
	return n, nil
}

func (f *fakeCards) Update(_ context.Context, userID, cardID int64, upd domain.CardUpdate, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cards[cardID]
	if !ok || c.UserID != userID {
		return domain.ErrNotFound
	}
	if upd.DeckID != nil {
		c.DeckID = *upd.DeckID
	}
	if upd.Word != nil {
		c.Word = *upd.Word
	}
	if upd.Translation != nil {
		c.Translation = *upd.Translation
	}
	if upd.Example != nil {
		c.Example = *upd.Example
	}
	if upd.Note != nil {
		c.Note = *upd.Note
	}
	for _, other := range f.cards {
		if other.ID != c.ID && other.DeckID == c.DeckID &&
			domain.NormalizeWord(other.Word) == domain.NormalizeWord(c.Word) {
			return domain.ErrDuplicate
		}
	}
	c.UpdatedAt = at
	f.cards[c.ID] = c
	return nil
}

func (f *fakeCards) UpdateSchedule(_ context.Context, userID, cardID int64, s domain.Schedule, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cards[cardID]
	if !ok || c.UserID != userID {
		return domain.ErrNotFound
	}
	c.Box, c.Status, c.NextReviewAt, c.UpdatedAt = s.Box, s.Status, s.NextReviewAt, at
	f.cards[c.ID] = c
	return nil
}

func (f *fakeCards) Delete(_ context.Context, userID, cardID int64) error {
	f.mu.Lock()
	c, ok := f.cards[cardID]
	if !ok || c.UserID != userID {
		f.mu.Unlock()
		return domain.ErrNotFound
	}
	delete(f.cards, cardID)
	hook := f.onCardDeleted
	f.mu.Unlock()
	if hook != nil {
		hook(cardID)
	}
	return nil
}

func (f *fakeCards) DeleteByDeck(_ context.Context, userID, deckID int64) error {
	f.mu.Lock()
	var removed []int64
	for id, c := range f.cards {
		if c.UserID == userID && c.DeckID == deckID {
			delete(f.cards, id)
			removed = append(removed, id)
		}
	}
	hook := f.onCardDeleted
	f.mu.Unlock()
	if hook != nil {
		for _, id := range removed {
			hook(id)
		}
	}
	return nil
}

var (
	_ port.DeckRepository = (*fakeDecks)(nil)
	_ port.CardRepository = (*fakeCards)(nil)
	_ port.Clock          = (*fakeClock)(nil)
)

// fakeReviews is an in-memory port.ReviewRepository.
type fakeReviews struct {
	mu      sync.Mutex
	nextID  int64
	reviews map[int64]domain.Review
}

func newFakeReviews() *fakeReviews {
	return &fakeReviews{nextID: 1, reviews: map[int64]domain.Review{}}
}

func (f *fakeReviews) Add(_ context.Context, review *domain.Review) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	review.ID = f.nextID
	f.nextID++
	f.reviews[review.ID] = *review
	return nil
}

func (f *fakeReviews) AddBatch(_ context.Context, reviews []domain.Review) error {
	for i := range reviews {
		if err := f.Add(context.Background(), &reviews[i]); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeReviews) removeForCard(cardID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, r := range f.reviews {
		if r.CardID == cardID {
			delete(f.reviews, id)
		}
	}
}

func (f *fakeReviews) all() []domain.Review {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]domain.Review, 0, len(f.reviews))
	for _, r := range f.reviews {
		out = append(out, r)
	}
	return out
}

func (f *fakeReviews) Totals(_ context.Context, userID int64) (total, correct int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.reviews {
		if r.UserID != userID {
			continue
		}
		total++
		if r.Result == domain.ResultCorrect {
			correct++
		}
	}
	return total, correct, nil
}

func (f *fakeReviews) Since(_ context.Context, userID int64, since time.Time) ([]domain.Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.Review
	for _, r := range f.reviews {
		if r.UserID == userID && !r.CreatedAt.Before(since) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

var _ port.ReviewRepository = (*fakeReviews)(nil)

// fakeUsers is an in-memory port.UserRepository mirroring the claim rules.
type fakeUsers struct {
	mu     sync.Mutex
	nextID int64
	users  map[int64]domain.User
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{nextID: 1, users: map[int64]domain.User{}}
}

func (f *fakeUsers) EnsureLocalUser(_ context.Context, id int64, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.users[id]; !ok {
		f.users[id] = domain.User{ID: id, CreatedAt: now}
		if id >= f.nextID {
			f.nextID = id + 1
		}
	}
	return nil
}

func (f *fakeUsers) GetByYandexID(_ context.Context, yandexID string) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.YandexID == yandexID {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (f *fakeUsers) GetByID(_ context.Context, id int64) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (f *fakeUsers) UpsertOAuth(_ context.Context, p port.OAuthProfile, now time.Time) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.YandexID == p.ID {
			u.Login, u.DisplayName, u.Email, u.LastLoginAt = p.Login, p.DisplayName, p.Email, now
			f.users[u.ID] = u
			return u, nil
		}
	}
	if legacy, ok := f.users[1]; ok && legacy.YandexID == "" {
		legacy.YandexID, legacy.Login = p.ID, p.Login
		legacy.DisplayName, legacy.Email = p.DisplayName, p.Email
		legacy.LastLoginAt = now
		f.users[1] = legacy
		return legacy, nil
	}
	id := f.nextID
	f.nextID++
	u := domain.User{
		ID: id, YandexID: p.ID, Login: p.Login, DisplayName: p.DisplayName,
		Email: p.Email, CreatedAt: now, LastLoginAt: now,
	}
	f.users[id] = u
	return u, nil
}

// fakeSessions is an in-memory port.SessionRepository.
type fakeSessions struct {
	mu       sync.Mutex
	sessions map[string]domain.Session
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{sessions: map[string]domain.Session{}}
}

func (f *fakeSessions) Create(_ context.Context, s domain.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[s.TokenHash] = s
	return nil
}

func (f *fakeSessions) Get(_ context.Context, tokenHash string) (domain.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[tokenHash]
	if !ok {
		return domain.Session{}, domain.ErrNotFound
	}
	return s, nil
}

func (f *fakeSessions) Delete(_ context.Context, tokenHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.sessions[tokenHash]; !ok {
		return domain.ErrNotFound
	}
	delete(f.sessions, tokenHash)
	return nil
}

func (f *fakeSessions) DeleteExpired(_ context.Context, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for h, s := range f.sessions {
		if !s.ExpiresAt.After(now) {
			delete(f.sessions, h)
		}
	}
	return nil
}

// fakeOAuth is a stub port.OAuthProvider for auth tests.
type fakeOAuth struct {
	profile     port.OAuthProfile
	exchangeErr error
}

func (f *fakeOAuth) AuthURL(state, redirectURI string) string {
	return "https://oauth.yandex.ru/authorize?state=" + state + "&redirect_uri=" + redirectURI
}

func (f *fakeOAuth) Exchange(_ context.Context, code, _ string) (string, error) {
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "token-" + code, nil
}

func (f *fakeOAuth) Profile(_ context.Context, _ string) (port.OAuthProfile, error) {
	return f.profile, nil
}
