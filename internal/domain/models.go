package domain

import "time"

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"

	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type Team struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedBy int64     `json:"created_by"`
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Task struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	AssigneeID  *int64     `json:"assignee_id"`
	TeamID      int64      `json:"team_id"`
	CreatedBy   int64      `json:"created_by"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type TaskHistory struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	ChangedBy int64     `json:"changed_by"`
	UserEmail string    `json:"user_email"`
	FieldName string    `json:"field_name"`
	OldValue  *string   `json:"old_value,omitempty"`
	NewValue  *string   `json:"new_value,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type TeamSummary struct {
	TeamID     int64  `json:"team_id"`
	TeamName   string `json:"team_name"`
	Members    int64  `json:"members"`
	DoneLast7d int64  `json:"done_last_7d"`
}

type TopCreator struct {
	TeamID     int64  `json:"team_id"`
	TeamName   string `json:"team_name"`
	UserID     int64  `json:"user_id"`
	UserName   string `json:"user_name"`
	UserEmail  string `json:"user_email"`
	TasksCount int64  `json:"tasks_count"`
	Rank       int64  `json:"rank"`
}

type InvalidAssigneeTask struct {
	TaskID        int64  `json:"task_id"`
	Title         string `json:"title"`
	TeamID        int64  `json:"team_id"`
	TeamName      string `json:"team_name"`
	AssigneeID    int64  `json:"assignee_id"`
	AssigneeEmail string `json:"assignee_email"`
}
