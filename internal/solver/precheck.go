package solver

import (
	"fmt"
	"maps"
	"math/bits"
	"slices"
)

type PrecheckError struct {
	Code string `json:"code"`
	Ref  string `json:"ref"`
	Text string `json:"text"`
}

// Precheck runs before search using the model built from p. Passing these
// necessary conditions does not guarantee a feasible timetable.
func (m Model) Precheck(p Problem) []PrecheckError {
	failures := []PrecheckError{}
	for _, s := range m.Sessions {
		if len(s.Domain) == 0 {
			failures = append(failures, PrecheckError{
				Code: "EMPTY_DOMAIN", Ref: "session:" + s.SessionID,
				Text: fmt.Sprintf("Session %s (occurrence %d) has no valid room and time combination.", s.SessionID, s.Occurrence+1),
			})
		}
	}

	week := m.Grid.Days * m.Grid.PairsPerDay
	teacherLoad := make(map[string]int)
	roomLoad := make(map[string]int)
	roomCount := make(map[string]int)
	for _, room := range p.Rooms {
		roomCount[room.Type]++
	}

	// H4 applies only to mandatory courses with one stream for this cohort.
	type courseCohort struct{ course, cohort string }
	streamCount := make(map[courseCohort]int)
	mandatory := make(map[string][]string)
	for _, c := range p.Courses {
		mandatory[c.ID] = c.MandatoryFor
	}
	for _, s := range p.Streams {
		for _, cohort := range s.Cohorts {
			streamCount[courseCohort{s.CourseID, cohort}]++
		}
	}
	cohortLoad := make(map[string]int)
	for _, s := range p.Streams {
		load := 0
		for _, session := range s.Sessions {
			pairs := session.DurationPairs * session.PerWeek
			load += pairs
			roomLoad[session.RoomType] += pairs
		}
		teacherLoad[s.TeacherID] += load
		for _, cohort := range s.Cohorts {
			if streamCount[courseCohort{s.CourseID, cohort}] == 1 && slices.Contains(mandatory[s.CourseID], cohort) {
				cohortLoad[cohort] += load
			}
		}
	}

	for _, t := range p.Teachers {
		var blocked uint64
		for _, slot := range t.Unavailable {
			blocked |= m.Grid.slotMask(slot, 1)
		}
		available := week - bits.OnesCount64(blocked)
		if load := teacherLoad[t.ID]; load > available {
			failures = append(failures, PrecheckError{
				Code: "TEACHER_OVERLOAD", Ref: "teacher:" + t.ID,
				Text: fmt.Sprintf("Teacher %s needs %d pairs but has only %d available.", t.ID, load, available),
			})
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(roomLoad)) {
		capacity := roomCount[kind] * week
		if load := roomLoad[kind]; load > capacity {
			failures = append(failures, PrecheckError{
				Code: "ROOM_TYPE_SHORTAGE", Ref: "room_type:" + kind,
				Text: fmt.Sprintf("Rooms of type %s need to cover %d pairs but can cover only %d per week.", kind, load, capacity),
			})
		}
	}
	for _, cohort := range slices.Sorted(maps.Keys(cohortLoad)) {
		if load := cohortLoad[cohort]; load > week {
			failures = append(failures, PrecheckError{
				Code: "COHORT_WEEK_OVERFLOW", Ref: "cohort:" + cohort,
				Text: fmt.Sprintf("Cohort %s needs %d mandatory pairs but the week has only %d.", cohort, load, week),
			})
		}
	}
	return failures
}
