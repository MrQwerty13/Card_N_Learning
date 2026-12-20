package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
	"github.com/MrQwerty13/Card_N_Learning/internal/usecase"
)

type queueItemJSON struct {
	ID           int64    `json:"id"`
	DeckID       int64    `json:"deck_id"`
	Word         string   `json:"word"`
	Translation  string   `json:"translation"`
	Example      string   `json:"example"`
	Note         string   `json:"note"`
	Status       string   `json:"status"`
	Box          int      `json:"box"`
	NextReviewAt string   `json:"next_review_at"`
	Options      []string `json:"options,omitempty"`
}

type answerJSON struct {
	CardID     int64  `json:"card_id"`
	Result     string `json:"result"`
	Mode       string `json:"mode"`
	Direction  string `json:"direction"`
	ResponseMS int64  `json:"response_ms"`
}

type submitAnswersReq struct {
	Answers []answerJSON `json:"answers"`
}

type appliedJSON struct {
	CardID       int64  `json:"card_id"`
	Box          int    `json:"box"`
	Status       string `json:"status"`
	NextReviewAt string `json:"next_review_at"`
}

// GET /api/study/queue?deck=&scope=&limit=&shuffle=&mode=&direction=
func (a *api) studyQueue(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var deckID int64
	if v := q.Get("deck"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 0 {
			writeValidation(w, "invalid deck")
			return
		}
		deckID = id
	}
	scope := q.Get("scope")
	if scope == "" {
		scope = usecase.ScopeAll
	}
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeValidation(w, "invalid limit")
			return
		}
		limit = n
	}
	// shuffle defaults to on, except for scope=due where the most overdue
	// order matters (F7) unless the client explicitly asks for shuffling.
	shuffle := scope != usecase.ScopeDue
	if v := q.Get("shuffle"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeValidation(w, "invalid shuffle")
			return
		}
		shuffle = b
	}
	mode := domain.StudyMode(q.Get("mode"))
	direction := domain.Direction(q.Get("direction"))
	if direction == "" {
		direction = domain.DirectionForward
	}

	items, err := a.study.Queue(r.Context(), userID(r), usecase.QueueOptions{
		DeckID: deckID, Scope: scope, Limit: limit, Shuffle: shuffle,
		Mode: mode, Direction: direction,
	})
	if err != nil {
		writeError(w, err)
		return
	}

	out := make([]queueItemJSON, 0, len(items))
	for _, item := range items {
		c := item.Card
		out = append(out, queueItemJSON{
			ID: c.ID, DeckID: c.DeckID, Word: c.Word, Translation: c.Translation,
			Example: c.Example, Note: c.Note, Status: string(c.Status), Box: c.Box,
			NextReviewAt: c.NextReviewAt.Format(time.RFC3339Nano),
			Options:      item.Options,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"cards": out, "total": len(out)})
}

// POST /api/study/answers — accepts {"answers":[...]} or a single answer
// object {"card_id":...}.
func (a *api) submitAnswers(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	raw, err := readBody(r)
	if err != nil {
		writeValidation(w, "invalid JSON body: "+err.Error())
		return
	}

	answers, err := parseAnswersBody(raw)
	if err != nil {
		writeValidation(w, err.Error())
		return
	}

	applied, err := a.study.SubmitAnswers(r.Context(), userID(r), answers)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]appliedJSON, 0, len(applied))
	for _, s := range applied {
		out = append(out, appliedJSON{
			CardID: s.CardID, Box: s.Box, Status: string(s.Status),
			NextReviewAt: s.NextReviewAt.Format(time.RFC3339Nano),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"applied": out})
}

// parseAnswersBody decodes either a batch or a single-answer body strictly.
func parseAnswersBody(raw []byte) ([]usecase.Answer, error) {
	var batch submitAnswersReq
	if err := strictUnmarshal(raw, &batch); err == nil && len(batch.Answers) > 0 {
		out := make([]usecase.Answer, len(batch.Answers))
		for i, a := range batch.Answers {
			out[i] = usecase.Answer{
				CardID: a.CardID, Result: domain.ReviewResult(a.Result),
				Mode: domain.StudyMode(a.Mode), Direction: domain.Direction(a.Direction),
				ResponseMS: a.ResponseMS,
			}
		}
		return out, nil
	}

	var single answerJSON
	if err := strictUnmarshal(raw, &single); err != nil {
		return nil, errValidation("body must be {\"answers\":[...]} or a single answer object")
	}
	return []usecase.Answer{{
		CardID: single.CardID, Result: domain.ReviewResult(single.Result),
		Mode: domain.StudyMode(single.Mode), Direction: domain.Direction(single.Direction),
		ResponseMS: single.ResponseMS,
	}}, nil
}

func strictUnmarshal(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func readBody(r *http.Request) ([]byte, error) {
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(r.Body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func errValidation(msg string) error {
	return &validationError{msg: msg}
}

type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }
