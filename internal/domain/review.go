package domain

import "time"

// Review is a single recorded answer, used for statistics.
type Review struct {
	ID         int64
	UserID     int64
	CardID     int64
	Result     ReviewResult
	Mode       StudyMode
	Direction  Direction
	ResponseMS int64
	CreatedAt  time.Time
}

// Validate checks review fields.
func (r Review) Validate() error {
	return ValidateAnswer(r.Result, r.Mode, r.Direction)
}
