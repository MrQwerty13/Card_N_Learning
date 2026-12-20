package domain

import "fmt"

// CardStatus is the learning status of a card.
type CardStatus string

const (
	StatusNew      CardStatus = "new"
	StatusLearning CardStatus = "learning"
	StatusMastered CardStatus = "mastered"
)

// Valid reports whether the status is one of the known values.
func (s CardStatus) Valid() bool {
	switch s {
	case StatusNew, StatusLearning, StatusMastered:
		return true
	}
	return false
}

// ReviewResult is the outcome of a single answer.
type ReviewResult string

const (
	ResultCorrect   ReviewResult = "correct"
	ResultIncorrect ReviewResult = "incorrect"
)

// Valid reports whether the result is one of the known values.
func (r ReviewResult) Valid() bool {
	return r == ResultCorrect || r == ResultIncorrect
}

// StudyMode is the training mode a session was answered in.
type StudyMode string

const (
	ModeCards  StudyMode = "cards"
	ModeChoice StudyMode = "choice"
	ModeTyping StudyMode = "typing"
)

// Valid reports whether the mode is one of the known values.
func (m StudyMode) Valid() bool {
	switch m {
	case ModeCards, ModeChoice, ModeTyping:
		return true
	}
	return false
}

// Direction is the question/answer orientation of a session.
type Direction string

const (
	DirectionForward Direction = "forward" // foreign word → russian
	DirectionReverse Direction = "reverse" // russian → foreign word
)

// Valid reports whether the direction is one of the known values.
func (d Direction) Valid() bool {
	return d == DirectionForward || d == DirectionReverse
}

// ValidateAnswer checks a submitted answer payload against domain rules.
func ValidateAnswer(result ReviewResult, mode StudyMode, direction Direction) error {
	if !result.Valid() {
		return fmt.Errorf("%w: unknown result %q", ErrValidation, result)
	}
	if !mode.Valid() {
		return fmt.Errorf("%w: unknown mode %q", ErrValidation, mode)
	}
	if !direction.Valid() {
		return fmt.Errorf("%w: unknown direction %q", ErrValidation, direction)
	}
	return nil
}
