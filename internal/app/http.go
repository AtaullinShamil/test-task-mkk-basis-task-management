package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/auth"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/domain"
)

type contextKey string

const userIDKey contextKey = "user_id"

var (
	httpRequests = promauto.NewCounterVec(
		prometheus.CounterOpts{Name: "task_api_requests_total", Help: "HTTP requests total"},
		[]string{"method", "route", "status"},
	)
	httpDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{Name: "task_api_request_duration_seconds", Help: "HTTP request duration"},
		[]string{"method", "route"},
	)
	httpErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{Name: "task_api_errors_total", Help: "HTTP error responses total"},
		[]string{"route", "status"},
	)
)

type apiHandler func(http.ResponseWriter, *http.Request) error

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func NewAPIError(status int, message string) *apiError {
	return &apiError{status: status, message: message}
}

func (a *App) Router() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	mux.HandleFunc("/api/v1/register", a.endpoint("register", false, map[string]apiHandler{http.MethodPost: a.register}))
	mux.HandleFunc("/api/v1/login", a.endpoint("login", false, map[string]apiHandler{http.MethodPost: a.login}))
	mux.HandleFunc("/api/v1/teams", a.endpoint("teams", true, map[string]apiHandler{
		http.MethodPost: a.createTeam,
		http.MethodGet:  a.listTeams,
	}))
	mux.HandleFunc("/api/v1/teams/", a.endpoint("team_invite", true, map[string]apiHandler{http.MethodPost: a.inviteUser}))
	mux.HandleFunc("/api/v1/tasks", a.endpoint("tasks", true, map[string]apiHandler{
		http.MethodPost: a.createTask,
		http.MethodGet:  a.listTasks,
	}))
	mux.HandleFunc("/api/v1/tasks/", a.endpoint("task_item", true, map[string]apiHandler{
		http.MethodPut: a.updateTask,
		http.MethodGet: a.taskHistory,
	}))
	mux.HandleFunc("/api/v1/reports/team-summary", a.endpoint("report_team_summary", true, map[string]apiHandler{http.MethodGet: a.teamSummaryReport}))
	mux.HandleFunc("/api/v1/reports/top-creators", a.endpoint("report_top_creators", true, map[string]apiHandler{http.MethodGet: a.topCreatorsReport}))
	mux.HandleFunc("/api/v1/reports/invalid-assignees", a.endpoint("report_invalid_assignees", true, map[string]apiHandler{http.MethodGet: a.invalidAssigneesReport}))

	return mux
}

func (a *App) endpoint(route string, protected bool, methods map[string]apiHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			status := strconv.Itoa(rw.status)
			httpRequests.WithLabelValues(r.Method, route, status).Inc()
			httpDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
			if rw.status >= http.StatusBadRequest {
				httpErrors.WithLabelValues(route, status).Inc()
			}
		}()

		handler, ok := methods[r.Method]
		if !ok {
			writeError(rw, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		rateKey := "ip:" + clientIP(r)
		if protected {
			userID, err := a.authenticate(r)
			if err != nil {
				writeError(rw, http.StatusUnauthorized, "unauthorized")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), userIDKey, userID))
			rateKey = fmt.Sprintf("user:%d", userID)
		}

		if !a.limiter.Allow(rateKey) {
			writeError(rw, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}

		if err := handler(rw, r); err != nil {
			var apiErr *apiError
			if errors.As(err, &apiErr) {
				writeError(rw, apiErr.status, apiErr.message)
				return
			}
			slog.Error("request failed", "method", r.Method, "route", route, "error", err)
			writeError(rw, http.StatusInternalServerError, "internal error")
		}
	}
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (a *App) authenticate(r *http.Request) (int64, error) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return 0, fmt.Errorf("missing bearer token")
	}
	return auth.ParseToken(a.cfg.JWTSecret, strings.TrimPrefix(header, "Bearer "))
}

func currentUserID(r *http.Request) int64 {
	userID, _ := r.Context().Value(userIDKey).(int64)
	return userID
}

func readJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return NewAPIError(http.StatusBadRequest, "invalid json")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return NewAPIError(http.StatusBadRequest, "invalid json")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	_ = writeJSON(w, status, map[string]string{"error": message})
}

func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		return strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *App) register(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || len(req.Password) < 6 {
		return NewAPIError(http.StatusBadRequest, "email and password>=6 are required")
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return err
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO users(email, password_hash, name) VALUES (?, ?, ?)`,
		req.Email, hash, req.Name,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return NewAPIError(http.StatusConflict, "email already exists")
		}
		return err
	}
	id, _ := res.LastInsertId()
	return writeJSON(w, http.StatusCreated, domain.User{ID: id, Email: req.Email, Name: req.Name})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var (
		userID int64
		hash   string
	)
	err := a.db.QueryRowContext(r.Context(),
		`SELECT id, password_hash FROM users WHERE email = ?`,
		strings.TrimSpace(strings.ToLower(req.Email)),
	).Scan(&userID, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return NewAPIError(http.StatusUnauthorized, "invalid credentials")
	}
	if err != nil {
		return err
	}
	if !auth.CheckPassword(hash, req.Password) {
		return NewAPIError(http.StatusUnauthorized, "invalid credentials")
	}
	token, err := auth.SignToken(a.cfg.JWTSecret, userID, 24*time.Hour)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

func (a *App) createTeam(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return NewAPIError(http.StatusBadRequest, "team name is required")
	}

	userID := currentUserID(r)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(), `INSERT INTO teams(name, created_by) VALUES (?, ?)`, req.Name, userID)
	if err != nil {
		return err
	}
	teamID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO team_members(team_id, user_id, role) VALUES (?, ?, ?)`,
		teamID, userID, domain.RoleOwner,
	); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	return writeJSON(w, http.StatusCreated, domain.Team{ID: teamID, Name: req.Name, CreatedBy: userID, Role: domain.RoleOwner, CreatedAt: time.Now()})
}

func (a *App) listTeams(w http.ResponseWriter, r *http.Request) error {
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT t.id, t.name, t.created_by, tm.role, t.created_at
		FROM teams t
		JOIN team_members tm ON tm.team_id = t.id
		WHERE tm.user_id = ?
		ORDER BY t.id DESC`,
		currentUserID(r),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var teams []domain.Team
	for rows.Next() {
		var team domain.Team
		if err := rows.Scan(&team.ID, &team.Name, &team.CreatedBy, &team.Role, &team.CreatedAt); err != nil {
			return err
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"items": teams})
}

func (a *App) inviteUser(w http.ResponseWriter, r *http.Request) error {
	teamID, ok := parseNestedID(r.URL.Path, "/api/v1/teams/", "invite")
	if !ok {
		return NewAPIError(http.StatusNotFound, "not found")
	}
	role, err := a.teamRole(r.Context(), teamID, currentUserID(r))
	if errors.Is(err, sql.ErrNoRows) {
		return NewAPIError(http.StatusForbidden, "forbidden")
	}
	if err != nil {
		return err
	}
	if !domain.CanManageTeam(role) {
		return NewAPIError(http.StatusForbidden, "forbidden")
	}

	var req struct {
		UserID int64  `json:"user_id"`
		Email  string `json:"email"`
		Role   string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Role == "" {
		req.Role = domain.RoleMember
	}
	if !domain.ValidInviteRole(req.Role) {
		return NewAPIError(http.StatusBadRequest, "role must be admin or member")
	}

	userID, email, err := a.findInvitee(r.Context(), req.UserID, req.Email)
	if err != nil {
		return err
	}

	var existingRole string
	err = a.db.QueryRowContext(r.Context(),
		`SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`, teamID, userID,
	).Scan(&existingRole)
	if err == nil && existingRole == domain.RoleOwner {
		return NewAPIError(http.StatusConflict, "owner role cannot be changed")
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO team_members(team_id, user_id, role)
		VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE role = VALUES(role)`,
		teamID, userID, req.Role,
	)
	if err != nil {
		return err
	}
	if err := a.email.SendInvite(r.Context(), email, teamID); err != nil {
		return NewAPIError(http.StatusBadGateway, "email service unavailable")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusAccepted, map[string]any{"status": "invited", "user_id": userID, "role": req.Role})
}

func (a *App) findInvitee(ctx context.Context, userID int64, email string) (int64, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if userID == 0 && email == "" {
		return 0, "", NewAPIError(http.StatusBadRequest, "user_id or email is required")
	}

	query := `SELECT id, email FROM users WHERE id = ?`
	arg := any(userID)
	if userID == 0 {
		query = `SELECT id, email FROM users WHERE email = ?`
		arg = email
	}

	var foundID int64
	var foundEmail string
	err := a.db.QueryRowContext(ctx, query, arg).Scan(&foundID, &foundEmail)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", NewAPIError(http.StatusNotFound, "user not found")
	}
	return foundID, foundEmail, err
}

func parseNestedID(path, prefix, suffix string) (int64, bool) {
	if !strings.HasPrefix(path, prefix) {
		return 0, false
	}
	rest := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != suffix {
		return 0, false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	return id, err == nil && id > 0
}
