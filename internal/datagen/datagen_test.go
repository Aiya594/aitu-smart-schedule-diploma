package datagen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/solver"
	"github.com/Aiya594/aitu-smart-schedule-diploma/migrations"
)

func generate(t *testing.T, c Config) *Dataset {
	t.Helper()
	d, err := Generate(c)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGenerateIsReproducible(t *testing.T) {
	c := Config{Streams: 100, RoomLoad: 60, Seed: 7}
	a := generate(t, c)
	if !reflect.DeepEqual(a, generate(t, c)) {
		t.Fatal("the same seed gave different data")
	}
	c.Seed = 8
	if reflect.DeepEqual(a, generate(t, c)) {
		t.Fatal("another seed gave the same data")
	}
}

func TestGenerateSizes(t *testing.T) {
	for _, n := range []int{1, 50, 100, 200, 400, 787} {
		for _, load := range []int{35, 60, 80, 90} {
			d, err := Generate(Config{Streams: n, RoomLoad: load, Seed: 1})
			if err != nil {
				t.Errorf("%d streams, load %d: %v", n, load, err)
				continue
			}
			m, err := solver.BuildModel(d.Problem)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Precheck(d.Problem); len(d.Problem.Streams) != n || len(got) != 0 {
				t.Errorf("%d streams, load %d: got %d streams, prechecks %v", n, load, len(d.Problem.Streams), got)
			}
		}
	}
	for _, c := range []Config{{0, 35, 1}, {788, 35, 1}, {50, 0, 1}, {50, 101, 1}} {
		if _, err := Generate(c); err == nil {
			t.Errorf("%+v: expected an error", c)
		}
	}
}

func TestGeneratedProblemIsSolvable(t *testing.T) {
	d := generate(t, Config{Streams: 50, RoomLoad: 35, Seed: 1})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, report, err := solver.Constructor{Seed: 1}.Solve(ctx, d.Problem)
	if err != nil || s == nil {
		t.Fatalf("no timetable: %v, report %+v", err, report)
	}
	if v := solver.Validate(d.Problem, *s).Violations; len(v) != 0 {
		t.Fatal(v)
	}
}

// The template must hold teachers as numbers only, never as names.
func TestTemplateHasNoTeacherNames(t *testing.T) {
	var raw struct {
		Streams []struct {
			Teacher json.RawMessage `json:"teacher"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(templateJSON, &raw); err != nil {
		t.Fatal(err)
	}
	number := regexp.MustCompile(`^\d+$`)
	for _, s := range raw.Streams {
		if !number.Match(s.Teacher) {
			t.Fatalf("teacher is not a number: %s", s.Teacher)
		}
	}
}

func TestSeed(t *testing.T) {
	if os.Getenv("CI") == "" {
		testcontainers.SkipIfProviderIsNotHealthy(t)
	}
	ctx := t.Context()
	container, err := postgres.Run(ctx, "postgres:18-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	db := stdlib.OpenDB(*conn.Config())
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}

	d := generate(t, Config{Streams: 100, RoomLoad: 35, Seed: 1})
	if err := Seed(ctx, conn, d, false); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, conn, d, false); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("second seeding: got %v, want ErrNotEmpty", err)
	}
	if err := Seed(ctx, conn, d, true); err != nil {
		t.Fatalf("reset: %v", err)
	}

	p := d.Problem
	want := map[string]int{
		"teachers": len(p.Teachers), "courses": len(p.Courses), "streams": len(p.Streams),
		"rooms": len(p.Rooms), "groups": len(d.Groups), "terms": 1, "time_slots": p.Grid.Days * p.Grid.PairsPerDay,
	}
	for _, s := range p.Streams {
		want["sessions"] += len(s.Sessions)
		want["stream_groups"] += len(s.Cohorts)
	}
	for _, x := range p.Teachers {
		want["teacher_constraints"] += len(x.Unavailable) + len(x.Preferences)
	}
	for _, g := range d.Groups {
		want["students"] += g.Size
		want["curriculum"] += len(g.Courses)
	}
	want["users"] = 1 + want["teachers"] + want["students"]
	for table, n := range want {
		var got int
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != n {
			t.Errorf("%s: got %d rows, want %d", table, got, n)
		}
	}
}

// testdata/synthetic holds the output of cmd/datagen for seed 1. After a change
// of the generator, create the files again with the commands from README there.
func TestStoredDataSets(t *testing.T) {
	for _, c := range []Config{{100, 35, 1}, {50, 60, 1}, {50, 80, 1}, {50, 90, 1}, {100, 60, 1}, {100, 80, 1}, {100, 90, 1}, {200, 60, 1}, {200, 80, 1}, {200, 90, 1}} {
		name := fmt.Sprintf("streams-%03d-load-%d.json", c.Streams, c.RoomLoad)
		data, err := os.ReadFile("../../testdata/synthetic/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var p solver.Problem
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(p, generate(t, c).Problem) {
			t.Errorf("%s is out of date", name)
		}
	}
}
