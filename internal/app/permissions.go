package app

import (
	"context"
	"database/sql"
	"errors"
)

func (a *App) teamRole(ctx context.Context, teamID, userID int64) (string, error) {
	return teamRole(ctx, a.db, teamID, userID)
}

func teamRole(ctx context.Context, db queryRower, teamID, userID int64) (string, error) {
	var role string
	err := db.QueryRowContext(ctx,
		`SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`,
		teamID, userID,
	).Scan(&role)
	return role, err
}

func (a *App) isTeamMember(ctx context.Context, teamID, userID int64) (bool, error) {
	return isTeamMember(ctx, a.db, teamID, userID)
}

func isTeamMember(ctx context.Context, db queryRower, teamID, userID int64) (bool, error) {
	_, err := teamRole(ctx, db, teamID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
