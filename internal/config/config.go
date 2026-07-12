package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	HTTPAddr           string      `yaml:"http_addr"`
	JWTSecret          string      `yaml:"jwt_secret"`
	RateLimitPerMinute int         `yaml:"rate_limit_per_minute"`
	CacheTTLSeconds    int         `yaml:"cache_ttl_seconds"`
	EmailServiceURL    string      `yaml:"email_service_url"`
	MySQL              MySQLConfig `yaml:"mysql"`
	Redis              RedisConfig `yaml:"redis"`
}

type MySQLConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	User         string `yaml:"user"`
	Password     string `yaml:"password"`
	Database     string `yaml:"database"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

func Default() Config {
	return Config{
		HTTPAddr:           ":8080",
		JWTSecret:          "dev-secret",
		RateLimitPerMinute: 100,
		CacheTTLSeconds:    300,
		MySQL: MySQLConfig{
			Host:         "127.0.0.1",
			Port:         3306,
			User:         "task",
			Password:     "task",
			Database:     "taskdb",
			MaxOpenConns: 20,
			MaxIdleConns: 10,
		},
		Redis: RedisConfig{Addr: "127.0.0.1:6379"},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		path = "config.yaml"
	}
	if data, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, err
		}
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	overlayEnv(&cfg)
	if err := validate(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func validate(cfg Config) error {
	if cfg.JWTSecret == "" {
		return fmt.Errorf("jwt_secret is required")
	}
	if cfg.CacheTTLSeconds <= 0 {
		return fmt.Errorf("cache_ttl_seconds must be positive")
	}
	if cfg.RateLimitPerMinute <= 0 {
		return fmt.Errorf("rate_limit_per_minute must be positive")
	}
	if cfg.MySQL.Port <= 0 || cfg.MySQL.MaxOpenConns <= 0 || cfg.MySQL.MaxIdleConns < 0 {
		return fmt.Errorf("invalid mysql connection settings")
	}
	return nil
}

func overlayEnv(cfg *Config) {
	cfg.HTTPAddr = envString("HTTP_ADDR", cfg.HTTPAddr)
	cfg.JWTSecret = envString("JWT_SECRET", cfg.JWTSecret)
	cfg.RateLimitPerMinute = envInt("RATE_LIMIT_PER_MINUTE", cfg.RateLimitPerMinute)
	cfg.CacheTTLSeconds = envInt("CACHE_TTL_SECONDS", cfg.CacheTTLSeconds)
	cfg.EmailServiceURL = envString("EMAIL_SERVICE_URL", cfg.EmailServiceURL)

	cfg.MySQL.Host = envString("MYSQL_HOST", cfg.MySQL.Host)
	cfg.MySQL.Port = envInt("MYSQL_PORT", cfg.MySQL.Port)
	cfg.MySQL.User = envString("MYSQL_USER", cfg.MySQL.User)
	cfg.MySQL.Password = envString("MYSQL_PASSWORD", cfg.MySQL.Password)
	cfg.MySQL.Database = envString("MYSQL_DATABASE", cfg.MySQL.Database)
	cfg.MySQL.MaxOpenConns = envInt("MYSQL_MAX_OPEN_CONNS", cfg.MySQL.MaxOpenConns)
	cfg.MySQL.MaxIdleConns = envInt("MYSQL_MAX_IDLE_CONNS", cfg.MySQL.MaxIdleConns)

	cfg.Redis.Addr = envString("REDIS_ADDR", cfg.Redis.Addr)
	cfg.Redis.Password = envString("REDIS_PASSWORD", cfg.Redis.Password)
	cfg.Redis.DB = envInt("REDIS_DB", cfg.Redis.DB)
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
