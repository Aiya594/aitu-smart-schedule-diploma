package solver

import "fmt"

type Model struct {
	Grid     Grid
	Sessions []SessionInstance
}

// SessionInstance represents one weekly occurrence of a stream's session.
type SessionInstance struct {
	StreamID   string
	TeacherID  string
	SessionID  string
	Occurrence int
	Domain     []Placement
}

type Placement struct {
	RoomID string
	Slot   Slot
	Mask   uint64 // Bit day*PairsPerDay+pair is set for each occupied pair.
}

func (g Grid) slotMask(start Slot, duration int) uint64 {
	first := start[0]*g.PairsPerDay + start[1]
	return (uint64(1)<<duration - 1) << first
}

// BuildModel rejects malformed input but preserves empty domains for diagnosis.
// Conflicts between different occurrences are checked separately during search.
func BuildModel(p Problem) (Model, error) {
	g := p.Grid
	if g.Days <= 0 || g.PairsPerDay <= 0 || g.Days > 64/g.PairsPerDay {
		return Model{}, fmt.Errorf("weekly grid must contain 1 to 64 pairs")
	}

	unavailable := make(map[string]uint64)
	for _, teacher := range p.Teachers {
		if _, exists := unavailable[teacher.ID]; exists {
			return Model{}, fmt.Errorf("duplicate teacher %q", teacher.ID)
		}
		var mask uint64
		for _, slot := range teacher.Unavailable {
			if !g.Fits(slot, 1) {
				return Model{}, fmt.Errorf("teacher %q: invalid unavailable slot %v", teacher.ID, slot)
			}
			mask |= g.slotMask(slot, 1)
		}
		unavailable[teacher.ID] = mask
	}

	type key struct {
		id         string
		occurrence int
	}
	fixed := make(map[key]Assignment)
	for _, a := range p.Fixed {
		k := key{a.SessionID, a.Occurrence}
		if _, exists := fixed[k]; exists {
			return Model{}, fmt.Errorf("duplicate fixed assignment for %q occurrence %d", k.id, k.occurrence)
		}
		fixed[k] = a
	}

	model := Model{Grid: g}
	seen := make(map[string]bool)
	for _, stream := range p.Streams {
		blocked, ok := unavailable[stream.TeacherID]
		if !ok {
			return Model{}, fmt.Errorf("stream %q: unknown teacher %q", stream.ID, stream.TeacherID)
		}
		for _, session := range stream.Sessions {
			if seen[session.ID] || session.ID == "" {
				return Model{}, fmt.Errorf("missing or duplicate session ID %q", session.ID)
			}
			seen[session.ID] = true
			if session.PerWeek <= 0 || session.DurationPairs <= 0 {
				return Model{}, fmt.Errorf("session %q: frequency and duration must be positive", session.ID)
			}
			for i := 0; i < session.PerWeek; i++ {
				k := key{session.ID, i}
				a, locked := fixed[k]
				var lock *Assignment
				if locked {
					lock = &a
					delete(fixed, k)
				}
				model.Sessions = append(model.Sessions, SessionInstance{
					StreamID: stream.ID, TeacherID: stream.TeacherID,
					SessionID: session.ID, Occurrence: i, Domain: p.domain(session, stream.Size, blocked, lock),
				})
			}
		}
	}
	if len(fixed) != 0 {
		return Model{}, fmt.Errorf("fixed assignment references an unknown occurrence")
	}
	return model, nil
}

func (p Problem) domain(s Session, size int, blocked uint64, fixed *Assignment) []Placement {
	var domain []Placement
	for _, room := range p.Rooms {
		if room.Type != s.RoomType || room.Capacity < size || (fixed != nil && room.ID != fixed.RoomID) {
			continue
		}
		for day := 0; day < p.Grid.Days; day++ {
			for pair := 0; pair <= p.Grid.PairsPerDay-s.DurationPairs; pair++ {
				slot := Slot{day, pair}
				if fixed != nil && slot != fixed.Slot {
					continue
				}
				mask := p.Grid.slotMask(slot, s.DurationPairs)
				if mask&blocked == 0 {
					domain = append(domain, Placement{RoomID: room.ID, Slot: slot, Mask: mask})
				}
			}
		}
	}
	return domain
}
