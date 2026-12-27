package solver

import (
	"maps"
	"slices"
	"testing"
)

func validationCase() (Problem, Solution) {
	p := Problem{
		Grid:     Grid{Days: 2, PairsPerDay: 6},
		Courses:  []Course{{ID: "A", MandatoryFor: []string{"G"}}, {ID: "B", MandatoryFor: []string{"G"}}},
		Teachers: []Teacher{{ID: "T1"}, {ID: "T2"}},
		Rooms:    []Room{{ID: "R1", Type: "lab", Capacity: 20}, {ID: "R2", Type: "lab", Capacity: 40}},
		Streams: []Stream{
			{ID: "A1", CourseID: "A", TeacherID: "T1", Size: 20, Cohorts: []string{"G"},
				Sessions: []Session{{ID: "a", RoomType: "lab", DurationPairs: 2, PerWeek: 1}}},
			{ID: "B1", CourseID: "B", TeacherID: "T2", Size: 20, Cohorts: []string{"G"},
				Sessions: []Session{{ID: "b", RoomType: "lab", DurationPairs: 2, PerWeek: 1}}},
		},
	}
	return p, Solution{Assignments: []Assignment{
		{SessionID: "a", Slot: Slot{0, 0}, RoomID: "R1"},
		{SessionID: "b", Slot: Slot{0, 2}, RoomID: "R2"},
	}}
}

func checkRules(t *testing.T, p Problem, s Solution, want ...string) {
	t.Helper()
	result := Validate(p, s)
	var got []string
	for _, v := range result.Violations {
		if v.Message == "" || len(v.Assignments) == 0 {
			t.Errorf("missing violation details: %+v", v)
		}
		got = append(got, v.Rule)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", result.Violations, want)
	}
}

func TestValidateOverlaps(t *testing.T) {
	p, s := validationCase()
	checkRules(t, p, s)
	s.Assignments[1].Slot = Slot{0, 1}
	checkRules(t, p, s, "H4")
	p.Streams[1].TeacherID = "T1"
	s.Assignments[1].RoomID = "R1"
	s.Assignments[1].Slot = Slot{0, 0}
	checkRules(t, p, s, "H1", "H2", "H4")
	p.Streams = p.Streams[:1]
	p.Streams[0].Sessions[0].PerWeek = 2
	s.Assignments[1] = Assignment{SessionID: "a", Occurrence: 1, Slot: Slot{0, 1}, RoomID: "R2"}
	checkRules(t, p, s, "H2", "H3")
}

func TestValidateCohortAlternatives(t *testing.T) {
	p, s := validationCase()
	s.Assignments[1].Slot = Slot{0, 0}
	p.Streams = append(p.Streams, Stream{ID: "B2", CourseID: "B", Cohorts: []string{"other"}})
	checkRules(t, p, s, "H4")
	p.Streams[2].Cohorts = []string{"G"}
	checkRules(t, p, s)
	p.Streams = p.Streams[:2]
	p.Courses[1].MandatoryFor = nil
	checkRules(t, p, s)
}

func TestValidateConfirmed(t *testing.T) {
	p, s := validationCase()
	p.Fixed = []Assignment{s.Assignments[0]}
	checkRules(t, p, s)
	s.Assignments[0].RoomID = "R2"
	checkRules(t, p, s, "Confirmed")
	s.Assignments[0] = p.Fixed[0]
	s.Assignments[0].Slot = Slot{1, 0}
	checkRules(t, p, s, "Confirmed")
	s.Assignments = s.Assignments[1:]
	checkRules(t, p, s, "Confirmed", "Domain")
}

func TestValidateDomain(t *testing.T) {
	for name, plant := range map[string]func(*Problem, *Solution){
		"too small":               func(p *Problem, _ *Solution) { p.Rooms[0].Capacity = 19 },
		"wrong type":              func(p *Problem, _ *Solution) { p.Rooms[0].Type = "hall" },
		"unknown room":            func(_ *Problem, s *Solution) { s.Assignments[0].RoomID = "missing" },
		"unknown teacher":         func(p *Problem, _ *Solution) { p.Streams[0].TeacherID = "missing" },
		"second pair unavailable": func(p *Problem, _ *Solution) { p.Teachers[0].Unavailable = []Slot{{0, 1}} },
		"overnight":               func(_ *Problem, s *Solution) { s.Assignments[1].Slot = Slot{0, 5} },
		"duplicate": func(_ *Problem, s *Solution) {
			s.Assignments = append(s.Assignments, Assignment{SessionID: "a", RoomID: "R1", Slot: Slot{1, 0}})
		},
		"unknown occurrence": func(_ *Problem, s *Solution) {
			s.Assignments = append(s.Assignments, Assignment{SessionID: "b", Occurrence: 1})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, s := validationCase()
			plant(&p, &s)
			checkRules(t, p, s, "Domain")
		})
	}
}

func TestValidateRecomputesCost(t *testing.T) {
	p, s := validationCase()
	p.Weights = Weights{W1: 2, W2: 3, W3: 4, W4: 5, W5: 6}
	p.Teachers[0].Preferences = []Preference{
		{Slot: Slot{0, 0}, Weight: 3},
		{Slot: Slot{0, 1}, Weight: 2, Avoid: true},
		{Slot: Slot{1, 0}, Weight: 1},
		{Slot: Slot{1, 1}, Weight: 3, Avoid: true},
	}
	s.Assignments[1].Slot = Slot{0, 4}
	s.SoftCost = 999
	s.SoftByConstraint = map[string]float64{"S1": 999}
	got := Validate(p, s)
	want := map[string]float64{"S1": 3, "S2": 2, "S3": 4, "S4": 0, "S5": 0.5}
	if !maps.Equal(got.SoftByConstraint, want) || got.SoftCost != 31 {
		t.Fatalf("gap case: %+v", got)
	}

	// Overlapping electives occupy three distinct pairs and share one pair.
	p.Courses[1].MandatoryFor = nil
	s.Assignments[1].Slot = Slot{0, 1}
	got = Validate(p, s)
	want = map[string]float64{"S1": 3, "S2": 0, "S3": 3, "S4": 1, "S5": 0.5}
	if !maps.Equal(got.SoftByConstraint, want) || got.SoftCost != 26 {
		t.Fatalf("overlap case: %+v", got)
	}
}
