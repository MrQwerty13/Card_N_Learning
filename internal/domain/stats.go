package domain

// Stats is the aggregated progress snapshot for the local user.
type Stats struct {
	Decks   int
	Cards   CardStats
	Boxes   [MaxBox]int // cards per Leitner box, index 0 = box 1
	Due     int
	Rating  int // gamification points (see RatingOf)
	Reviews ReviewStats
}

// CardStats counts cards by learning status.
type CardStats struct {
	Total    int
	New      int
	Learning int
	Mastered int
}

// ReviewStats summarises answer history.
type ReviewStats struct {
	Total      int
	Correct    int
	Accuracy   float64      // percent, one decimal (0 when there are no reviews)
	StreakDays int          // consecutive active days ending today (or yesterday)
	Daily      []DailyPoint // last 30 local days, ascending, zeros included
}

// DailyPoint is one day of review activity (local date).
type DailyPoint struct {
	Date    string // YYYY-MM-DD
	Total   int
	Correct int
}
