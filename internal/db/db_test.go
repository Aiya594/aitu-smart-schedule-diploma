package db_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/db"
	"github.com/Aiya594/aitu-smart-schedule-diploma/internal/dbtest"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestQueries(t *testing.T) {
	pool := dbtest.New(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO programs (code, name) VALUES ('SE', 'Software Engineering');
		INSERT INTO buildings (code, name) VALUES ('C1', 'Block C1');
		INSERT INTO floors (building_id, number) VALUES (1, 1), (1, 2);`)
	if err != nil {
		t.Fatal(err)
	}
	q := db.New(pool)
	t.Run("rooms", func(t *testing.T) { testRooms(t, q) })
	t.Run("groups", func(t *testing.T) { testGroups(t, q) })
}

func testRooms(t *testing.T, q *db.Queries) {
	ctx := t.Context()
	svg := "room-101"
	a := must(q.CreateRoom(ctx, db.CreateRoomParams{
		FloorID: 1, Code: "C1.1.101", Type: "computer", Capacity: 30,
		Features: []string{"projector"}, Bookable: true, SvgElementID: &svg,
	}))
	// Features and SvgElementID are optional.
	b := must(q.CreateRoom(ctx, db.CreateRoomParams{FloorID: 1, Code: "C1.1.102", Type: "lecture", Capacity: 90}))
	want := db.Room{ID: b.ID, FloorID: 1, Code: "C1.1.102", Type: "lecture", Capacity: 90, Features: []string{}, Active: true}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("created room: got %+v, want %+v", b, want)
	}
	if got := must(q.GetRoom(ctx, a.ID)); !reflect.DeepEqual(got, a) || *got.SvgElementID != svg {
		t.Errorf("read room: got %+v, want %+v", got, a)
	}

	a = must(q.UpdateRoom(ctx, db.UpdateRoomParams{
		ID: a.ID, FloorID: 2, Code: "C1.2.201", Type: "laboratory", Capacity: 20, Features: []string{"sink"},
	}))
	want = db.Room{ID: a.ID, FloorID: 2, Code: "C1.2.201", Type: "laboratory", Capacity: 20, Features: []string{"sink"}, Active: true}
	if !reflect.DeepEqual(a, want) {
		t.Errorf("updated room: got %+v, want %+v", a, want)
	}

	if n := must(q.DeactivateRoom(ctx, b.ID)); n != 1 {
		t.Errorf("deactivated %d rooms, want 1", n)
	}
	for _, c := range []struct {
		name string
		arg  db.ListRoomsParams
		want []string
	}{
		{"active only", db.ListRoomsParams{PageLimit: 10}, []string{"C1.2.201"}},
		{"with inactive", db.ListRoomsParams{IncludeInactive: true, PageLimit: 10}, []string{"C1.1.102", "C1.2.201"}},
		{"second page", db.ListRoomsParams{IncludeInactive: true, PageLimit: 1, PageOffset: 1}, []string{"C1.2.201"}},
		{"search ignores case", db.ListRoomsParams{Search: "c1.2", PageLimit: 10}, []string{"C1.2.201"}},
		{"wildcards are plain text", db.ListRoomsParams{Search: "%", PageLimit: 10}, []string{}},
	} {
		got := []string{}
		for _, r := range must(q.ListRooms(ctx, c.arg)) {
			got = append(got, r.Code)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	if _, err := q.GetRoom(ctx, 999); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("read missing room: got %v, want ErrNoRows", err)
	}
	if _, err := q.UpdateRoom(ctx, db.UpdateRoomParams{ID: 999, FloorID: 1, Code: "X", Type: "other", Capacity: 1}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("update missing room: got %v, want ErrNoRows", err)
	}
	if n := must(q.DeactivateRoom(ctx, 999)); n != 0 {
		t.Errorf("deactivated %d missing rooms, want 0", n)
	}
}

func testGroups(t *testing.T, q *db.Queries) {
	ctx := t.Context()
	a := must(q.CreateGroup(ctx, db.CreateGroupParams{ProgramID: 1, Code: "SE-2501", YearOfStudy: 1}))
	b := must(q.CreateGroup(ctx, db.CreateGroupParams{ProgramID: 1, Code: "SE-2502", YearOfStudy: 1}))
	a = must(q.UpdateGroup(ctx, db.UpdateGroupParams{ID: a.ID, ProgramID: 1, Code: "SE-2401", YearOfStudy: 2}))
	if want := (db.Group{ID: a.ID, ProgramID: 1, Code: "SE-2401", YearOfStudy: 2, Active: true}); a != want {
		t.Errorf("updated group: got %+v, want %+v", a, want)
	}
	if n := must(q.DeactivateGroup(ctx, b.ID)); n != 1 {
		t.Errorf("deactivated %d groups, want 1", n)
	}
	if got := must(q.GetGroup(ctx, b.ID)); got.Active || got.Code != "SE-2502" {
		t.Errorf("deactivated group: got %+v", got)
	}
	for _, c := range []struct {
		name string
		arg  db.ListGroupsParams
		want []db.Group
	}{
		{"active only", db.ListGroupsParams{PageLimit: 10}, []db.Group{a}},
		{"search with inactive", db.ListGroupsParams{Search: "se-25", IncludeInactive: true, PageLimit: 10},
			[]db.Group{{ID: b.ID, ProgramID: 1, Code: "SE-2502", YearOfStudy: 1}}},
		{"second page", db.ListGroupsParams{IncludeInactive: true, PageLimit: 1, PageOffset: 1},
			[]db.Group{{ID: b.ID, ProgramID: 1, Code: "SE-2502", YearOfStudy: 1}}},
	} {
		if got := must(q.ListGroups(ctx, c.arg)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if n := must(q.DeactivateGroup(ctx, 999)); n != 0 {
		t.Errorf("deactivated %d missing groups, want 0", n)
	}
}
