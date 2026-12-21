package domain

import "testing"

func TestRatingOf(t *testing.T) {
	cases := map[string]struct {
		cards []Card
		want  int
	}{
		"empty":       {nil, 0},
		"new is free": {[]Card{{Status: StatusNew}}, 0},
		"learning":    {[]Card{{Status: StatusLearning}}, RatingLearning},
		"mastered":    {[]Card{{Status: StatusMastered}}, RatingMastered},
		"mixed": {[]Card{
			{Status: StatusNew},
			{Status: StatusLearning},
			{Status: StatusLearning},
			{Status: StatusMastered},
		}, RatingLearning*2 + RatingMastered},
		"unknown status earns nothing": {[]Card{{Status: "meh"}}, 0},
	}
	for name, tc := range cases {
		if got := RatingOf(tc.cards); got != tc.want {
			t.Errorf("%s: got %d, want %d", name, got, tc.want)
		}
	}
}
