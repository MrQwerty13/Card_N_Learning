package domain

import (
	"fmt"
	"time"
)

// Leitner schedule: box N waits BoxIntervals[N-1] days before the next review.
var BoxIntervals = [MaxBox]int{1, 2, 4, 8, 16}

// MaxBox is the highest Leitner box number.
const MaxBox = 5

// Schedule is the result of applying an answer to a card.
type Schedule struct {
	Box          int
	Status       CardStatus
	NextReviewAt time.Time
}

// IntervalDays returns the review interval (in days) for a box.
func IntervalDays(box int) (int, error) {
	if box < 1 || box > MaxBox {
		return 0, fmt.Errorf("%w: box must be between 1 and %d", ErrValidation, box)
	}
	return BoxIntervals[box-1], nil
}

// NewCardSchedule returns the initial schedule of a freshly added card:
// box 1, status new, due immediately.
func NewCardSchedule(now time.Time) Schedule {
	return Schedule{Box: 1, Status: StatusNew, NextReviewAt: now}
}

// ApplyAnswer advances the Leitner schedule according to the answer.
//
// Rules:
//   - correct: box = min(box+1, 5), next review in interval of the new box;
//     answering correctly while already in box 5 marks the card mastered;
//   - incorrect: box = 1, next review in 1 day, status learning
//     (a mastered card that fails goes back to learning).
//
// This function is intentionally free of storage/HTTP concerns so the
// algorithm can be replaced later without touching adapters.
func ApplyAnswer(box int, status CardStatus, correct bool, now time.Time) (Schedule, error) {
	if box < 1 || box > MaxBox {
		return Schedule{}, fmt.Errorf("%w: box must be between 1 and %d", ErrValidation, box)
	}
	if !status.Valid() {
		return Schedule{}, fmt.Errorf("%w: unknown card status %q", ErrValidation, status)
	}
	if now.IsZero() {
		return Schedule{}, fmt.Errorf("%w: time must not be zero", ErrValidation)
	}

	if correct {
		if box == MaxBox {
			return Schedule{
				Box:          MaxBox,
				Status:       StatusMastered,
				NextReviewAt: now.AddDate(0, 0, BoxIntervals[MaxBox-1]),
			}, nil
		}
		next := box + 1
		return Schedule{
			Box:          next,
			Status:       StatusLearning,
			NextReviewAt: now.AddDate(0, 0, BoxIntervals[next-1]),
		}, nil
	}

	return Schedule{
		Box:          1,
		Status:       StatusLearning,
		NextReviewAt: now.AddDate(0, 0, BoxIntervals[0]),
	}, nil
}
