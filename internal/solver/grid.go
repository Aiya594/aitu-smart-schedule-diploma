// Package solver models weekly timetables independently of storage and HTTP.
package solver

type Grid struct {
	Days        int `json:"days"`
	PairsPerDay int `json:"pairsPerDay"`
}

// Slot is a zero-based [day, pair] coordinate in the weekly grid.
type Slot [2]int

// Fits reports whether consecutive pairs starting at start fit in one day.
func (g Grid) Fits(start Slot, durationPairs int) bool {
	day, pair := start[0], start[1]
	return day >= 0 && day < g.Days &&
		pair >= 0 && pair < g.PairsPerDay &&
		durationPairs > 0 && durationPairs <= g.PairsPerDay-pair
}
