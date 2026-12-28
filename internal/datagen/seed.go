package datagen

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrNotEmpty protects existing data from an accidental second seeding.
var ErrNotEmpty = errors.New("the database already has data, use -reset to delete it")

// noLogin is not a valid argon2id hash, so nobody can sign in with it. Real
// demo passwords come with the sign-in task (SS-47).
const noLogin = "!"

// Summary returns the size of the data set in one line. Online classes do not
// count towards the room load.
func (d *Dataset) Summary() string {
	pairs, sessions, students, rooms := 0, 0, 0, 0
	for _, s := range d.Problem.Streams {
		for _, x := range s.Sessions {
			sessions += x.PerWeek
			if x.RoomType != "other" {
				pairs += x.PerWeek * x.DurationPairs
			}
		}
	}
	for _, g := range d.Groups {
		students += g.Size
	}
	for _, r := range d.Rooms {
		if r.Type != "other" {
			rooms++
		}
	}
	load := 100 * pairs / max(1, rooms*d.Problem.Grid.Days*d.Problem.Grid.PairsPerDay)
	return fmt.Sprintf("%d streams, %d sessions a week, %d courses, %d groups, %d students, %d teachers, %d rooms and %d online, room load %d%%",
		len(d.Problem.Streams), sessions, len(d.Problem.Courses), len(d.Groups), students, len(d.Problem.Teachers), rooms, len(d.Rooms)-rooms, load)
}

// Seed writes the data set in one transaction.
func Seed(ctx context.Context, conn *pgx.Conn, d *Dataset, reset bool) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if reset {
		// CASCADE also empties everything that refers to these tables.
		if _, err := tx.Exec(ctx, `TRUNCATE users, teachers, programs, courses, buildings, terms RESTART IDENTITY CASCADE`); err != nil {
			return err
		}
	}
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM users) OR EXISTS (SELECT FROM teachers) OR EXISTS (SELECT FROM programs)
		OR EXISTS (SELECT FROM courses) OR EXISTS (SELECT FROM buildings) OR EXISTS (SELECT FROM terms)`).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrNotEmpty
	}

	b := &pgx.Batch{}
	seedCatalog(b, d)
	seedTerm(b, d)
	seedStreams(b, d)
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func seedCatalog(b *pgx.Batch, d *Dataset) {
	const user = `INSERT INTO users (email, full_name, password_hash, role) VALUES ($1, $2, $3, $4)`
	b.Queue(user, "admin@example.test", "Admin", noLogin, "admin")
	for _, t := range d.Problem.Teachers {
		email := strings.ToLower(t.ID) + "@example.test"
		name := "Teacher " + strings.TrimLeft(strings.TrimPrefix(t.ID, "T-"), "0")
		b.Queue(user, email, name, noLogin, "teacher")
		b.Queue(`INSERT INTO teachers (code, full_name, user_id) SELECT $1, $2, id FROM users WHERE email = $3`, t.ID, name, email)
	}
	n := 0
	for _, g := range d.Groups {
		b.Queue(`INSERT INTO programs (code, name) VALUES ($1, $1) ON CONFLICT (code) DO NOTHING`, g.Program)
		b.Queue(`INSERT INTO groups (program_id, code, year_of_study) SELECT id, $1, 2 FROM programs WHERE code = $2`, g.Code, g.Program)
		for range g.Size {
			n++
			email := fmt.Sprintf("student%d@example.test", n)
			b.Queue(user, email, fmt.Sprintf("Student %d", n), noLogin, "student")
			b.Queue(`INSERT INTO students (user_id, group_id) SELECT u.id, g.id FROM users u, groups g WHERE u.email = $1 AND g.code = $2`, email, g.Code)
		}
	}
	for _, c := range d.Problem.Courses {
		b.Queue(`INSERT INTO courses (code, name) VALUES ($1, $2)`, c.ID, c.Name)
	}
	for _, r := range d.Rooms {
		b.Queue(`INSERT INTO buildings (code, name) VALUES ($1, $1) ON CONFLICT (code) DO NOTHING`, r.Building)
		b.Queue(`INSERT INTO floors (building_id, number) SELECT id, $1 FROM buildings WHERE code = $2 ON CONFLICT DO NOTHING`, r.Floor, r.Building)
		b.Queue(`INSERT INTO rooms (floor_id, code, type, capacity, features, bookable)
			SELECT f.id, $1, $2, $3, $4, $5 FROM floors f JOIN buildings b ON b.id = f.building_id WHERE b.code = $6 AND f.number = $7`,
			r.Code, r.Type, r.Capacity, r.Features, r.Building != "ONLINE", r.Building, r.Floor)
	}
}

func seedTerm(b *pgx.Batch, d *Dataset) {
	w := d.Problem.Weights
	// Invented dates: ten weeks from Monday, 29 March 2027.
	b.Queue(`INSERT INTO terms (code, name, starts_on, ends_on, w1, w2, w3, w4, w5)
		VALUES ('DEMO', 'Demo term', '2027-03-29', '2027-06-05', $1, $2, $3, $4, $5)`, w.W1, w.W2, w.W3, w.W4, w.W5)
	b.Queue(`INSERT INTO term_holidays (term_id, day, name)
		SELECT id, h.day, h.name FROM terms, (VALUES (date '2027-05-01', 'Unity Day'), (date '2027-05-07', 'Defender of the Fatherland Day')) h (day, name)`)
	for day := range d.Problem.Grid.Days {
		for pair, s := range d.Slots {
			b.Queue(`INSERT INTO time_slots (term_id, day, pair, starts_at, ends_at) SELECT id, $1, $2, $3::text::time, $4::text::time FROM terms`, day, pair, s[0], s[1])
		}
	}
	const constraint = `INSERT INTO teacher_constraints (teacher_id, term_id, day, pair, kind, weight)
		SELECT t.id, terms.id, $2, $3, $4, $5 FROM teachers t, terms WHERE t.code = $1`
	for _, t := range d.Problem.Teachers {
		for _, s := range t.Unavailable {
			b.Queue(constraint, t.ID, s[0], s[1], "unavailable", nil)
		}
		for _, p := range t.Preferences {
			kind := "prefer"
			if p.Avoid {
				kind = "avoid"
			}
			b.Queue(constraint, t.ID, p.Slot[0], p.Slot[1], kind, p.Weight)
		}
	}
	for _, g := range d.Groups {
		b.Queue(`INSERT INTO curriculum (term_id, group_id, course_id)
			SELECT terms.id, g.id, c.id FROM terms, groups g, courses c WHERE g.code = $1 AND c.code = ANY ($2)`, g.Code, g.Courses)
	}
}

func seedStreams(b *pgx.Batch, d *Dataset) {
	for _, s := range d.Problem.Streams {
		b.Queue(`INSERT INTO streams (term_id, course_id, teacher_id, code, capacity)
			SELECT terms.id, c.id, t.id, $1, $2 FROM terms, courses c, teachers t WHERE c.code = $3 AND t.code = $4`,
			s.ID, s.Size, s.CourseID, s.TeacherID)
		b.Queue(`INSERT INTO stream_groups (stream_id, group_id) SELECT s.id, g.id FROM streams s, groups g WHERE s.code = $1 AND g.code = ANY ($2)`,
			s.ID, s.Cohorts)
		for _, x := range s.Sessions {
			b.Queue(`INSERT INTO sessions (stream_id, term_id, teacher_id, type, room_type, duration_pairs, per_week)
				SELECT id, term_id, teacher_id, $2, $3, $4, $5 FROM streams WHERE code = $1`,
				s.ID, x.Type, x.RoomType, x.DurationPairs, x.PerWeek)
		}
	}
}
