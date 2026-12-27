// Package datagen builds synthetic university data that looks like a real
// timetable. It never contains names of real people.
package datagen

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/solver"
)

// template.json keeps the structure of one real trimester: groups, courses,
// rooms, and which groups share a stream. Teachers are only numbers. Group
// sizes and room capacities are invented.
//
//go:embed template.json
var templateJSON []byte

type template struct {
	Days  int         `json:"days"`
	Slots [][2]string `json:"slots"`
	Group []struct {
		Code      string   `json:"code"`
		Program   string   `json:"program"`
		Size      int      `json:"size"`
		Electives []string `json:"electives"`
	} `json:"groups"`
	Courses []struct{ Code, Name string } `json:"courses"`
	Rooms   []Room                        `json:"rooms"`
	Streams []struct {
		Course   string   `json:"course"`
		Kind     string   `json:"kind"`
		Teacher  int      `json:"teacher"`
		Groups   []string `json:"groups"`
		RoomType string   `json:"roomType"`
		Sessions [][2]int `json:"sessions"` // duration in pairs, times a week
	} `json:"streams"`
}

type Room struct {
	Code     string   `json:"code"`
	Building string   `json:"building"`
	Floor    int      `json:"floor"`
	Type     string   `json:"type"`
	Capacity int      `json:"capacity"`
	Features []string `json:"features"`
}

type Group struct {
	Code, Program string
	Size          int
	Courses       []string // Mandatory and elective course codes.
}

// Dataset is one generated university. Problem is the input of the solver, the
// other fields add what only the database needs.
type Dataset struct {
	Problem solver.Problem
	Slots   [][2]string // Start and end time of each pair.
	Groups  []Group
	Rooms   []Room
}

// Config selects the size of a data set. RoomLoad is the target share of
// occupied room time in percent. The same Config gives the same Dataset.
type Config struct {
	Streams  int
	RoomLoad int
	Seed     uint64
}

var kindNames = map[string]string{"lecture": "L", "practice": "P", "lab": "LAB"}

func Generate(c Config) (*Dataset, error) {
	var t template
	if err := json.Unmarshal(templateJSON, &t); err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	if c.Streams < 1 || c.Streams > len(t.Streams) {
		return nil, fmt.Errorf("streams must be between 1 and %d", len(t.Streams))
	}
	if c.RoomLoad < 1 || c.RoomLoad > 100 {
		return nil, fmt.Errorf("room load must be between 1 and 100 percent")
	}
	rng := rand.New(rand.NewPCG(c.Seed, 0))

	// Add groups until their streams reach the requested number. Groups come in
	// blocks of four neighbours, because neighbours share lectures.
	var order []int
	for _, block := range rng.Perm((len(t.Group) + 3) / 4) {
		for i := block * 4; i < min(block*4+4, len(t.Group)); i++ {
			order = append(order, i)
		}
	}
	chosen := make(map[string]bool)
	var picked []int
	taken := make(map[int]bool)
	for _, g := range order {
		if len(picked) == c.Streams {
			break
		}
		chosen[t.Group[g].Code] = true
		for i, s := range t.Streams {
			if len(picked) < c.Streams && !taken[i] && slices.Contains(s.Groups, t.Group[g].Code) {
				taken[i] = true
				picked = append(picked, i)
			}
		}
	}
	slices.Sort(picked)

	size := make(map[string]int)
	elective := make(map[[2]string]bool)
	program := make(map[string]string)
	for _, g := range t.Group {
		size[g.Code], program[g.Code] = g.Size, g.Program
		for _, course := range g.Electives {
			elective[[2]string{g.Code, course}] = true
		}
	}
	// A group can be split between several streams of one course.
	parts := make(map[[2]string]int)
	for _, i := range picked {
		s := t.Streams[i]
		for _, g := range s.Groups {
			parts[[2]string{g, s.Course + "-" + kindNames[s.Kind]}]++
		}
	}
	names := make(map[string]string)
	for _, course := range t.Courses {
		names[course.Code] = course.Name
	}

	d := &Dataset{Slots: t.Slots}
	d.Problem.Grid = solver.Grid{Days: t.Days, PairsPerDay: len(t.Slots)}
	d.Problem.Weights = solver.Weights{W1: 3, W2: 2, W3: 1, W4: 2, W5: 1}
	d.Problem.Fixed = []solver.Assignment{}
	courses := make(map[string]*solver.Course)
	groupCourses := make(map[string][]string)
	teacherLoad := make(map[int]int)
	number := make(map[string]int)
	for _, i := range picked {
		s := t.Streams[i]
		// Lectures and practices have different teachers and groups, so each
		// kind is a course of its own. Otherwise they would look like
		// alternative streams of one course and H4 would let them overlap.
		code := s.Course + "-" + kindNames[s.Kind]
		if courses[code] == nil {
			courses[code] = &solver.Course{ID: code, Name: names[s.Course] + " (" + s.Kind + ")", MandatoryFor: []string{}}
		}
		number[code]++
		stream := solver.Stream{
			ID: fmt.Sprintf("%s-%02d", code, number[code]), CourseID: code, TeacherID: teacherCode(s.Teacher),
		}
		students := 0.0
		for _, g := range s.Groups {
			if !chosen[g] {
				continue
			}
			stream.Cohorts = append(stream.Cohorts, g)
			share := float64(size[g]) / float64(parts[[2]string{g, code}])
			if elective[[2]string{g, s.Course}] {
				share /= 2
			} else if !slices.Contains(courses[code].MandatoryFor, g) {
				courses[code].MandatoryFor = append(courses[code].MandatoryFor, g)
			}
			if !slices.Contains(groupCourses[g], code) {
				groupCourses[g] = append(groupCourses[g], code)
			}
			students += share
		}
		if s.Kind != "lecture" {
			students = min(students, 30)
		}
		stream.Size = max(8, int(math.Round(students)))
		for n, x := range s.Sessions {
			stream.Sessions = append(stream.Sessions, solver.Session{
				ID: fmt.Sprintf("%s-%d", stream.ID, n+1), Type: s.Kind,
				DurationPairs: x[0], RoomType: s.RoomType, PerWeek: x[1],
			})
			teacherLoad[s.Teacher] += x[0] * x[1]
		}
		d.Problem.Streams = append(d.Problem.Streams, stream)
	}
	for _, code := range slices.Sorted(maps.Keys(courses)) {
		d.Problem.Courses = append(d.Problem.Courses, *courses[code])
	}
	for _, g := range t.Group {
		if len(groupCourses[g.Code]) > 0 {
			d.Groups = append(d.Groups, Group{Code: g.Code, Program: program[g.Code], Size: g.Size, Courses: groupCourses[g.Code]})
		}
	}
	for _, n := range slices.Sorted(maps.Keys(teacherLoad)) {
		d.Problem.Teachers = append(d.Problem.Teachers, inventTeacher(rng, n, teacherLoad[n], d.Problem.Grid))
	}

	var err error
	if d.Rooms, err = chooseRooms(rng, t.Rooms, d.Problem, c.RoomLoad); err != nil {
		return nil, err
	}
	for _, r := range d.Rooms {
		d.Problem.Rooms = append(d.Problem.Rooms, solver.Room{ID: r.Code, Type: r.Type, Capacity: r.Capacity})
	}
	return d, nil
}

func teacherCode(n int) string { return fmt.Sprintf("T-%03d", n) }

// inventTeacher blocks one day for every third teacher with a moderate load and
// adds two preferences. None of this comes from the real timetable.
func inventTeacher(rng *rand.Rand, n, load int, g solver.Grid) solver.Teacher {
	t := solver.Teacher{ID: teacherCode(n), Unavailable: []solver.Slot{}, Preferences: []solver.Preference{}}
	blocked := -1
	if rng.IntN(3) == 0 && load <= g.Days*g.PairsPerDay/3 {
		blocked = rng.IntN(g.Days)
		for pair := range g.PairsPerDay {
			t.Unavailable = append(t.Unavailable, solver.Slot{blocked, pair})
		}
	}
	for i, slot := range rng.Perm(g.Days * g.PairsPerDay) {
		if day := slot / g.PairsPerDay; day != blocked {
			t.Preferences = append(t.Preferences, solver.Preference{
				Slot: solver.Slot{day, slot % g.PairsPerDay}, Weight: 1 + rng.IntN(3), Avoid: i%2 == 1,
			})
		}
		if len(t.Preferences) == 2 {
			break
		}
	}
	return t
}

// chooseRooms adds rooms from the largest streams down, so that for every size
// the rooms that are big enough stay below the target load.
func chooseRooms(rng *rand.Rand, all []Room, p solver.Problem, load int) ([]Room, error) {
	type demand struct{ size, pairs int }
	demands := make(map[string][]demand)
	for _, s := range p.Streams {
		for _, x := range s.Sessions {
			demands[x.RoomType] = append(demands[x.RoomType], demand{s.Size, x.DurationPairs * x.PerWeek})
		}
	}
	perRoom := float64(p.Grid.Days*p.Grid.PairsPerDay) * float64(load) / 100
	var chosen []Room
	for _, kind := range slices.Sorted(maps.Keys(demands)) {
		var free []Room
		for _, i := range rng.Perm(len(all)) {
			if all[i].Type == kind {
				free = append(free, all[i])
			}
		}
		slices.SortStableFunc(free, func(a, b Room) int { return a.Capacity - b.Capacity })
		slices.SortStableFunc(demands[kind], func(a, b demand) int { return b.size - a.size })
		pairs, count := 0, 0
		for _, x := range demands[kind] {
			pairs += x.pairs
			for float64(pairs) > float64(count)*perRoom {
				i := slices.IndexFunc(free, func(r Room) bool { return r.Capacity >= x.size })
				if i < 0 {
					// Every suitable room is taken: accept a higher load,
					// unless even all the time of the rooms is not enough.
					if pairs > count*p.Grid.Days*p.Grid.PairsPerDay {
						return nil, fmt.Errorf("not enough %s rooms for %d people", kind, x.size)
					}
					break
				}
				chosen = append(chosen, free[i])
				free = slices.Delete(free, i, i+1)
				count++
			}
		}
	}
	slices.SortFunc(chosen, func(a, b Room) int { return strings.Compare(a.Code, b.Code) })
	return chosen, nil
}
