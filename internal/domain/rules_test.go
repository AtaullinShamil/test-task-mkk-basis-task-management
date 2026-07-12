package domain

import (
	"errors"
	"testing"
	"time"
)

func TestRolesAndStatuses(t *testing.T) {
	if !CanManageTeam(RoleOwner) || !CanManageTeam(RoleAdmin) || CanManageTeam(RoleMember) {
		t.Fatal("team management rules are wrong")
	}
	if !ValidInviteRole(RoleAdmin) || !ValidInviteRole(RoleMember) || ValidInviteRole(RoleOwner) {
		t.Fatal("invite role rules are wrong")
	}
	for _, status := range []string{StatusTodo, StatusInProgress, StatusDone} {
		if !ValidStatus(status) {
			t.Fatalf("status %q must be valid", status)
		}
	}
	if ValidStatus("closed") {
		t.Fatal("unknown status must be invalid")
	}
}

func TestCanUpdateTask(t *testing.T) {
	assignee := int64(3)
	task := Task{CreatedBy: 2, AssigneeID: &assignee}
	if !CanUpdateTask(RoleAdmin, task, 9) || !CanUpdateTask(RoleMember, task, 2) || !CanUpdateTask(RoleMember, task, 3) {
		t.Fatal("admin, creator and assignee must update")
	}
	if CanUpdateTask(RoleMember, task, 4) {
		t.Fatal("unrelated member must not update")
	}
}

func TestApplyTaskUpdate(t *testing.T) {
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, time.FixedZone("test", 3*60*60))
	oldAssignee := int64(2)
	title := "  New title  "
	description := "new description"
	status := StatusDone
	task := Task{Title: "Old", Description: "old description", Status: StatusTodo, AssigneeID: &oldAssignee}

	updated, changes, err := ApplyTaskUpdate(task, TaskUpdate{
		Title: &title, Description: &description, Status: &status, AssigneeSet: true,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "New title" || updated.Description != description || updated.Status != StatusDone {
		t.Fatalf("updated task=%+v", updated)
	}
	if updated.AssigneeID != nil || updated.CompletedAt == nil || !updated.CompletedAt.Equal(now.UTC()) {
		t.Fatalf("assignee/completed_at=%+v", updated)
	}
	if len(changes) != 4 || changes[3].Field != "assignee_id" || changes[3].NewValue != nil {
		t.Fatalf("changes=%+v", changes)
	}
}

func TestApplyTaskUpdateValidationAndNoop(t *testing.T) {
	task := Task{Title: "Task", Description: "description", Status: StatusDone}
	empty := "  "
	if _, _, err := ApplyTaskUpdate(task, TaskUpdate{Title: &empty}, time.Now()); !errors.Is(err, ErrTitleRequired) {
		t.Fatalf("title error=%v", err)
	}
	invalid := "closed"
	if _, _, err := ApplyTaskUpdate(task, TaskUpdate{Status: &invalid}, time.Now()); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("status error=%v", err)
	}

	title := task.Title
	description := task.Description
	status := task.Status
	updated, changes, err := ApplyTaskUpdate(task, TaskUpdate{Title: &title, Description: &description, Status: &status}, time.Now())
	if err != nil || len(changes) != 0 || updated.Title != task.Title {
		t.Fatalf("noop: updated=%+v changes=%+v err=%v", updated, changes, err)
	}
}

func TestApplyTaskUpdateReopensAndAssigns(t *testing.T) {
	completed := time.Now()
	assignee := int64(7)
	status := StatusInProgress
	task := Task{Title: "Task", Status: StatusDone, CompletedAt: &completed}
	updated, changes, err := ApplyTaskUpdate(task, TaskUpdate{Status: &status, AssigneeSet: true, AssigneeID: &assignee}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if updated.CompletedAt != nil || updated.AssigneeID == nil || *updated.AssigneeID != 7 || len(changes) != 2 {
		t.Fatalf("updated=%+v changes=%+v", updated, changes)
	}
}
