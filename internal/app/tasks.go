package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shamil/test-task-mkk-basis-task-management/internal/domain"
)

type taskCreateRequest struct {
	TeamID      int64  `json:"team_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	AssigneeID  *int64 `json:"assignee_id"`
}

type taskUpdateRequest struct {
	Title       *string       `json:"title"`
	Description *string       `json:"description"`
	Status      *string       `json:"status"`
	AssigneeID  optionalInt64 `json:"assignee_id"`
}

type optionalInt64 struct {
	Set   bool
	Value *int64
}

func (o *optionalInt64) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var value int64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value <= 0 {
		return fmt.Errorf("value must be positive")
	}
	o.Value = &value
	return nil
}

func (a *App) createTask(w http.ResponseWriter, r *http.Request) error {
	var req taskCreateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Status == "" {
		req.Status = domain.StatusTodo
	}
	if req.TeamID <= 0 || req.Title == "" || !domain.ValidStatus(req.Status) {
		return NewAPIError(http.StatusBadRequest, "team_id, title and valid status are required")
	}

	userID := currentUserID(r)
	ok, err := a.isTeamMember(r.Context(), req.TeamID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return NewAPIError(http.StatusForbidden, "not a team member")
	}
	if req.AssigneeID != nil {
		ok, err := a.isTeamMember(r.Context(), req.TeamID, *req.AssigneeID)
		if err != nil {
			return err
		}
		if !ok {
			return NewAPIError(http.StatusBadRequest, "assignee must be a team member")
		}
	}

	assignee := nullableIntArg(req.AssigneeID)
	completedAt := any(nil)
	if req.Status == domain.StatusDone {
		completedAt = a.now().UTC()
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(), `
		INSERT INTO tasks(title, description, status, assignee_id, team_id, created_by, completed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		req.Title, req.Description, req.Status, assignee, req.TeamID, userID, completedAt,
	)
	if err != nil {
		return err
	}
	taskID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO task_history(task_id, changed_by, field_name, old_value, new_value)
		VALUES (?, ?, 'created', NULL, ?)`,
		taskID, userID, req.Title,
	); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	a.invalidateTeamTasks(r.Context(), req.TeamID)
	task, err := a.loadTask(r.Context(), taskID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, task)
}

func (a *App) listTasks(w http.ResponseWriter, r *http.Request) error {
	userID := currentUserID(r)
	query := r.URL.Query()
	teamID, hasTeam, err := parseOptionalPositiveInt64(query.Get("team_id"), "team_id")
	if err != nil {
		return err
	}
	assigneeID, hasAssignee, err := parseOptionalPositiveInt64(query.Get("assignee_id"), "assignee_id")
	if err != nil {
		return err
	}
	status := query.Get("status")
	page := parsePositiveInt(query.Get("page"), 1)
	limit := parsePositiveInt(query.Get("limit"), 20)
	if limit > 100 {
		limit = 100
	}
	if status != "" && !domain.ValidStatus(status) {
		return NewAPIError(http.StatusBadRequest, "invalid status")
	}
	if hasTeam {
		ok, err := a.isTeamMember(r.Context(), teamID, userID)
		if err != nil {
			return err
		}
		if !ok {
			return NewAPIError(http.StatusForbidden, "not a team member")
		}
	}

	cacheKey := ""
	if teamID > 0 && a.redis != nil {
		cacheKey = tasksCacheKey(teamID, status, assigneeID, hasAssignee, page, limit)
		if cached, err := a.redis.Get(r.Context(), cacheKey).Bytes(); err == nil && json.Valid(cached) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache", "HIT")
			_, err := w.Write(cached)
			return err
		}
	}

	from, args := buildTaskFilter(userID, teamID, status, assigneeID, hasAssignee)
	var total int64
	if err := a.db.QueryRowContext(r.Context(), `SELECT COUNT(*) `+from, args...).Scan(&total); err != nil {
		return err
	}

	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, limit, (page-1)*limit)
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT tk.id, tk.title, tk.description, tk.status, tk.assignee_id,
		       tk.team_id, tk.created_by, tk.completed_at, tk.created_at, tk.updated_at
		`+from+`
		ORDER BY tk.id DESC
		LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return err
	}
	defer rows.Close()

	var tasks []domain.Task
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return err
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	resp := map[string]any{"items": tasks, "page": page, "limit": limit, "total": total}
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	if cacheKey != "" {
		_ = a.redis.Set(r.Context(), cacheKey, data, time.Duration(a.cfg.CacheTTLSeconds)*time.Second).Err()
	}
	w.Header().Set("Content-Type", "application/json")
	_, err = w.Write(data)
	return err
}

func (a *App) updateTask(w http.ResponseWriter, r *http.Request) error {
	taskID, tail, ok := parseTaskPath(r.URL.Path)
	if !ok || tail != "" {
		return NewAPIError(http.StatusNotFound, "not found")
	}

	var req taskUpdateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	task, err := loadTask(r.Context(), tx, taskID, true)
	if errors.Is(err, sql.ErrNoRows) {
		return NewAPIError(http.StatusNotFound, "task not found")
	}
	if err != nil {
		return err
	}

	userID := currentUserID(r)
	role, err := teamRole(r.Context(), tx, task.TeamID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return NewAPIError(http.StatusForbidden, "forbidden")
	}
	if err != nil {
		return err
	}
	if !domain.CanUpdateTask(role, task, userID) {
		return NewAPIError(http.StatusForbidden, "forbidden")
	}

	if req.AssigneeID.Set && req.AssigneeID.Value != nil {
		ok, err := isTeamMember(r.Context(), tx, task.TeamID, *req.AssigneeID.Value)
		if err != nil {
			return err
		}
		if !ok {
			return NewAPIError(http.StatusBadRequest, "assignee must be a team member")
		}
	}
	updated, changes, err := domain.ApplyTaskUpdate(task, domain.TaskUpdate{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		AssigneeSet: req.AssigneeID.Set,
		AssigneeID:  req.AssigneeID.Value,
	}, a.now())
	if errors.Is(err, domain.ErrTitleRequired) {
		return NewAPIError(http.StatusBadRequest, "title cannot be empty")
	}
	if errors.Is(err, domain.ErrInvalidStatus) {
		return NewAPIError(http.StatusBadRequest, "invalid status")
	}
	if err != nil {
		return err
	}

	if len(changes) == 0 {
		return writeJSON(w, http.StatusOK, task)
	}

	_, err = tx.ExecContext(r.Context(), `
		UPDATE tasks
		SET title = ?, description = ?, status = ?, assignee_id = ?, completed_at = ?, updated_at = NOW()
		WHERE id = ?`,
		updated.Title,
		updated.Description,
		updated.Status,
		nullableIntArg(updated.AssigneeID),
		nullableTimeArg(updated.CompletedAt),
		taskID,
	)
	if err != nil {
		return err
	}
	for _, change := range changes {
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO task_history(task_id, changed_by, field_name, old_value, new_value)
			VALUES (?, ?, ?, ?, ?)`,
			taskID, userID, change.Field, change.OldValue, change.NewValue,
		); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	a.invalidateTeamTasks(r.Context(), task.TeamID)
	updated, err = a.loadTask(r.Context(), taskID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, updated)
}

func (a *App) taskHistory(w http.ResponseWriter, r *http.Request) error {
	taskID, tail, ok := parseTaskPath(r.URL.Path)
	if !ok || tail != "history" {
		return NewAPIError(http.StatusNotFound, "not found")
	}
	task, err := a.loadTask(r.Context(), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return NewAPIError(http.StatusNotFound, "task not found")
	}
	if err != nil {
		return err
	}
	ok, err = a.isTeamMember(r.Context(), task.TeamID, currentUserID(r))
	if err != nil {
		return err
	}
	if !ok {
		return NewAPIError(http.StatusForbidden, "forbidden")
	}

	rows, err := a.db.QueryContext(r.Context(), `
		SELECT h.id, h.task_id, h.changed_by, u.email, h.field_name, h.old_value, h.new_value, h.created_at
		FROM task_history h
		JOIN users u ON u.id = h.changed_by
		WHERE h.task_id = ?
		ORDER BY h.id DESC`,
		taskID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var history []domain.TaskHistory
	for rows.Next() {
		var item domain.TaskHistory
		var oldValue, newValue sql.NullString
		if err := rows.Scan(&item.ID, &item.TaskID, &item.ChangedBy, &item.UserEmail, &item.FieldName, &oldValue, &newValue, &item.CreatedAt); err != nil {
			return err
		}
		item.OldValue = nullStringPtr(oldValue)
		item.NewValue = nullStringPtr(newValue)
		history = append(history, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": history})
}

func (a *App) loadTask(ctx context.Context, taskID int64) (domain.Task, error) {
	return loadTask(ctx, a.db, taskID, false)
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadTask(ctx context.Context, db queryRower, taskID int64, forUpdate bool) (domain.Task, error) {
	query := `
		SELECT id, title, description, status, assignee_id,
		       team_id, created_by, completed_at, created_at, updated_at
		FROM tasks
		WHERE id = ?`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	row := db.QueryRowContext(ctx, query, taskID)
	return scanTask(row)
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (domain.Task, error) {
	var task domain.Task
	var assignee sql.NullInt64
	var completed sql.NullTime
	err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&task.Status,
		&assignee,
		&task.TeamID,
		&task.CreatedBy,
		&completed,
		&task.CreatedAt,
		&task.UpdatedAt,
	)
	task.AssigneeID = nullIntPtr(assignee)
	task.CompletedAt = nullTimePtr(completed)
	return task, err
}

func buildTaskFilter(userID, teamID int64, status string, assigneeID int64, hasAssignee bool) (string, []any) {
	var b strings.Builder
	args := []any{userID}
	b.WriteString(`FROM tasks tk JOIN team_members mine ON mine.team_id = tk.team_id AND mine.user_id = ? WHERE 1 = 1`)
	if teamID > 0 {
		b.WriteString(` AND tk.team_id = ?`)
		args = append(args, teamID)
	}
	if status != "" {
		b.WriteString(` AND tk.status = ?`)
		args = append(args, status)
	}
	if hasAssignee {
		b.WriteString(` AND tk.assignee_id = ?`)
		args = append(args, assigneeID)
	}
	return b.String(), args
}

func (a *App) invalidateTeamTasks(ctx context.Context, teamID int64) {
	if a.redis == nil {
		return
	}
	iter := a.redis.Scan(ctx, 0, fmt.Sprintf("tasks:team:%d:*", teamID), 0).Iterator()
	var keys []string
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	if len(keys) > 0 {
		_ = a.redis.Del(ctx, keys...).Err()
	}
}

func tasksCacheKey(teamID int64, status string, assigneeID int64, hasAssignee bool, page, limit int) string {
	assignee := "all"
	if hasAssignee {
		assignee = strconv.FormatInt(assigneeID, 10)
	}
	if status == "" {
		status = "all"
	}
	return fmt.Sprintf("tasks:team:%d:status:%s:assignee:%s:page:%d:limit:%d", teamID, status, assignee, page, limit)
}

func parseTaskPath(path string) (int64, string, bool) {
	if !strings.HasPrefix(path, "/api/v1/tasks/") {
		return 0, "", false
	}
	rest := strings.Trim(strings.TrimPrefix(path, "/api/v1/tasks/"), "/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || len(parts) > 2 || parts[0] == "" {
		return 0, "", false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", false
	}
	if len(parts) == 1 {
		return id, "", true
	}
	return id, parts[1], true
}

func parsePositiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func parseOptionalPositiveInt64(value, field string) (int64, bool, error) {
	if value == "" {
		return 0, false, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, true, NewAPIError(http.StatusBadRequest, field+" must be positive integer")
	}
	return parsed, true, nil
}

func nullableIntArg(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableTimeArg(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullIntPtr(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	v := value.Int64
	return &v
}

func nullTimePtr(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	v := value.Time
	return &v
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	v := value.String
	return &v
}
