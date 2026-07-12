# Task Management API

A compact REST API written in Go for managing teams and tasks. It provides JWT authentication, `owner/admin/member` roles, change history, MySQL reports, a five-minute Redis cache, rate limiting, a circuit breaker, Prometheus metrics, and graceful shutdown.

## Running the Application

```bash
docker compose up --build
```

- API: `http://localhost:8080`
- Metrics: `http://localhost:8080/metrics`
- MySQL: `localhost:3306`
- Redis: `localhost:6379`

The [001_init.sql](migrations/001_init.sql) migration is applied when the MySQL volume is created for the first time. To restart with a clean database, run `docker compose down -v`.

## API

```text
POST /api/v1/register
POST /api/v1/login

POST /api/v1/teams
GET  /api/v1/teams
POST /api/v1/teams/{id}/invite

POST /api/v1/tasks
GET  /api/v1/tasks?team_id=1&status=todo&assignee_id=5&page=1&limit=20
PUT  /api/v1/tasks/{id}
GET  /api/v1/tasks/{id}/history

GET  /api/v1/reports/team-summary
GET  /api/v1/reports/top-creators
GET  /api/v1/reports/invalid-assignees
```

Protected endpoints require the `Authorization: Bearer <token>` header. The SQL reports return a seven-day team summary, the top three task creators per team for the past month, and tasks whose assignee is not a member of the corresponding team.

## Configuration

Configuration is loaded from `config.yaml` or from the path specified by `CONFIG_PATH`. Environment variables override YAML values. See [config.example.yaml](config.example.yaml) for the complete configuration. Docker Compose already provides the required environment variables.

## Project Structure

```text
cmd/api            API and mock email service entry point
internal/app       HTTP routes and SQL workflows
internal/domain    models and business rules
internal/auth      password hashing and JWT
internal/config    YAML and environment configuration
internal/database  MySQL, Redis, and connection pooling
internal/email     HTTP client and circuit breaker
internal/ratelimit per-user rate limiting
migrations         database schema, relationships, and indexes
```

## Tests

```bash
go test ./...
go test -tags=integration -cover ./internal/app
go vet ./...
```

The integration test starts MySQL and Redis with testcontainers and verifies the main API workflow, roles, change history, the three required SQL queries, caching, and cache invalidation. Current coverage for `internal/app` with the integration test is `87.4%`; the critical `auth`, `domain`, `email`, and `ratelimit` packages have more than `94%` coverage.
