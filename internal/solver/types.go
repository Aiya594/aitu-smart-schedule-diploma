package solver

import "context"

// Solver returns exactly one of a solution or an infeasibility report on success.
// Cancellation, timeouts without a result and execution failures return an error.
type Solver interface {
	Solve(ctx context.Context, problem Problem) (*Solution, *InfeasibilityReport, error)
}

type Problem struct {
	Grid     Grid      `json:"grid"`
	Courses  []Course  `json:"courses"`
	Streams  []Stream  `json:"streams"`
	Teachers []Teacher `json:"teachers"`
	Rooms    []Room    `json:"rooms"`
	Constraints
}

// Constraints keeps weights and fixed placements at the top level of solverctl JSON.
type Constraints struct {
	Weights Weights      `json:"weights"`
	Fixed   []Assignment `json:"fixed"`
}

// Weights are nonnegative coefficients for soft constraints S1 through S5.
type Weights struct {
	W1 float64 `json:"w1"`
	W2 float64 `json:"w2"`
	W3 float64 `json:"w3"`
	W4 float64 `json:"w4"`
	W5 float64 `json:"w5"`
}

type Course struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	MandatoryFor []string `json:"mandatoryFor"` // Cohort IDs for H4.
}

type Stream struct {
	ID        string    `json:"id"`
	CourseID  string    `json:"courseId"`
	TeacherID string    `json:"teacherId"`
	Size      int       `json:"size"`
	Cohorts   []string  `json:"cohorts"`
	Sessions  []Session `json:"sessions"`
}

type Session struct {
	ID            string `json:"id"` // Unique across the problem.
	Type          string `json:"type"`
	DurationPairs int    `json:"durationPairs"`
	RoomType      string `json:"roomType"`
	PerWeek       int    `json:"perWeek"`
}

type Teacher struct {
	ID          string       `json:"id"`
	Unavailable []Slot       `json:"unavailable"`
	Preferences []Preference `json:"preferences"`
}

type Preference struct {
	Slot   Slot `json:"slot"`
	Weight int  `json:"weight"`          // 1–3
	Avoid  bool `json:"avoid,omitempty"` // Defaults to a preferred slot.
}

type Room struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Capacity int    `json:"capacity"`
}

type Assignment struct {
	SessionID  string `json:"sessionId"`
	Occurrence int    `json:"occurrence"` // Zero-based index within PerWeek.
	Slot       Slot   `json:"slot"`
	RoomID     string `json:"roomId"`
}

type Solution struct {
	Assignments      []Assignment       `json:"assignments"`
	SoftCost         float64            `json:"softCost"`
	SoftByConstraint map[string]float64 `json:"softByConstraint"`
}

type Violation struct {
	Rule        string       `json:"rule"` // Domain, H1–H4 or Confirmed.
	Message     string       `json:"message"`
	Assignments []Assignment `json:"assignments"`
}

type InfeasibilityReport struct {
	Prechecks []PrecheckError `json:"prechecks"`
	Conflicts []Conflict      `json:"conflicts"`
}

type Conflict struct {
	Groups []ConstraintGroup `json:"groups"`
	Hints  []Hint            `json:"hints"`
}

type ConstraintGroup struct {
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Text   string `json:"text"`
	Reason string `json:"reason,omitempty"`
}

type Hint struct {
	Action string `json:"action"`
	Ref    string `json:"ref"`
	Text   string `json:"text"`
}
