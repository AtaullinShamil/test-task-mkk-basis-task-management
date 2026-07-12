package app

import (
	"database/sql"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/config"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/email"
	"github.com/shamil/test-task-mkk-basis-task-management/internal/ratelimit"
)

type App struct {
	cfg     config.Config
	db      *sql.DB
	redis   *redis.Client
	limiter *ratelimit.Limiter
	email   *email.Client
	now     func() time.Time
}

func New(cfg config.Config, db *sql.DB, rdb *redis.Client) *App {
	return &App{
		cfg:     cfg,
		db:      db,
		redis:   rdb,
		limiter: ratelimit.New(cfg.RateLimitPerMinute),
		email:   email.NewClient(cfg.EmailServiceURL),
		now:     time.Now,
	}
}
