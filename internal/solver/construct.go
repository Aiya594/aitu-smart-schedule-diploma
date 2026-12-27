package solver

import (
	"context"
	"math/rand/v2"
	"slices"
)

// Constructor implements the feasibility phase only. It stops at the first
// complete timetable and leaves soft costs for independent evaluation.
type Constructor struct{ Seed int64 }

var _ Solver = Constructor{}

func (c Constructor) Solve(ctx context.Context, p Problem) (*Solution, *InfeasibilityReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	m, err := BuildModel(p)
	if err != nil {
		return nil, nil, err
	}
	if failures := m.Precheck(p); len(failures) > 0 {
		return nil, &InfeasibilityReport{Prechecks: failures, Conflicts: []Conflict{}}, nil
	}

	// Only reorder the model's private domains. Fixed occurrences already
	// have exactly one legal placement and cannot move during backtracking.
	rng := rand.New(rand.NewPCG(uint64(c.Seed), 0))
	for _, s := range m.Sessions {
		rng.Shuffle(len(s.Domain), func(i, j int) { s.Domain[i], s.Domain[j] = s.Domain[j], s.Domain[i] })
	}
	search := newSearch(p, m)
	found := search.place(ctx, len(m.Sessions))
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if !found {
		// A conflict explanation requires the later diagnosis phase.
		return nil, &InfeasibilityReport{Prechecks: []PrecheckError{}, Conflicts: []Conflict{}}, nil
	}
	return &Solution{Assignments: search.assignments}, nil, nil
}

type searchState struct {
	sessions    []SessionInstance
	assignments []Assignment
	assigned    []bool
	rooms       map[string]uint64
	// Each occurrence shares calendars with its teacher, stream and
	// mandatory single-stream cohorts. Room choice varies by placement.
	calendars [][]*uint64
}

func newSearch(p Problem, m Model) *searchState {
	n := len(m.Sessions)
	state := &searchState{
		sessions: m.Sessions, assignments: make([]Assignment, n), assigned: make([]bool, n),
		rooms: make(map[string]uint64), calendars: make([][]*uint64, n),
	}
	mandatory := make(map[string][]string)
	for _, course := range p.Courses {
		mandatory[course.ID] = course.MandatoryFor
	}
	count := make(map[[2]string]int)
	for _, s := range p.Streams {
		for _, group := range s.Cohorts {
			count[[2]string{s.CourseID, group}]++
		}
	}
	teachers := make(map[string]*uint64)
	cohorts := make(map[string]*uint64)
	streams := make(map[string][]*uint64)
	for _, s := range p.Streams {
		if teachers[s.TeacherID] == nil {
			teachers[s.TeacherID] = new(uint64)
		}
		resources := []*uint64{teachers[s.TeacherID], new(uint64)}
		for _, group := range s.Cohorts {
			if count[[2]string{s.CourseID, group}] != 1 || !slices.Contains(mandatory[s.CourseID], group) {
				continue
			}
			if cohorts[group] == nil {
				cohorts[group] = new(uint64)
			}
			resources = append(resources, cohorts[group])
		}
		streams[s.ID] = resources
	}
	for i, s := range m.Sessions {
		state.calendars[i] = streams[s.StreamID]
	}
	return state
}

func (s *searchState) blocked(i int) uint64 {
	var mask uint64
	for _, calendar := range s.calendars[i] {
		mask |= *calendar
	}
	return mask
}

// Recompute legal values from occupancy instead of copying domains. A zero
// count prunes the branch immediately. Otherwise pick the smallest domain.
func (s *searchState) selectMRV() int {
	best, minimum := -1, 0
	for i, session := range s.sessions {
		if s.assigned[i] {
			continue
		}
		blocked := s.blocked(i)
		count := 0
		for _, v := range session.Domain {
			if (blocked|s.rooms[v.RoomID])&v.Mask != 0 {
				continue
			}
			count++
			if best >= 0 && count >= minimum {
				break
			}
		}
		if count == 0 {
			return -1
		}
		if best < 0 || count < minimum {
			best, minimum = i, count
		}
	}
	return best
}

func (s *searchState) place(ctx context.Context, left int) bool {
	if ctx.Err() != nil {
		return false
	}
	if left == 0 {
		return true
	}
	i := s.selectMRV()
	if i < 0 {
		return false
	}
	session := s.sessions[i]
	blocked := s.blocked(i)
	s.assigned[i] = true
	for _, v := range session.Domain {
		if ctx.Err() != nil {
			return false
		}
		if (blocked|s.rooms[v.RoomID])&v.Mask != 0 {
			continue
		}
		s.assignments[i] = Assignment{SessionID: session.SessionID, Occurrence: session.Occurrence, RoomID: v.RoomID, Slot: v.Slot}
		s.rooms[v.RoomID] |= v.Mask
		for _, calendar := range s.calendars[i] {
			*calendar |= v.Mask
		}
		if s.place(ctx, left-1) {
			return true
		}
		s.rooms[v.RoomID] &^= v.Mask
		for _, calendar := range s.calendars[i] {
			*calendar &^= v.Mask
		}
	}
	s.assigned[i] = false
	return false
}
