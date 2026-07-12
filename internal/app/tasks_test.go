package app

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/shamil/test-task-mkk-basis-task-management/internal/domain"
)

func TestTaskHelpers(t *testing.T) {
	from, args := buildTaskFilter(1, 2, domain.StatusDone, 3, true)
	if len(args) != 4 {
		t.Fatalf("args=%v", args)
	}
	if want := "tk.team_id = ?"; !contains(from, want) {
		t.Fatalf("filter %q does not contain %q", from, want)
	}

	if key := tasksCacheKey(2, "", 0, false, 1, 20); key != "tasks:team:2:status:all:assignee:all:page:1:limit:20" {
		t.Fatalf("cache key=%s", key)
	}
	if key := tasksCacheKey(2, domain.StatusTodo, 3, true, 2, 10); key != "tasks:team:2:status:todo:assignee:3:page:2:limit:10" {
		t.Fatalf("filtered cache key=%s", key)
	}

	taskID, tail, ok := parseTaskPath("/api/v1/tasks/12/history")
	if !ok || taskID != 12 || tail != "history" {
		t.Fatalf("bad task path: %d %q %v", taskID, tail, ok)
	}
	if _, _, ok := parseTaskPath("/api/v1/tasks/bad"); ok {
		t.Fatal("bad path must fail")
	}
	if _, _, ok := parseTaskPath("/wrong/12"); ok {
		t.Fatal("wrong prefix must fail")
	}
	if _, ok := parseNestedID("/wrong/12/invite", "/api/v1/teams/", "invite"); ok {
		t.Fatal("wrong nested path must fail")
	}
	if id, ok := parseNestedID("/api/v1/teams/12/invite", "/api/v1/teams/", "invite"); !ok || id != 12 {
		t.Fatalf("nested id=%d ok=%v", id, ok)
	}
	if _, ok := parseNestedID("/api/v1/teams/bad/invite", "/api/v1/teams/", "invite"); ok {
		t.Fatal("invalid nested id must fail")
	}
	if _, _, ok := parseTaskPath("/api/v1/tasks/1/history/extra"); ok {
		t.Fatal("long task path must fail")
	}

	if got := parsePositiveInt("bad", 7); got != 7 {
		t.Fatalf("positive fallback=%d", got)
	}
	if got := parsePositiveInt("9", 7); got != 9 {
		t.Fatalf("positive parsed=%d", got)
	}
	if got := parsePositiveInt("0", 7); got != 7 {
		t.Fatalf("zero fallback=%d", got)
	}

	value, present, err := parseOptionalPositiveInt64("5", "team_id")
	if err != nil || !present || value != 5 {
		t.Fatalf("positive int: %d %v %v", value, present, err)
	}
	if _, _, err := parseOptionalPositiveInt64("0", "team_id"); err == nil {
		t.Fatal("zero must fail")
	}
	if _, present, err := parseOptionalPositiveInt64("", "team_id"); err != nil || present {
		t.Fatalf("empty optional: %v %v", present, err)
	}
}

func TestOptionalInt64(t *testing.T) {
	var value optionalInt64
	if err := json.Unmarshal([]byte("7"), &value); err != nil || !value.Set || value.Value == nil || *value.Value != 7 {
		t.Fatalf("value=%+v err=%v", value, err)
	}
	if err := json.Unmarshal([]byte("null"), &value); err != nil || !value.Set || value.Value != nil {
		t.Fatalf("null=%+v err=%v", value, err)
	}
	for _, input := range []string{"0", "-1", `"bad"`} {
		if err := json.Unmarshal([]byte(input), &value); err == nil {
			t.Fatalf("input %s must fail", input)
		}
	}
}

func TestNullHelpers(t *testing.T) {
	id := int64(3)
	if nullableIntArg(nil) != nil || nullableIntArg(&id) != id {
		t.Fatal("nullableIntArg mismatch")
	}
	now := time.Now()
	if nullableTimeArg(nil) != nil || nullableTimeArg(&now) != now {
		t.Fatal("nullableTimeArg mismatch")
	}
	if nullIntPtr(sql.NullInt64{}) != nil {
		t.Fatal("invalid null int must be nil")
	}
	if got := nullIntPtr(sql.NullInt64{Int64: 9, Valid: true}); got == nil || *got != 9 {
		t.Fatalf("null int=%v", got)
	}
	if nullTimePtr(sql.NullTime{}) != nil || nullStringPtr(sql.NullString{}) != nil {
		t.Fatal("invalid nullable values must be nil")
	}
	if got := nullTimePtr(sql.NullTime{Time: now, Valid: true}); got == nil || !got.Equal(now) {
		t.Fatalf("null time=%v", got)
	}
	if got := nullStringPtr(sql.NullString{String: "value", Valid: true}); got == nil || *got != "value" {
		t.Fatalf("null string=%v", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
