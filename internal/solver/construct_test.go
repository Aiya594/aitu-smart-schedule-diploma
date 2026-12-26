package solver

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// Each stream has a double lecture and two weekly labs. Both room pools,
// instructors and mandatory cohorts are shared between streams.
func constructionProblem(n int) Problem {
	p := Problem{Grid: Grid{Days: 5, PairsPerDay: 6}}
	for i := 0; i < (n+9)/10; i++ {
		for _, kind := range []string{"hall", "lab"} {
			p.Rooms = append(p.Rooms, Room{ID: fmt.Sprintf("%s%d", kind, i), Type: kind, Capacity: 30})
		}
	}
	for i := 0; i < n/2; i++ {
		p.Teachers = append(p.Teachers, Teacher{ID: fmt.Sprintf("T%d", i), Unavailable: []Slot{{4, i % 6}}})
	}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("C%d", i)
		group := fmt.Sprintf("G%d", i/5)
		p.Courses = append(p.Courses, Course{ID: id, MandatoryFor: []string{group}})
		p.Streams = append(p.Streams, Stream{
			ID: id, CourseID: id, TeacherID: p.Teachers[i%len(p.Teachers)].ID, Size: 25, Cohorts: []string{group},
			Sessions: []Session{
				{ID: id + "-lecture", RoomType: "hall", DurationPairs: 2, PerWeek: 1},
				{ID: id + "-lab", RoomType: "lab", DurationPairs: 1, PerWeek: 2},
			},
		})
	}
	p.Fixed = []Assignment{{SessionID: "C0-lecture", RoomID: "hall0", Slot: Slot{0, 1}}}
	return p
}

func TestConstructScale(t *testing.T) {
	for _, n := range []int{50, 100} {
		t.Run(fmt.Sprintf("%d_streams", n), func(t *testing.T) {
			p := constructionProblem(n)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			solver := Constructor{Seed: 42}
			var previous []Assignment
			for run := 0; run < 2; run++ {
				sol, report, err := solver.Solve(ctx, p)
				if err != nil || report != nil || sol == nil {
					t.Fatalf("solve: %v, report: %+v", err, report)
				}
				if len(sol.Assignments) != 3*n || !slices.Contains(sol.Assignments, p.Fixed[0]) {
					t.Fatal("missing occurrences or moved fixed session")
				}
				if run > 0 && !slices.Equal(previous, sol.Assignments) {
					t.Fatal("different result for identical seed")
				}
				previous = sol.Assignments
			}
		})
	}
}

func TestConstructBacktracks(t *testing.T) {
	// Choosing slot 0 first leaves two sessions competing for slot 1.
	// Restoring the first choice and moving it to slot 2 solves the puzzle.
	v := func(pair int) Placement { return Placement{RoomID: "R", Slot: Slot{0, pair}, Mask: 1 << pair} }
	m := Model{Sessions: []SessionInstance{
		{SessionID: "a", Domain: []Placement{v(0), v(2)}},
		{SessionID: "b", Domain: []Placement{v(0), v(1)}},
		{SessionID: "c", Domain: []Placement{v(0), v(1)}},
	}}
	s := newSearch(Problem{}, m)
	if !s.place(t.Context(), 3) || s.assignments[0].Slot != (Slot{0, 2}) {
		t.Fatal("failed to undo dead end")
	}
}

func TestConstructMRV(t *testing.T) {
	m, err := BuildModel(readPrecheckProblem(t, "problem"))
	if err != nil {
		t.Fatal(err)
	}
	m.Sessions[0], m.Sessions[1] = m.Sessions[1], m.Sessions[0]
	s := newSearch(readPrecheckProblem(t, "problem"), m)
	if s.selectMRV() != 1 {
		t.Fatal("expected the fixed occurrence first")
	}
	fixed := m.Sessions[1].Domain[0]
	s.rooms[fixed.RoomID] = fixed.Mask
	if s.selectMRV() != -1 {
		t.Fatal("expected forward checking to detect a blocked occurrence")
	}
}

func TestConstructFailure(t *testing.T) {
	solver := Constructor{}
	p := readPrecheckProblem(t, "prechecks/teacher_overload")
	sol, report, err := solver.Solve(t.Context(), p)
	if sol != nil || err != nil || report == nil || len(report.Prechecks) != 1 {
		t.Fatal("expected failed precheck")
	}

	p = readPrecheckProblem(t, "problem")
	second := p.Fixed[0]
	second.Occurrence = 1
	p.Fixed = append(p.Fixed, second)
	sol, report, err = solver.Solve(t.Context(), p)
	if sol != nil || report == nil || len(report.Prechecks) != 0 || err != nil {
		t.Fatal("conflicting fixed sessions must be infeasible")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := solver.Solve(ctx, p); err != context.Canceled {
		t.Fatalf("got %v, want cancellation", err)
	}
	if _, _, err := solver.Solve(t.Context(), Problem{}); err == nil {
		t.Fatal("expected invalid grid error")
	}
}
