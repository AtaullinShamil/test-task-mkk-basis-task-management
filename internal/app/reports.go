package app

import (
	"context"
	"net/http"

	"github.com/shamil/test-task-mkk-basis-task-management/internal/domain"
)

func (a *App) TeamSummary(ctx context.Context, userID int64) ([]domain.TeamSummary, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT t.id, t.name,
		       COUNT(DISTINCT tm.user_id) AS members,
		       COUNT(DISTINCT CASE
		           WHEN tk.status = 'done' AND tk.completed_at >= NOW() - INTERVAL 7 DAY THEN tk.id
		       END) AS done_last_7d
		FROM teams t
		JOIN team_members mine ON mine.team_id = t.id AND mine.user_id = ?
		LEFT JOIN team_members tm ON tm.team_id = t.id
		LEFT JOIN tasks tk ON tk.team_id = t.id
		GROUP BY t.id, t.name
		ORDER BY t.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.TeamSummary
	for rows.Next() {
		var item domain.TeamSummary
		if err := rows.Scan(&item.TeamID, &item.TeamName, &item.Members, &item.DoneLast7d); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *App) TopCreators(ctx context.Context, userID int64) ([]domain.TopCreator, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT team_id, team_name, user_id, user_name, user_email, tasks_count, rn
		FROM (
			SELECT t.id AS team_id,
			       t.name AS team_name,
			       u.id AS user_id,
			       u.name AS user_name,
			       u.email AS user_email,
			       COUNT(tk.id) AS tasks_count,
			       ROW_NUMBER() OVER (PARTITION BY t.id ORDER BY COUNT(tk.id) DESC, u.id) AS rn
			FROM teams t
			JOIN team_members mine ON mine.team_id = t.id AND mine.user_id = ?
			JOIN tasks tk ON tk.team_id = t.id AND tk.created_at >= NOW() - INTERVAL 1 MONTH
			JOIN users u ON u.id = tk.created_by
			GROUP BY t.id, t.name, u.id, u.name, u.email
		) ranked
		WHERE rn <= 3
		ORDER BY team_id DESC, rn`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.TopCreator
	for rows.Next() {
		var item domain.TopCreator
		if err := rows.Scan(&item.TeamID, &item.TeamName, &item.UserID, &item.UserName, &item.UserEmail, &item.TasksCount, &item.Rank); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *App) InvalidAssignees(ctx context.Context, userID int64) ([]domain.InvalidAssigneeTask, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT tk.id, tk.title, t.id, t.name, u.id, u.email
		FROM tasks tk
		JOIN teams t ON t.id = tk.team_id
		JOIN team_members mine ON mine.team_id = t.id AND mine.user_id = ?
		JOIN users u ON u.id = tk.assignee_id
		LEFT JOIN team_members assignee_member
		       ON assignee_member.team_id = tk.team_id AND assignee_member.user_id = tk.assignee_id
		WHERE tk.assignee_id IS NOT NULL AND assignee_member.user_id IS NULL
		ORDER BY tk.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.InvalidAssigneeTask
	for rows.Next() {
		var item domain.InvalidAssigneeTask
		if err := rows.Scan(&item.TaskID, &item.Title, &item.TeamID, &item.TeamName, &item.AssigneeID, &item.AssigneeEmail); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *App) teamSummaryReport(w http.ResponseWriter, r *http.Request) error {
	items, err := a.TeamSummary(r.Context(), currentUserID(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) topCreatorsReport(w http.ResponseWriter, r *http.Request) error {
	items, err := a.TopCreators(r.Context(), currentUserID(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) invalidAssigneesReport(w http.ResponseWriter, r *http.Request) error {
	items, err := a.InvalidAssignees(r.Context(), currentUserID(r))
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
