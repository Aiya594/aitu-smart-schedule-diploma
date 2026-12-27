package migrations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
	checkViolation      = "23514"
	exclusionViolation  = "23P01"
)

// Two teachers, two rooms, a grid of 1 day x 4 pairs and one draft version.
// Session 1 (teacher 1) and session 2 (teacher 2) are two-pair labs; session 3
// (teacher 1) takes one pair. Streams 1 and 2 belong to the same course.
const fixture = `
INSERT INTO users (email, full_name, password_hash, role) VALUES ('student@example.test', 'Student', 'x', 'student');
INSERT INTO teachers (code, full_name) VALUES ('T1', 'Teacher 1'), ('T2', 'Teacher 2');
INSERT INTO programs (code, name) VALUES ('SE', 'Software Engineering');
INSERT INTO groups (program_id, code, year_of_study) VALUES (1, 'SE-2301', 2);
INSERT INTO students (user_id, group_id) VALUES (1, 1);
INSERT INTO courses (code, name) VALUES ('DB', 'Databases'), ('WEB', 'Web');
INSERT INTO buildings (code, name) VALUES ('C1', 'Block C1');
INSERT INTO floors (building_id, number) VALUES (1, 2);
INSERT INTO rooms (floor_id, code, type, capacity) VALUES (1, 'C1.2.1', 'computer', 30), (1, 'C1.2.2', 'computer', 30);
INSERT INTO terms (code, name, starts_on, ends_on) VALUES ('T', 'Term', '2027-01-18', '2027-05-02');
INSERT INTO time_slots (term_id, day, pair, starts_at, ends_at) VALUES
	(1, 0, 0, '08:00', '09:30'), (1, 0, 1, '09:40', '11:10'), (1, 0, 2, '11:20', '12:50'), (1, 0, 3, '13:00', '14:30');
INSERT INTO streams (term_id, course_id, teacher_id, code, capacity) VALUES
	(1, 1, 1, 'DB-01', 1), (1, 1, 2, 'DB-02', 30), (1, 2, 1, 'WEB-01', 30);
INSERT INTO sessions (stream_id, term_id, teacher_id, type, room_type, duration_pairs) VALUES
	(1, 1, 1, 'lab', 'computer', 2), (2, 1, 2, 'lab', 'computer', 2), (3, 1, 1, 'lab', 'computer', 1);
INSERT INTO schedule_versions (term_id) VALUES (1), (1);
`

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("CI") == "" {
		// Without Docker these tests are skipped locally, but never in CI.
		testcontainers.SkipIfProviderIsNotHealthy(t)
	}
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newProvider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, FS)
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func TestMigrationsApplyAndRollBack(t *testing.T) {
	db := openDB(t)
	provider := newProvider(t, db)
	ctx := context.Background()

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	var left int
	err := db.QueryRow(`SELECT count(*) FROM pg_tables
		WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`).Scan(&left)
	if err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d tables left after rollback", left)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
}

// Each case runs setup and then stmt as raw SQL, bypassing the application.
// An empty code means that stmt must succeed.
func TestNFR_COR_02_DatabaseConstraints(t *testing.T) {
	db := openDB(t)
	if _, err := newProvider(t, db).Up(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fixture); err != nil {
		t.Fatalf("fixture: %v", err)
	}

	const assign = `INSERT INTO assignments
		(version_id, term_id, session_id, teacher_id, room_id, day, pair, duration_pairs) VALUES `
	const occupy = `INSERT INTO room_occupation (room_id, source, during) VALUES `
	const enroll = `INSERT INTO enrollments (student_id, term_id, course_id, stream_id) VALUES `

	tests := []struct {
		name, setup, stmt, code, constraint string
	}{
		{"booking overlaps booking",
			occupy + `(1, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)')`,
			occupy + `(1, 'booking', '[2027-02-15 15:00+05, 2027-02-15 17:00+05)')`,
			exclusionViolation, "room_occupation_no_overlap"},
		{"booking overlaps lesson",
			assign + `(1, 1, 3, 1, 1, 0, 0, 1);
			INSERT INTO room_occupation (room_id, source, during, assignment_id)
			SELECT 1, 'lesson', '[2027-02-15 08:00+05, 2027-02-15 09:30+05)', id FROM assignments`,
			occupy + `(1, 'booking', '[2027-02-15 09:00+05, 2027-02-15 10:00+05)')`,
			exclusionViolation, "room_occupation_no_overlap"},
		{"back-to-back bookings are allowed",
			occupy + `(1, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)')`,
			occupy + `(1, 'booking', '[2027-02-15 16:00+05, 2027-02-15 17:00+05)')`,
			"", ""},
		{"same time in another room is allowed",
			occupy + `(1, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)')`,
			occupy + `(2, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)')`,
			"", ""},
		{"cancelled booking frees the room",
			occupy + `(1, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)');
			UPDATE room_occupation SET status = 'cancelled'`,
			occupy + `(1, 'booking', '[2027-02-15 14:00+05, 2027-02-15 16:00+05)')`,
			"", ""},
		{"booking without an end",
			"", occupy + `(1, 'booking', '[2027-02-15 14:00+05,)')`,
			checkViolation, "room_occupation_during_check"},

		{"H1 room overlap on the second pair",
			assign + `(1, 1, 1, 1, 1, 0, 0, 2)`,
			assign + `(1, 1, 2, 2, 1, 0, 1, 2)`,
			exclusionViolation, "assignments_room_overlap"},
		{"H2 teacher overlap on the second pair",
			assign + `(1, 1, 1, 1, 1, 0, 0, 2)`,
			assign + `(1, 1, 3, 1, 2, 0, 1, 1)`,
			exclusionViolation, "assignments_teacher_overlap"},
		{"next pair is allowed",
			assign + `(1, 1, 1, 1, 1, 0, 0, 2)`,
			assign + `(1, 1, 3, 1, 1, 0, 2, 1)`,
			"", ""},
		{"same slot in another version is allowed",
			assign + `(1, 1, 1, 1, 1, 0, 0, 2)`,
			assign + `(2, 1, 1, 1, 1, 0, 0, 2)`,
			"", ""},
		{"session does not fit in the day",
			"", assign + `(1, 1, 1, 1, 1, 0, 3, 2)`,
			foreignKeyViolation, "assignments_fits_in_day"},
		{"assignment with a wrong teacher",
			"", assign + `(1, 1, 1, 2, 1, 0, 0, 2)`,
			foreignKeyViolation, ""},
		{"assignment with a wrong duration",
			"", assign + `(1, 1, 1, 1, 1, 0, 0, 1)`,
			foreignKeyViolation, ""},

		{"enrolled above capacity",
			`UPDATE streams SET enrolled = 1 WHERE id = 1`,
			`UPDATE streams SET enrolled = 2 WHERE id = 1`,
			checkViolation, "streams_enrolled_within_capacity"},
		{"two streams of one course",
			enroll + `(1, 1, 1, 1)`, enroll + `(1, 1, 1, 2)`,
			uniqueViolation, "enrollments_pkey"},
		{"streams of two courses are allowed",
			enroll + `(1, 1, 1, 1)`, enroll + `(1, 1, 2, 3)`,
			"", ""},
		{"enrollment with a wrong course",
			"", enroll + `(1, 1, 2, 1)`,
			foreignKeyViolation, ""},

		{"second active run in a term",
			`INSERT INTO generation_runs (term_id) VALUES (1)`,
			`INSERT INTO generation_runs (term_id) VALUES (1)`,
			uniqueViolation, "generation_runs_one_active_per_term"},
		{"preference without a weight",
			"", `INSERT INTO teacher_constraints (teacher_id, term_id, day, pair, kind) VALUES (1, 1, 0, 0, 'prefer')`,
			checkViolation, "teacher_constraints_weight_check"},
		{"enrollment window without an end",
			"", `UPDATE terms SET enrollment_opens_at = now()`,
			checkViolation, "terms_enrollment_window_check"},
		{"deleting a room in use",
			assign + `(1, 1, 1, 1, 1, 0, 0, 2)`,
			`DELETE FROM rooms WHERE id = 1`,
			foreignKeyViolation, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if tt.setup != "" {
				if _, err := tx.Exec(tt.setup); err != nil {
					t.Fatalf("setup: %v", err)
				}
			}
			_, err = tx.Exec(tt.stmt)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("got %v, want SQLSTATE %s", err, tt.code)
			}
			if pgErr.Code != tt.code || (tt.constraint != "" && pgErr.ConstraintName != tt.constraint) {
				t.Errorf("got %s on %q, want %s on %q", pgErr.Code, pgErr.ConstraintName, tt.code, tt.constraint)
			}
		})
	}
}
