package domain

// Rating points per card status (spec 1.2#3: rating is awarded for
// learned words; merely adding a word to the vocabulary must not count
// as having learned it, so new cards are worth nothing).
const (
	RatingNew      = 0
	RatingLearning = 1
	RatingMastered = 5
)

// RatingOf sums the rating points of all cards.
func RatingOf(cards []Card) int {
	total := 0
	for _, c := range cards {
		switch c.Status {
		case StatusLearning:
			total += RatingLearning
		case StatusMastered:
			total += RatingMastered
		}
	}
	return total
}
