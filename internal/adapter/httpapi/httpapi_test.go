package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/sqlite"
	"github.com/MrQwerty13/Card_N_Learning/internal/adapter/translate"
	"github.com/MrQwerty13/Card_N_Learning/internal/port"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

// fakeOAuth is a stub Yandex provider: every code exchanges fine and the
// profile is whatever the test configured.
type fakeOAuth struct {
	profile port.OAuthProfile
}

func (f *fakeOAuth) AuthURL(state, redirectURI string) string {
	return "https://oauth.yandex.ru/authorize?state=" + url.QueryEscape(state) +
		"&redirect_uri=" + url.QueryEscape(redirectURI)
}

func (f *fakeOAuth) Exchange(_ context.Context, code, _ string) (string, error) {
	return "token-" + code, nil
}

func (f *fakeOAuth) Profile(_ context.Context, _ string) (port.OAuthProfile, error) {
	return f.profile, nil
}

// testEnv is a router with a logged-in default user (the fake Yandex
// profile below, which lands on user id 1 via the legacy claim rule).
type testEnv struct {
	t           *testing.T
	mux         http.Handler
	oauth       *fakeOAuth
	cookieValue string // session cookie of the default user
}

func newTestRouter(t *testing.T) *testEnv {
	t.Helper()
	return newTestRouterWithProvider(t, translate.ProviderFake)
}

func newTestRouterWithProvider(t *testing.T, provider string) *testEnv {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := t.Context()
	if err := sqlite.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	clock := port.SystemClock{}
	decks := sqlite.NewDeckRepo(db)
	cards := sqlite.NewCardRepo(db)
	translator, name, err := translate.New(provider, nil)
	if err != nil {
		t.Fatal(err)
	}
	translateSvc := usecase.NewTranslateService(sqlite.NewCacheRepo(db), translator, name, clock, time.Second)
	reviews := sqlite.NewReviewRepo(db)
	fo := &fakeOAuth{profile: port.OAuthProfile{
		ID: "yandex-tester", Login: "tester", DisplayName: "Тестер", Email: "tester@ya.ru",
	}}
	authSvc := usecase.NewAuthService(sqlite.NewUserRepo(db), sqlite.NewSessionRepo(db), fo, clock)
	mux := New(Deps{
		Decks:     usecase.NewDeckService(decks, cards, clock),
		Cards:     usecase.NewCardService(decks, cards, clock),
		Translate: translateSvc,
		Imports:   usecase.NewImportService(decks, cards, translateSvc, clock),
		Study:     usecase.NewStudyService(decks, cards, reviews, clock),
		Stats:     usecase.NewStatsService(decks, cards, reviews, clock),
		Backup:    usecase.NewBackupService(decks, cards, reviews, clock),
		Auth:      authSvc,
		Clock:     clock,
	})
	env := &testEnv{t: t, mux: mux, oauth: fo}
	env.cookieValue = env.login()
	return env
}

// login runs the full OAuth dance against the fake provider and returns
// the raw session cookie value for the currently configured profile.
func (e *testEnv) login() string {
	e.t.Helper()
	rec := e.serve(httptest.NewRequest(http.MethodGet, "/api/auth/yandex", nil), "")
	if rec.Code != http.StatusFound {
		e.t.Fatalf("auth/yandex status = %d, body = %s", rec.Code, rec.Body)
	}
	loc := rec.Header().Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		e.t.Fatalf("bad redirect %q: %v", loc, err)
	}
	state := u.Query().Get("state")
	if state == "" {
		e.t.Fatalf("redirect %q carries no state", loc)
	}
	var stateValue string
	for _, c := range rec.Result().Cookies() {
		if c.Name == stateCookie {
			stateValue = c.Value
		}
	}
	if stateValue == "" {
		e.t.Fatal("no oauth state cookie set")
	}
	cb := httptest.NewRequest(http.MethodGet,
		"/api/auth/callback?code=test-code&state="+url.QueryEscape(state), nil)
	cb.AddCookie(&http.Cookie{Name: stateCookie, Value: stateValue})
	rec = e.serveRaw(cb)
	if rec.Code != http.StatusFound {
		e.t.Fatalf("callback status = %d, body = %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	e.t.Fatal("no session cookie after callback")
	return ""
}

// loginAs performs a login for another Yandex identity (second user).
func (e *testEnv) loginAs(p port.OAuthProfile) string {
	e.t.Helper()
	old := e.oauth.profile
	e.oauth.profile = p
	defer func() { e.oauth.profile = old }()
	return e.login()
}

// serveRaw passes a request straight to the router.
func (e *testEnv) serveRaw(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

// serve is serveRaw with an optional session cookie attached.
func (e *testEnv) serve(req *http.Request, cookieValue string) *httptest.ResponseRecorder {
	if cookieValue != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookieValue})
	}
	return e.serveRaw(req)
}

// doWith sends an authenticated API request as the given session.
func (e *testEnv) doWith(cookieValue, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	return e.serve(req, cookieValue)
}

// do sends an authenticated API request as the default user.
func (e *testEnv) do(method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.doWith(e.cookieValue, method, path, body)
}

// doRaw sends an authenticated request with a pre-built body (malformed
// JSON and other payloads that must not go through json.Marshal).
func (e *testEnv) doRaw(method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	return e.serve(req, e.cookieValue)
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
}

func TestDeckEndpoints(t *testing.T) {
	mux := newTestRouter(t)

	// create
	rec := mux.do(http.MethodPost, "/api/decks",
		createDeckReq{Title: "Тест", Language: "en"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", rec.Code, rec.Body)
	}
	var deck deckJSON
	decodeBody(t, rec, &deck)
	if deck.ID == 0 || deck.Title != "Тест" || deck.Language != "en" {
		t.Errorf("deck = %+v", deck)
	}

	// list
	rec = mux.do(http.MethodGet, "/api/decks", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Decks []deckJSON `json:"decks"`
	}
	decodeBody(t, rec, &list)
	if len(list.Decks) != 1 || list.Decks[0].CardCount != 0 {
		t.Errorf("list = %+v", list)
	}

	// rename
	rec = mux.do(http.MethodPatch, "/api/decks/1", renameDeckReq{Title: "Новое"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("rename status = %d, body = %s", rec.Code, rec.Body)
	}

	// rename validation error
	rec = mux.do(http.MethodPatch, "/api/decks/1", renameDeckReq{Title: "  "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rename empty status = %d", rec.Code)
	}
	var e apiError
	decodeBody(t, rec, &e)
	if e.Error.Code != codeValidation {
		t.Errorf("error code = %q", e.Error.Code)
	}

	// 404
	rec = mux.do(http.MethodPatch, "/api/decks/999", renameDeckReq{Title: "X"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing deck status = %d", rec.Code)
	}

	// invalid id
	rec = mux.do(http.MethodDelete, "/api/decks/abc", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad id status = %d", rec.Code)
	}

	// delete
	rec = mux.do(http.MethodDelete, "/api/decks/1", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body)
	}
	rec = mux.do(http.MethodGet, "/api/decks", nil)
	decodeBody(t, rec, &list)
	if len(list.Decks) != 0 {
		t.Errorf("decks after delete = %+v", list)
	}
}

func body(rec *httptest.ResponseRecorder) string { return rec.Body.String() }

func TestCreateDeckValidation(t *testing.T) {
	mux := newTestRouter(t)

	cases := []createDeckReq{
		{Title: "", Language: "en"},
		{Title: "ok", Language: "es"},
		{Title: "ok", Language: ""},
	}
	for i, c := range cases {
		rec := mux.do(http.MethodPost, "/api/decks", c)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("case %d: status = %d, body = %s", i, rec.Code, rec.Body)
		}
	}
	// malformed JSON
	rec := mux.doRaw(http.MethodPost, "/api/decks", bytes.NewBufferString("{oops"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON status = %d", rec.Code)
	}
}

func TestCardEndpoints(t *testing.T) {
	mux := newTestRouter(t)

	rec := mux.do(http.MethodPost, "/api/decks",
		createDeckReq{Title: "Words", Language: "fr"})
	if rec.Code != http.StatusCreated {
		t.Fatal(body(rec))
	}
	var deck deckJSON
	decodeBody(t, rec, &deck)

	// create card
	rec = mux.do(http.MethodPost, "/api/decks/1/cards",
		createCardReq{Word: " chat ", Translation: "кот", Example: "Le chat dort"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create card status = %d, body = %s", rec.Code, rec.Body)
	}
	var card cardJSON
	decodeBody(t, rec, &card)
	if card.Word != "chat" || card.Box != 1 || card.Status != "new" {
		t.Errorf("card = %+v", card)
	}

	// duplicate
	rec = mux.do(http.MethodPost, "/api/decks/1/cards",
		createCardReq{Word: "CHAT", Translation: "кот"})
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate status = %d, body = %s", rec.Code, rec.Body)
	}

	// validation: empty translation
	rec = mux.do(http.MethodPost, "/api/decks/1/cards",
		createCardReq{Word: "chien", Translation: ""})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty translation status = %d", rec.Code)
	}

	// list with search
	rec = mux.do(http.MethodGet, "/api/decks/1/cards?q=CHA", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list struct {
		Cards []cardJSON `json:"cards"`
	}
	decodeBody(t, rec, &list)
	if len(list.Cards) != 1 || list.Cards[0].Word != "chat" {
		t.Errorf("search = %+v", list)
	}

	// cards of a missing deck
	rec = mux.do(http.MethodGet, "/api/decks/42/cards", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing deck cards status = %d", rec.Code)
	}

	// edit
	newTrans := "котик"
	rec = mux.do(http.MethodPatch, "/api/cards/1",
		updateCardReq{Translation: &newTrans})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", rec.Code, rec.Body)
	}
	decodeBody(t, rec, &card)
	if card.Translation != "котик" {
		t.Errorf("card after patch = %+v", card)
	}

	// unknown field rejected
	rec = mux.do(http.MethodPatch, "/api/cards/1",
		map[string]any{"bogus": 1})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field status = %d", rec.Code)
	}

	// patch missing card
	rec = mux.do(http.MethodPatch, "/api/cards/999",
		updateCardReq{Translation: &newTrans})
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing card status = %d", rec.Code)
	}

	// delete
	rec = mux.do(http.MethodDelete, "/api/cards/1", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body)
	}
	rec = mux.do(http.MethodDelete, "/api/cards/1", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("second delete status = %d", rec.Code)
	}
}

func TestBodySizeLimit(t *testing.T) {
	mux := newTestRouter(t)
	huge := bytes.Repeat([]byte("a"), maxBodyBytes+1024)
	rec := mux.doRaw(http.MethodPost, "/api/decks", bytes.NewReader(huge))
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("huge body status = %d", rec.Code)
	}
}

func TestDeckListCountersAndCardsFlow(t *testing.T) {
	mux := newTestRouter(t)

	rec := mux.do(http.MethodPost, "/api/decks", createDeckReq{Title: "D", Language: "de"})
	if rec.Code != http.StatusCreated {
		t.Fatal(body(rec))
	}
	for _, c := range []createCardReq{
		{Word: "Haus", Translation: "дом"},
		{Word: "Baum", Translation: "дерево"},
	} {
		if rec := mux.do(http.MethodPost, "/api/decks/1/cards", c); rec.Code != http.StatusCreated {
			t.Fatalf("create card: %s", rec.Body)
		}
	}
	rec = mux.do(http.MethodGet, "/api/decks", nil)
	var list struct {
		Decks []deckJSON `json:"decks"`
	}
	decodeBody(t, rec, &list)
	if len(list.Decks) != 1 || list.Decks[0].CardCount != 2 {
		t.Errorf("counters = %+v", list)
	}
	// new cards are due immediately → due_count == 2
	if list.Decks[0].DueCount != 2 {
		t.Errorf("due_count = %d, want 2", list.Decks[0].DueCount)
	}
}

func TestTranslateEndpoint(t *testing.T) {
	mux := newTestRouter(t)

	rec := mux.do(http.MethodGet, "/api/translate?q=cat&from=en&to=ru", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var resp struct {
		Text     string `json:"text"`
		Provider string `json:"provider"`
		Cached   bool   `json:"cached"`
	}
	decodeBody(t, rec, &resp)
	if resp.Text != "cat [en→ru]" || resp.Cached {
		t.Errorf("resp = %+v", resp)
	}

	// second call is served from the persistent cache
	rec = mux.do(http.MethodGet, "/api/translate?q=CAT&from=en&to=ru", nil)
	decodeBody(t, rec, &resp)
	if !resp.Cached || resp.Provider != "cache" {
		t.Errorf("second call = %+v", resp)
	}
}

func TestTranslateEndpointValidation(t *testing.T) {
	mux := newTestRouter(t)

	cases := []string{
		"?q=&from=en&to=ru",
		"?q=cat&from=en&to=en",
		"?q=cat&from=xx&to=ru",
		"?q=cat&from=en",
	}
	for i, qs := range cases {
		rec := mux.do(http.MethodGet, "/api/translate"+qs, nil)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("case %d (%s): status = %d, body = %s", i, qs, rec.Code, rec.Body)
		}
	}
}

func TestTranslateEndpointUnavailable(t *testing.T) {
	mux := newTestRouterWithProvider(t, translate.ProviderNone)

	rec := mux.do(http.MethodGet, "/api/translate?q=cat&from=en&to=ru", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var e apiError
	decodeBody(t, rec, &e)
	if e.Error.Code != codeUnavailable || e.Error.Message == "" {
		t.Errorf("error = %+v", e)
	}
}

func TestImportEndpoints(t *testing.T) {
	mux := newTestRouter(t)

	rec := mux.do(http.MethodPost, "/api/decks", createDeckReq{Title: "Импорт", Language: "en"})
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}

	// preview: one parsed line, one auto-translated (fake provider), one duplicate
	text := "cat - кот\ndog\nCAT"
	rec = mux.do(http.MethodPost, "/api/decks/1/import/preview", importPreviewReq{Text: text})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", rec.Code, rec.Body)
	}
	var prev struct {
		Rows []importRowJSON `json:"rows"`
	}
	decodeBody(t, rec, &prev)
	if len(prev.Rows) != 3 {
		t.Fatalf("rows = %d: %+v", len(prev.Rows), prev.Rows)
	}
	if prev.Rows[0].Translation != "кот" || !prev.Rows[0].Selected {
		t.Errorf("parsed row = %+v", prev.Rows[0])
	}
	if prev.Rows[1].Translation != "dog [en→ru]" || !prev.Rows[1].HasTranslation {
		t.Errorf("auto-translated row = %+v", prev.Rows[1])
	}
	if !prev.Rows[2].Duplicate || prev.Rows[2].Selected {
		t.Errorf("duplicate row = %+v", prev.Rows[2])
	}

	// commit only the selected rows
	selected := []importCommitRowJSON{}
	for _, row := range prev.Rows {
		if row.Selected {
			selected = append(selected, importCommitRowJSON{Word: row.Word, Translation: row.Translation})
		}
	}
	rec = mux.do(http.MethodPost, "/api/decks/1/import/commit", importCommitReq{Rows: selected})
	if rec.Code != http.StatusCreated {
		t.Fatalf("commit status = %d, body = %s", rec.Code, rec.Body)
	}
	var committed struct {
		Imported int `json:"imported"`
	}
	decodeBody(t, rec, &committed)
	if committed.Imported != 2 {
		t.Errorf("imported = %d", committed.Imported)
	}

	// committing the duplicate row → 409
	rec = mux.do(http.MethodPost, "/api/decks/1/import/commit",
		importCommitReq{Rows: []importCommitRowJSON{{Word: "CAT", Translation: "x"}}})
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate commit status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestImportPreviewValidation(t *testing.T) {
	mux := newTestRouter(t)

	// the deck must exist so validation runs before the 404 lookup
	if rec := mux.do(http.MethodPost, "/api/decks", createDeckReq{Title: "D", Language: "en"}); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}

	// blank text
	rec := mux.do(http.MethodPost, "/api/decks/1/import/preview", importPreviewReq{Text: "  "})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("blank text status = %d", rec.Code)
	}
	// missing deck
	rec = mux.do(http.MethodPost, "/api/decks/999/import/preview", importPreviewReq{Text: "word"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing deck status = %d", rec.Code)
	}
	// empty commit
	rec = mux.do(http.MethodPost, "/api/decks/1/import/commit", importCommitReq{})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty commit status = %d", rec.Code)
	}
	// 201 lines
	var lines []string
	for i := 0; i <= 200; i++ {
		lines = append(lines, "word")
	}
	rec = mux.do(http.MethodPost, "/api/decks/1/import/preview",
		importPreviewReq{Text: strings.Join(lines, "\n")})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("too many lines status = %d", rec.Code)
	}
}

func TestStudyQueueAndAnswers(t *testing.T) {
	mux := newTestRouter(t)

	if rec := mux.do(http.MethodPost, "/api/decks", createDeckReq{Title: "S", Language: "en"}); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	for _, c := range []createCardReq{
		{Word: "cat", Translation: "кот"},
		{Word: "dog", Translation: "собака"},
		{Word: "bird", Translation: "птица"},
		{Word: "fish", Translation: "рыба"},
	} {
		if rec := mux.do(http.MethodPost, "/api/decks/1/cards", c); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}

	// queue: all cards, choice mode with options
	rec := mux.do(http.MethodGet, "/api/study/queue?scope=deck&deck=1&mode=choice&direction=forward&shuffle=false", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("queue status = %d, body = %s", rec.Code, rec.Body)
	}
	var q struct {
		Cards []queueItemJSON `json:"cards"`
		Total int             `json:"total"`
	}
	decodeBody(t, rec, &q)
	if q.Total != 4 {
		t.Fatalf("total = %d", q.Total)
	}
	for _, c := range q.Cards {
		if len(c.Options) != 4 {
			t.Errorf("options for %q = %v", c.Word, c.Options)
		}
	}

	// invalid scope / missing deck
	rec = mux.do(http.MethodGet, "/api/study/queue?scope=nope", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad scope status = %d", rec.Code)
	}
	rec = mux.do(http.MethodGet, "/api/study/queue?scope=deck", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("deck without id status = %d", rec.Code)
	}
	rec = mux.do(http.MethodGet, "/api/study/queue?scope=deck&deck=999", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing deck status = %d", rec.Code)
	}
	// choice with too few cards
	rec = mux.do(http.MethodPost, "/api/decks", createDeckReq{Title: "Small", Language: "en"})
	var small deckJSON
	decodeBody(t, rec, &small)
	mux.do(http.MethodPost, "/api/decks/2/cards", createCardReq{Word: "x", Translation: "у"})
	rec = mux.do(http.MethodGet, "/api/study/queue?scope=deck&deck=2&mode=choice", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("choice with 1 card status = %d, body = %s", rec.Code, rec.Body)
	}

	// submit a single answer
	rec = mux.do(http.MethodPost, "/api/study/answers",
		answerJSON{CardID: q.Cards[0].ID, Result: "correct", Mode: "cards", Direction: "forward", ResponseMS: 900})
	if rec.Code != http.StatusOK {
		t.Fatalf("answer status = %d, body = %s", rec.Code, rec.Body)
	}
	var applied struct {
		Applied []appliedJSON `json:"applied"`
	}
	decodeBody(t, rec, &applied)
	if len(applied.Applied) != 1 || applied.Applied[0].Box != 2 {
		t.Errorf("applied = %+v", applied.Applied)
	}

	// submit a batch
	rec = mux.do(http.MethodPost, "/api/study/answers", submitAnswersReq{Answers: []answerJSON{
		{CardID: q.Cards[1].ID, Result: "incorrect", Mode: "typing", Direction: "reverse"},
		{CardID: q.Cards[2].ID, Result: "correct", Mode: "choice", Direction: "forward"},
	}})
	if rec.Code != http.StatusOK {
		t.Fatalf("batch status = %d, body = %s", rec.Code, rec.Body)
	}
	decodeBody(t, rec, &applied)
	if len(applied.Applied) != 2 {
		t.Errorf("batch applied = %d", len(applied.Applied))
	}

	// validation: bad result, missing card, empty body
	rec = mux.do(http.MethodPost, "/api/study/answers",
		answerJSON{CardID: 1, Result: "maybe", Mode: "cards", Direction: "forward"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad result status = %d", rec.Code)
	}
	rec = mux.do(http.MethodPost, "/api/study/answers",
		answerJSON{CardID: 999, Result: "correct", Mode: "cards", Direction: "forward"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing card status = %d, body = %s", rec.Code, rec.Body)
	}
	rec = mux.doRaw(http.MethodPost, "/api/study/answers", bytes.NewBufferString(""))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty body status = %d", rec.Code)
	}
}

func TestStats(t *testing.T) {
	mux := newTestRouter(t)

	// empty database → zeros, 30 daily points
	rec := mux.do(http.MethodGet, "/api/stats", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var st struct {
		Decks int `json:"decks"`
		Cards struct {
			Total    int `json:"total"`
			New      int `json:"new"`
			Learning int `json:"learning"`
			Mastered int `json:"mastered"`
		} `json:"cards"`
		Boxes   []int `json:"boxes"`
		Due     int   `json:"due"`
		Rating  int   `json:"rating"`
		Reviews struct {
			Total      int     `json:"total"`
			Correct    int     `json:"correct"`
			Accuracy   float64 `json:"accuracy"`
			StreakDays int     `json:"streak_days"`
			Daily      []struct {
				Date    string `json:"date"`
				Total   int    `json:"total"`
				Correct int    `json:"correct"`
			} `json:"daily"`
		} `json:"reviews"`
	}
	decodeBody(t, rec, &st)
	if st.Decks != 0 || st.Cards.Total != 0 || st.Due != 0 || st.Rating != 0 {
		t.Errorf("empty stats = %+v", st)
	}
	if len(st.Boxes) != 5 || len(st.Reviews.Daily) != 30 {
		t.Errorf("boxes=%d daily=%d", len(st.Boxes), len(st.Reviews.Daily))
	}

	// one deck, three cards, two answers
	mux.do(http.MethodPost, "/api/decks",
		createDeckReq{Title: "S", Language: "en"})
	for _, c := range []createCardReq{
		{Word: "cat", Translation: "кот"},
		{Word: "dog", Translation: "собака"},
		{Word: "bird", Translation: "птица"},
	} {
		if rec := mux.do(http.MethodPost, "/api/decks/1/cards", c); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}
	for _, a := range []answerJSON{
		{CardID: 1, Result: "correct", Mode: "cards", Direction: "forward"},
		{CardID: 2, Result: "incorrect", Mode: "cards", Direction: "forward"},
	} {
		if rec := mux.do(http.MethodPost, "/api/study/answers", a); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
	}

	rec = mux.do(http.MethodGet, "/api/stats", nil)
	decodeBody(t, rec, &st)
	if st.Decks != 1 {
		t.Errorf("decks = %d", st.Decks)
	}
	// two answered cards moved to learning (+1/+2 days), one stays new & due
	if st.Cards.Total != 3 || st.Cards.New != 1 || st.Cards.Learning != 2 {
		t.Errorf("cards = %+v", st.Cards)
	}
	// box1: the incorrect answer (stays) + the untouched new card; box2: the correct one
	if st.Boxes[0] != 2 || st.Boxes[1] != 1 {
		t.Errorf("boxes = %v, want [2 1 0 0 0]", st.Boxes)
	}
	if st.Due != 1 {
		t.Errorf("due = %d, want 1", st.Due)
	}
	// rating: two learning cards, the untouched new one is free
	if st.Rating != 2 {
		t.Errorf("rating = %d, want 2", st.Rating)
	}
	if st.Reviews.Total != 2 || st.Reviews.Correct != 1 || st.Reviews.Accuracy != 50 {
		t.Errorf("reviews = %+v", st.Reviews)
	}
	if st.Reviews.StreakDays != 1 {
		t.Errorf("streak = %d, want 1", st.Reviews.StreakDays)
	}
	today := st.Reviews.Daily[len(st.Reviews.Daily)-1]
	if today.Total != 2 || today.Correct != 1 {
		t.Errorf("today = %+v, want 2/1", today)
	}
}

func TestExportImport(t *testing.T) {
	mux := newTestRouter(t)

	// seed: deck + 2 cards + one review
	mux.do(http.MethodPost, "/api/decks",
		createDeckReq{Title: "Travel", Language: "en"})
	mux.do(http.MethodPost, "/api/decks/1/cards",
		createCardReq{Word: "cat", Translation: "кот"})
	mux.do(http.MethodPost, "/api/decks/1/cards",
		createCardReq{Word: "dog", Translation: "собака"})
	mux.do(http.MethodPost, "/api/study/answers",
		answerJSON{CardID: 1, Result: "correct", Mode: "cards", Direction: "forward"})

	// export
	rec := mux.do(http.MethodGet, "/api/export", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status = %d, body = %s", rec.Code, rec.Body)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "cards_n_learning_") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	exportBody := rec.Body.Bytes()
	if !strings.Contains(string(exportBody), `"format":"cards_n_learning"`) {
		t.Fatalf("export body = %s", exportBody)
	}
	if !strings.Contains(string(exportBody), `"reviews"`) {
		t.Errorf("export must contain review history")
	}

	// import into a fresh instance
	mux2 := newTestRouter(t)
	rec = mux2.do(http.MethodPost, "/api/import?mode=merge",
		json.RawMessage(exportBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("import status = %d, body = %s", rec.Code, rec.Body)
	}
	var res struct {
		DecksCreated    int `json:"decks_created"`
		CardsCreated    int `json:"cards_created"`
		ReviewsImported int `json:"reviews_imported"`
	}
	decodeBody(t, rec, &res)
	if res.DecksCreated != 1 || res.CardsCreated != 2 || res.ReviewsImported != 1 {
		t.Fatalf("import result = %+v", res)
	}

	// restored instance serves the same data
	rec = mux2.do(http.MethodGet, "/api/decks", nil)
	var decks struct {
		Decks []deckJSON `json:"decks"`
	}
	decodeBody(t, rec, &decks)
	if len(decks.Decks) != 1 || decks.Decks[0].CardCount != 2 {
		t.Errorf("restored decks = %+v", decks.Decks)
	}
	rec = mux2.do(http.MethodGet, "/api/stats", nil)
	var st struct {
		Reviews struct {
			Total int `json:"total"`
		} `json:"reviews"`
	}
	decodeBody(t, rec, &st)
	if st.Reviews.Total != 1 {
		t.Errorf("restored reviews = %d, want 1", st.Reviews.Total)
	}

	// merge again → everything is skipped, nothing breaks
	rec = mux2.do(http.MethodPost, "/api/import?mode=merge",
		json.RawMessage(exportBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("second import status = %d, body = %s", rec.Code, rec.Body)
	}
	decodeBody(t, rec, &res)
	if res.DecksCreated != 0 || res.CardsCreated != 0 || res.ReviewsImported != 0 {
		t.Errorf("second import result = %+v, want all zeros", res)
	}

	// unknown mode and invalid files are rejected
	rec = mux.do(http.MethodPost, "/api/import?mode=weird",
		json.RawMessage(exportBody))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad mode status = %d", rec.Code)
	}
	rec = mux.do(http.MethodPost, "/api/import",
		map[string]string{"format": "nope"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad file status = %d, body = %s", rec.Code, rec.Body)
	}
}
