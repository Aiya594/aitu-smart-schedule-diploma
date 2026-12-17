package solver

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestBuildModelExample(t *testing.T) {
	data, err := os.ReadFile("../../testdata/problem.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Problem
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	m, err := BuildModel(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Sessions) != 2 {
		t.Fatalf("got %d occurrences, want 2", len(m.Sessions))
	}
	for i, s := range m.Sessions {
		if s.StreamID != "DB-02" || s.TeacherID != "T-0031" || s.SessionID != "DB-02-lab" || s.Occurrence != i {
			t.Fatalf("unexpected occurrence %d: %+v", i, s)
		}
	}
	want := []Placement{{RoomID: "C1.2.218", Slot: Slot{1, 1}, Mask: 3 << 7}}
	if !slices.Equal(m.Sessions[0].Domain, want) {
		t.Errorf("fixed domain = %v, want %v", m.Sessions[0].Domain, want)
	}
	// Five starts per day, minus three starts that hit unavailable pairs.
	if got := len(m.Sessions[1].Domain); got != 22 {
		t.Errorf("second domain size = %d, want 22", got)
	}
}

func TestBuildModelDomain(t *testing.T) {
	p := Problem{
		Grid:     Grid{Days: 2, PairsPerDay: 3},
		Teachers: []Teacher{{ID: "T", Unavailable: []Slot{{0, 1}}}},
		Rooms: []Room{
			{ID: "small", Type: "lab", Capacity: 19},
			{ID: "wrong", Type: "hall", Capacity: 30},
			{ID: "fits", Type: "lab", Capacity: 20},
			{ID: "large", Type: "lab", Capacity: 25},
		},
		Streams: []Stream{{
			ID: "S", TeacherID: "T", Size: 20,
			Sessions: []Session{{ID: "L", RoomType: "lab", DurationPairs: 2, PerWeek: 1}},
		}},
	}
	m, err := BuildModel(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []Placement{
		{"fits", Slot{1, 0}, 0b011000},
		{"fits", Slot{1, 1}, 0b110000},
		{"large", Slot{1, 0}, 0b011000},
		{"large", Slot{1, 1}, 0b110000},
	}
	if got := m.Sessions[0].Domain; !slices.Equal(got, want) {
		t.Errorf("domain = %v, want %v", got, want)
	}

	p.Fixed = []Assignment{{SessionID: "L", Slot: Slot{0, 0}, RoomID: "fits"}}
	m, err = BuildModel(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Sessions[0].Domain) != 0 {
		t.Error("fixed placement overlaps teacher unavailability, want empty domain")
	}
}

func TestWeeklyMaskLimits(t *testing.T) {
	g := Grid{Days: 8, PairsPerDay: 8}
	if g.slotMask(Slot{7, 7}, 1) != 1<<63 {
		t.Error("last pair must occupy bit 63")
	}
	if _, err := BuildModel(Problem{Grid: Grid{Days: 5, PairsPerDay: 13}}); err == nil {
		t.Error("expected an error for a 65-pair week")
	}
}
