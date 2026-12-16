package solver

import "testing"

func TestGridFits(t *testing.T) {
	grid := Grid{Days: 5, PairsPerDay: 6}
	for _, tc := range []struct {
		name     string
		start    Slot
		duration int
		want     bool
	}{
		{"full day", Slot{0, 0}, 6, true},
		{"last pair of week", Slot{4, 5}, 1, true},
		{"ends at day boundary", Slot{2, 4}, 2, true},
		{"crosses into next day", Slot{2, 4}, 3, false},
		{"negative day", Slot{-1, 0}, 1, false},
		{"outside week", Slot{5, 0}, 1, false},
		{"negative pair", Slot{0, -1}, 1, false},
		{"outside day", Slot{0, 6}, 1, false},
		{"zero duration", Slot{0, 0}, 0, false},
		{"negative duration", Slot{0, 0}, -1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := grid.Fits(tc.start, tc.duration); got != tc.want {
				t.Errorf("Fits(%v, %d) = %t, want %t", tc.start, tc.duration, got, tc.want)
			}
		})
	}
}
