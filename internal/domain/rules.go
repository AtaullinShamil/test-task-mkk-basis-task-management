package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

var (
	ErrTitleRequired = errors.New("title is required")
	ErrInvalidStatus = errors.New("invalid status")
)

type TaskUpdate struct {
	Title       *string
	Description *string
	Status      *string
	AssigneeSet bool
	AssigneeID  *int64
}

type TaskChange struct {
	Field    string
	OldValue *string
	NewValue *string
}

func CanManageTeam(role string) bool {
	return role == RoleOwner || role == RoleAdmin
}

func CanUpdateTask(role string, task Task, userID int64) bool {
	return CanManageTeam(role) || task.CreatedBy == userID || sameID(task.AssigneeID, userID)
}

func ValidInviteRole(role string) bool {
	return role == RoleAdmin || role == RoleMember
}

func ValidStatus(status string) bool {
	return status == StatusTodo || status == StatusInProgress || status == StatusDone
}

func ApplyTaskUpdate(task Task, input TaskUpdate, now time.Time) (Task, []TaskChange, error) {
	updated := task
	changes := make([]TaskChange, 0, 4)

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if title == "" {
			return task, nil, ErrTitleRequired
		}
		if title != task.Title {
			changes = append(changes, change("title", task.Title, title))
			updated.Title = title
		}
	}

	if input.Description != nil && *input.Description != task.Description {
		changes = append(changes, change("description", task.Description, *input.Description))
		updated.Description = *input.Description
	}

	if input.Status != nil {
		if !ValidStatus(*input.Status) {
			return task, nil, ErrInvalidStatus
		}
		if *input.Status != task.Status {
			changes = append(changes, change("status", task.Status, *input.Status))
			updated.Status = *input.Status
			if *input.Status == StatusDone {
				completedAt := now.UTC()
				updated.CompletedAt = &completedAt
			} else {
				updated.CompletedAt = nil
			}
		}
	}

	if input.AssigneeSet && !equalIDs(task.AssigneeID, input.AssigneeID) {
		changes = append(changes, TaskChange{
			Field:    "assignee_id",
			OldValue: idString(task.AssigneeID),
			NewValue: idString(input.AssigneeID),
		})
		updated.AssigneeID = input.AssigneeID
	}

	return updated, changes, nil
}

func sameID(id *int64, value int64) bool {
	return id != nil && *id == value
}

func equalIDs(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func idString(value *int64) *string {
	if value == nil {
		return nil
	}
	result := strconv.FormatInt(*value, 10)
	return &result
}

func change(field, oldValue, newValue string) TaskChange {
	return TaskChange{Field: field, OldValue: &oldValue, NewValue: &newValue}
}
