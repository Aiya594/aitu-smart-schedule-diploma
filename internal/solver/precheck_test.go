package solver

import (
	"encoding/json"
	"os"
	"testing"
)

func readPrecheckProblem(t *testing.T, name string) Problem {
	t.Helper()
	data, err := os.ReadFile("../../testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var p Problem
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func runPrechecks(t *testing.T, p Problem) []PrecheckError {
	t.Helper()
	m, err := BuildModel(p)
	if err != nil {
		t.Fatal(err)
	}
	return m.Precheck(p)
}

func TestPrecheckFixtures(t *testing.T) {
	for _, tc := range []struct{ file, code, ref string }{
		{"empty_domain", "EMPTY_DOMAIN", "session:A-lab"},
		{"teacher_overload", "TEACHER_OVERLOAD", "teacher:TA"},
		{"room_type_shortage", "ROOM_TYPE_SHORTAGE", "room_type:lab"},
		{"cohort_week_overflow", "COHORT_WEEK_OVERFLOW", "cohort:G"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			p := readPrecheckProblem(t, "prechecks/"+tc.file)
			got := runPrechecks(t, p)
			if len(got) != 1 || got[0].Code != tc.code || got[0].Ref != tc.ref || got[0].Text == "" {
				t.Fatalf("want only %s for %s, got %+v", tc.code, tc.ref, got)
			}
		})
	}
}

func TestPrecheckValid(t *testing.T) {
	p := readPrecheckProblem(t, "problem")
	if got := runPrechecks(t, p); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestPrecheckExactCapacity(t *testing.T) {
	p := readPrecheckProblem(t, "prechecks/teacher_overload")
	p.Teachers[0].Unavailable = append(p.Teachers[0].Unavailable, Slot{0, 2})
	p.Streams[0].Sessions[0].PerWeek = 2
	if got := runPrechecks(t, p); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestPrecheckCohortAlternatives(t *testing.T) {
	p := readPrecheckProblem(t, "prechecks/cohort_week_overflow")
	p.Courses[1].MandatoryFor = nil
	if got := runPrechecks(t, p); len(got) != 0 {
		t.Fatal(got)
	}
	p.Courses[1].MandatoryFor = []string{"G"}
	p.Streams[1].CourseID = "A"
	if got := runPrechecks(t, p); len(got) != 0 {
		t.Fatal(got)
	}
}
