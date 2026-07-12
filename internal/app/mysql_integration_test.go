//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shamil/test-task-mkk-basis-task-management/internal/config"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/database"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/domain"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestReportsWithMySQL(t *testing.T) {
	ctx := context.Background()
	mysqlContainer, err := mysql.Run(ctx,
		"mysql:8.4",
		mysql.WithDatabase("taskdb"),
		mysql.WithUsername("task"),
		mysql.WithPassword("task"),
		mysql.WithScripts("../../migrations/001_init.sql"),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := mysqlContainer.Terminate(ctx); err != nil {
			t.Logf("terminate mysql container: %v", err)
		}
	}()

	host, err := mysqlContainer.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := mysqlContainer.MappedPort(ctx, "3306/tcp")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.MySQL.Host = host
	cfg.MySQL.Port = int(port.Num())
	db, err := database.OpenMySQL(ctx, cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if stats := db.Stats(); stats.MaxOpenConnections != cfg.MySQL.MaxOpenConns {
		t.Fatalf("max open connections=%d", stats.MaxOpenConnections)
	}

	redisContainer, err := testcontainers.Run(ctx, "redis:7-alpine",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := redisContainer.Terminate(ctx); err != nil {
			t.Logf("terminate redis container: %v", err)
		}
	}()
	cfg.Redis.Addr, err = redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	rdb, err := database.OpenRedis(ctx, cfg.Redis)
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()

	api := New(cfg, db, rdb)
	router := api.Router()
	doJSON(t, router, http.MethodGet, "/api/v1/tasks", "", nil, http.StatusUnauthorized)
	doJSON(t, router, http.MethodGet, "/api/v1/register", "", nil, http.StatusMethodNotAllowed)
	doJSON(t, router, http.MethodPost, "/api/v1/register", "", map[string]any{
		"email": "bad@example.com", "password": "short",
	}, http.StatusBadRequest)

	var owner domain.User
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/register", "", map[string]any{
		"email":    "owner@example.com",
		"password": "secret123",
		"name":     "Owner",
	}, http.StatusCreated), &owner)
	doJSON(t, router, http.MethodPost, "/api/v1/register", "", map[string]any{
		"email": "owner@example.com", "password": "secret123",
	}, http.StatusConflict)
	doJSON(t, router, http.MethodPost, "/api/v1/login", "", map[string]any{
		"email": "owner@example.com", "password": "wrong-password",
	}, http.StatusUnauthorized)

	token := loginForToken(t, router, "owner@example.com", "secret123")

	var team domain.Team
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/teams", token, map[string]any{
		"name": "Core",
	}, http.StatusCreated), &team)
	doJSON(t, router, http.MethodPost, "/api/v1/teams", token, map[string]any{"name": "  "}, http.StatusBadRequest)
	var teamList struct {
		Items []domain.Team `json:"items"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, "/api/v1/teams", token, nil, http.StatusOK), &teamList)
	if len(teamList.Items) != 1 || teamList.Items[0].Role != domain.RoleOwner {
		t.Fatalf("bad team list: %+v", teamList)
	}

	var dev domain.User
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/register", "", map[string]any{
		"email":    "dev@example.com",
		"password": "secret123",
		"name":     "Dev",
	}, http.StatusCreated), &dev)
	devToken := loginForToken(t, router, "dev@example.com", "secret123")

	var outsider domain.User
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/register", "", map[string]any{
		"email":    "outsider@example.com",
		"password": "secret123",
		"name":     "Outsider",
	}, http.StatusCreated), &outsider)
	outsiderToken := loginForToken(t, router, "outsider@example.com", "secret123")

	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), token, map[string]any{
		"email": dev.Email,
		"role":  domain.RoleMember,
	}, http.StatusAccepted)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/unknown", team.ID), token, map[string]any{}, http.StatusNotFound)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), token, map[string]any{}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), token, map[string]any{
		"user_id": outsider.ID, "role": domain.RoleOwner,
	}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), token, map[string]any{
		"user_id": int64(999999),
	}, http.StatusNotFound)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), devToken, map[string]any{
		"user_id": outsider.ID,
		"role":    domain.RoleMember,
	}, http.StatusForbidden)
	doJSON(t, router, http.MethodPost, fmt.Sprintf("/api/v1/teams/%d/invite", team.ID), token, map[string]any{
		"user_id": owner.ID,
		"role":    domain.RoleMember,
	}, http.StatusConflict)
	doJSON(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"team_id":     team.ID,
		"title":       "Invalid assignee",
		"assignee_id": outsider.ID,
	}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPost, "/api/v1/tasks", outsiderToken, map[string]any{
		"team_id": team.ID, "title": "Forbidden",
	}, http.StatusForbidden)
	doJSON(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"team_id": team.ID, "title": "Bad status", "status": "closed",
	}, http.StatusBadRequest)

	var task domain.Task
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/tasks", token, map[string]any{
		"team_id":     team.ID,
		"title":       "Done task",
		"description": "first",
		"status":      domain.StatusTodo,
		"assignee_id": dev.ID,
	}, http.StatusCreated), &task)

	var list struct {
		Items []domain.Task `json:"items"`
		Total int64         `json:"total"`
	}
	listPath := fmt.Sprintf("/api/v1/tasks?team_id=%d&page=1&limit=10", team.ID)
	decodeResponse(t, doJSON(t, router, http.MethodGet, listPath, token, nil, http.StatusOK), &list)
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("bad task list: %+v", list)
	}
	cached := doJSON(t, router, http.MethodGet, listPath, token, nil, http.StatusOK)
	if cached.Header().Get("X-Cache") != "HIT" {
		t.Fatal("second team task list must be served from Redis")
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks?status=todo&assignee_id=%d", dev.ID), token, nil, http.StatusOK), &list)
	if list.Total != 1 {
		t.Fatalf("bad filtered list: %+v", list)
	}
	doJSON(t, router, http.MethodGet, "/api/v1/tasks?team_id=bad", token, nil, http.StatusBadRequest)
	doJSON(t, router, http.MethodGet, "/api/v1/tasks?assignee_id=0", token, nil, http.StatusBadRequest)
	doJSON(t, router, http.MethodGet, "/api/v1/tasks?status=closed", token, nil, http.StatusBadRequest)

	decodeResponse(t, doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), devToken, map[string]any{
		"description": "updated by assignee",
	}, http.StatusOK), &task)
	doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, map[string]any{}, http.StatusOK)
	doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, map[string]any{"title": "  "}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, map[string]any{"status": "closed"}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, map[string]any{"assignee_id": outsider.ID}, http.StatusBadRequest)
	doJSON(t, router, http.MethodPut, "/api/v1/tasks/999999", token, map[string]any{}, http.StatusNotFound)

	decodeResponse(t, doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, map[string]any{
		"status":      domain.StatusDone,
		"assignee_id": nil,
	}, http.StatusOK), &task)
	if task.Status != domain.StatusDone || task.CompletedAt == nil || task.AssigneeID != nil {
		t.Fatalf("task was not completed: %+v", task)
	}
	if fresh := doJSON(t, router, http.MethodGet, listPath, token, nil, http.StatusOK); fresh.Header().Get("X-Cache") == "HIT" {
		t.Fatal("task update must invalidate team cache")
	}
	doJSON(t, router, http.MethodPut, fmt.Sprintf("/api/v1/tasks/%d", task.ID), devToken, map[string]any{
		"description": "forbidden now",
	}, http.StatusForbidden)
	doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks?team_id=%d", team.ID), outsiderToken, nil, http.StatusForbidden)

	var history struct {
		Items []domain.TaskHistory `json:"items"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks/%d/history", task.ID), token, nil, http.StatusOK), &history)
	if len(history.Items) < 3 {
		t.Fatalf("history too short: %+v", history)
	}
	doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks/%d/history", task.ID), outsiderToken, nil, http.StatusForbidden)
	doJSON(t, router, http.MethodGet, "/api/v1/tasks/999999/history", token, nil, http.StatusNotFound)
	doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/tasks/%d", task.ID), token, nil, http.StatusNotFound)

	if _, err := db.ExecContext(ctx, `
		INSERT INTO tasks(title, description, status, assignee_id, team_id, created_by, created_at)
		VALUES ('Invalid task', '', 'todo', ?, ?, ?, NOW())`,
		outsider.ID, team.ID, dev.ID,
	); err != nil {
		t.Fatal(err)
	}

	var summary struct {
		Items []domain.TeamSummary `json:"items"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, "/api/v1/reports/team-summary", token, nil, http.StatusOK), &summary)
	if len(summary.Items) != 1 || summary.Items[0].Members != 2 || summary.Items[0].DoneLast7d != 1 {
		t.Fatalf("bad summary: %+v", summary)
	}

	var creators struct {
		Items []domain.TopCreator `json:"items"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, "/api/v1/reports/top-creators", token, nil, http.StatusOK), &creators)
	if len(creators.Items) == 0 || creators.Items[0].TasksCount == 0 {
		t.Fatalf("bad creators: %+v", creators)
	}

	var invalid struct {
		Items []domain.InvalidAssigneeTask `json:"items"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodGet, "/api/v1/reports/invalid-assignees", token, nil, http.StatusOK), &invalid)
	if len(invalid.Items) != 1 || invalid.Items[0].AssigneeEmail != "outsider@example.com" {
		t.Fatalf("bad invalid assignees: %+v", invalid)
	}
}

func loginForToken(t *testing.T, router http.Handler, email, password string) string {
	t.Helper()
	var resp struct {
		Token string `json:"token"`
	}
	decodeResponse(t, doJSON(t, router, http.MethodPost, "/api/v1/login", "", map[string]any{
		"email":    email,
		"password": password,
	}, http.StatusOK), &resp)
	if resp.Token == "" {
		t.Fatal("empty token")
	}
	return resp.Token
}

func doJSON(t *testing.T, router http.Handler, method, path, token string, body any, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.RemoteAddr = "127.0.0.1:1234"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status=%d body=%s", method, path, rec.Code, rec.Body.String())
	}
	return rec
}

func decodeResponse(t *testing.T, rec *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
}
