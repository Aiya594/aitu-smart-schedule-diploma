package solver

import "slices"

type ValidationResult struct {
	Violations       []Violation
	SoftByConstraint map[string]float64 // Raw penalties before applying W1–W5.
	SoftCost         float64
}

func (r *ValidationResult) reject(rule, message string, assignments ...Assignment) {
	r.Violations = append(r.Violations, Violation{Rule: rule, Message: message, Assignments: assignments})
}

type occurrence struct {
	id    string
	index int
}

type lesson struct {
	stream   Stream
	duration int
	roomType string
}

// Validate recomputes feasibility and F from the assignments alone. It uses
// individual slots, independent of generator domains, masks and cached costs.
// Costs on invalid schedules are diagnostic only.
func Validate(p Problem, solution Solution) ValidationResult {
	terms := map[string]float64{"S1": 0, "S2": 0, "S3": 0, "S4": 0, "S5": 0}
	r := ValidationResult{SoftByConstraint: terms}
	rooms := make(map[string]Room)
	for _, room := range p.Rooms {
		rooms[room.ID] = room
	}
	teachers := make(map[string]Teacher)
	for _, teacher := range p.Teachers {
		teachers[teacher.ID] = teacher
	}

	// A mandatory course is compulsory at a particular time only when
	// the cohort has no alternative stream for that course.
	mandatory := make(map[string][]string)
	for _, c := range p.Courses {
		mandatory[c.ID] = c.MandatoryFor
	}
	count := make(map[[2]string]int)
	lessons := make(map[occurrence]lesson)
	var expected []occurrence
	for _, stream := range p.Streams {
		for _, cohort := range stream.Cohorts {
			count[[2]string{stream.CourseID, cohort}]++
		}
		for _, s := range stream.Sessions {
			for i := 0; i < s.PerWeek; i++ {
				k := occurrence{s.ID, i}
				lessons[k] = lesson{stream, s.DurationPairs, s.RoomType}
				expected = append(expected, k)
			}
		}
	}
	required := func(course, cohort string) bool {
		return count[[2]string{course, cohort}] == 1 && slices.Contains(mandatory[course], cohort)
	}

	seen := make(map[occurrence]Assignment)
	occupied := make(map[Slot][]Assignment)
	taught := make(map[string]map[Slot]bool)
	attended := make(map[string]map[Slot]bool)
	for _, a := range solution.Assignments {
		k := occurrence{a.SessionID, a.Occurrence}
		l, ok := lessons[k]
		if !ok {
			r.reject("Domain", "Unknown session occurrence", a)
			continue
		}
		if first, duplicate := seen[k]; duplicate {
			r.reject("Domain", "Duplicate session occurrence", first, a)
		} else {
			seen[k] = a
		}

		s := l.stream
		room, exists := rooms[a.RoomID]
		if !exists || room.Type != l.roomType || room.Capacity < s.Size || room.Capacity <= 0 {
			r.reject("Domain", "Room missing, too small or wrong type", a)
		} else {
			terms["S5"] += float64(room.Capacity-s.Size) / float64(room.Capacity)
		}
		if !p.Grid.Fits(a.Slot, l.duration) {
			r.reject("Domain", "Session outside the daily grid", a)
			continue
		}
		teacher, exists := teachers[s.TeacherID]
		if !exists {
			r.reject("Domain", "Unknown teacher", a)
		}
		unavailable := false
		for i := 0; i < l.duration; i++ {
			slot := Slot{a.Slot[0], a.Slot[1] + i}
			unavailable = unavailable || slices.Contains(teacher.Unavailable, slot)
			markSlot(taught, s.TeacherID, slot)
			for _, cohort := range s.Cohorts {
				markSlot(attended, cohort, slot)
			}
			for _, b := range occupied[slot] {
				other := lessons[occurrence{b.SessionID, b.Occurrence}].stream
				// Count each hard clash once, even if several pairs overlap.
				first := slot == a.Slot || slot == b.Slot
				if first && a.RoomID == b.RoomID {
					r.reject("H1", "Room double-booked", b, a)
				}
				if first && s.TeacherID == other.TeacherID {
					r.reject("H2", "Teacher double-booked", b, a)
				}
				if first && s.ID == other.ID {
					r.reject("H3", "Stream sessions overlap", b, a)
				}
				if s.CourseID == other.CourseID {
					continue
				}
				for _, cohort := range s.Cohorts {
					if !slices.Contains(other.Cohorts, cohort) {
						continue
					}
					terms["S4"]++ // Per shared cohort and overlapping pair.
					if first && required(s.CourseID, cohort) && required(other.CourseID, cohort) {
						r.reject("H4", "Mandatory courses overlap for "+cohort, b, a)
					}
				}
			}
			occupied[slot] = append(occupied[slot], a)
		}
		if unavailable {
			r.reject("Domain", "Teacher unavailable", a)
		}
	}
	for _, k := range expected {
		if _, ok := seen[k]; !ok {
			r.reject("Domain", "Missing session occurrence", Assignment{SessionID: k.id, Occurrence: k.index})
		}
	}
	for _, fixed := range p.Fixed {
		actual, ok := seen[occurrence{fixed.SessionID, fixed.Occurrence}]
		if !ok {
			r.reject("Confirmed", "Confirmed session missing", fixed)
		} else if actual != fixed {
			r.reject("Confirmed", "Confirmed room or time changed", fixed, actual)
		}
	}

	// S1 charges each missed preferred slot or occupied avoided slot once.
	for _, t := range p.Teachers {
		for _, pref := range t.Preferences {
			if taught[t.ID][pref.Slot] == pref.Avoid {
				terms["S1"] += float64(pref.Weight)
			}
		}
	}
	for _, slots := range attended {
		gaps, spread := dailyPenalties(p.Grid, slots)
		terms["S2"] += float64(gaps)
		terms["S3"] += float64(spread)
	}
	w := p.Weights
	r.SoftCost = w.W1*terms["S1"] + w.W2*terms["S2"] + w.W3*terms["S3"] + w.W4*terms["S4"] + w.W5*terms["S5"]
	return r
}

func markSlot(calendar map[string]map[Slot]bool, id string, slot Slot) {
	if calendar[id] == nil {
		calendar[id] = make(map[Slot]bool)
	}
	calendar[id][slot] = true
}

// S2 counts empty pairs between classes. S3 is the busiest minus the
// lightest day's occupied pairs, including days with no classes.
func dailyPenalties(g Grid, slots map[Slot]bool) (gaps, spread int) {
	low, high := g.PairsPerDay, 0
	for day := 0; day < g.Days; day++ {
		last, load := -1, 0
		for pair := 0; pair < g.PairsPerDay; pair++ {
			if !slots[Slot{day, pair}] {
				continue
			}
			if last >= 0 {
				gaps += pair - last - 1
			}
			last = pair
			load++
		}
		low, high = min(low, load), max(high, load)
	}
	return gaps, high - low
}
