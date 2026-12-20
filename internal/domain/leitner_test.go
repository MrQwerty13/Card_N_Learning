package domain

import (
	"testing"
	"time"
)

func TestNewCardSchedule(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s := NewCardSchedule(now)
	if s.Box != 1 || s.Status != StatusNew || !s.NextReviewAt.Equal(now) {
		t.Fatalf("NewCardSchedule = %+v", s)
	}
}

func TestIntervalDays(t *testing.T) {
	want := []int{1, 2, 4, 8, 16}
	for box, days := range want {
		got, err := IntervalDays(box + 1)
		if err != nil {
			t.Fatalf("IntervalDays(%d): %v", box+1, err)
		}
		if got != days {
			t.Errorf("IntervalDays(%d) = %d, want %d", box+1, got, days)
		}
	}
	if _, err := IntervalDays(0); err == nil {
		t.Error("IntervalDays(0) must fail")
	}
	if _, err := IntervalDays(6); err == nil {
		t.Error("IntervalDays(6) must fail")
	}
}

func TestApplyAnswerCorrectAdvancesBoxes(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	// new card, correct → box 2, learning, due in 2 days
	s, err := ApplyAnswer(1, StatusNew, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Box != 2 || s.Status != StatusLearning {
		t.Errorf("got %+v, want box 2 learning", s)
	}
	if want := now.AddDate(0, 0, 2); !s.NextReviewAt.Equal(want) {
		t.Errorf("next = %v, want %v", s.NextReviewAt, want)
	}

	// box 4 correct → box 5, still learning (not yet mastered)
	s, err = ApplyAnswer(4, StatusLearning, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Box != 5 || s.Status != StatusLearning {
		t.Errorf("got %+v, want box 5 learning", s)
	}
	if want := now.AddDate(0, 0, 16); !s.NextReviewAt.Equal(want) {
		t.Errorf("next = %v, want %v", s.NextReviewAt, want)
	}

	// box 5 correct → mastered, +16 days
	s, err = ApplyAnswer(5, StatusLearning, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Box != 5 || s.Status != StatusMastered {
		t.Errorf("got %+v, want box 5 mastered", s)
	}
	if want := now.AddDate(0, 0, 16); !s.NextReviewAt.Equal(want) {
		t.Errorf("next = %v, want %v", s.NextReviewAt, want)
	}
}

func TestApplyAnswerIncorrectResets(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	s, err := ApplyAnswer(3, StatusLearning, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Box != 1 || s.Status != StatusLearning {
		t.Errorf("got %+v, want box 1 learning", s)
	}
	if want := now.AddDate(0, 0, 1); !s.NextReviewAt.Equal(want) {
		t.Errorf("next = %v, want %v", s.NextReviewAt, want)
	}

	// mastered card answered incorrectly → back to learning, box 1
	s, err = ApplyAnswer(5, StatusMastered, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Box != 1 || s.Status != StatusLearning {
		t.Errorf("got %+v, want box 1 learning", s)
	}
}

func TestApplyAnswerInvalidInput(t *testing.T) {
	now := time.Now()
	if _, err := ApplyAnswer(0, StatusNew, true, now); err == nil {
		t.Error("box 0 must fail")
	}
	if _, err := ApplyAnswer(6, StatusNew, true, now); err == nil {
		t.Error("box 6 must fail")
	}
	if _, err := ApplyAnswer(1, CardStatus("bogus"), true, now); err == nil {
		t.Error("bogus status must fail")
	}
	if _, err := ApplyAnswer(1, StatusNew, true, time.Time{}); err == nil {
		t.Error("zero time must fail")
	}
}
