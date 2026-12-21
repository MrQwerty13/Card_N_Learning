package httpapi

import (
	"net/http"

	"github.com/MrQwerty13/Card_N_Learning/internal/domain"
)

type cardStatsJSON struct {
	Total    int `json:"total"`
	New      int `json:"new"`
	Learning int `json:"learning"`
	Mastered int `json:"mastered"`
}

type dailyJSON struct {
	Date    string `json:"date"`
	Total   int    `json:"total"`
	Correct int    `json:"correct"`
}

type reviewStatsJSON struct {
	Total      int         `json:"total"`
	Correct    int         `json:"correct"`
	Accuracy   float64     `json:"accuracy"`
	StreakDays int         `json:"streak_days"`
	Daily      []dailyJSON `json:"daily"`
}

type statsJSON struct {
	Decks   int             `json:"decks"`
	Cards   cardStatsJSON   `json:"cards"`
	Boxes   []int           `json:"boxes"`
	Due     int             `json:"due"`
	Rating  int             `json:"rating"`
	Reviews reviewStatsJSON `json:"reviews"`
}

func toStatsJSON(st domain.Stats) statsJSON {
	boxes := make([]int, domain.MaxBox)
	copy(boxes, st.Boxes[:])
	daily := make([]dailyJSON, 0, len(st.Reviews.Daily))
	for _, d := range st.Reviews.Daily {
		daily = append(daily, dailyJSON{Date: d.Date, Total: d.Total, Correct: d.Correct})
	}
	return statsJSON{
		Decks: st.Decks,
		Cards: cardStatsJSON{
			Total: st.Cards.Total, New: st.Cards.New,
			Learning: st.Cards.Learning, Mastered: st.Cards.Mastered,
		},
		Boxes:  boxes,
		Due:    st.Due,
		Rating: st.Rating,
		Reviews: reviewStatsJSON{
			Total: st.Reviews.Total, Correct: st.Reviews.Correct,
			Accuracy: st.Reviews.Accuracy, StreakDays: st.Reviews.StreakDays,
			Daily: daily,
		},
	}
}

// GET /api/stats
func (a *api) getStats(w http.ResponseWriter, r *http.Request) {
	st, err := a.stats.Get(r.Context(), userID(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toStatsJSON(st))
}
