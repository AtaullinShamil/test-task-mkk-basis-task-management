package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadYAMLAndEnv(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("MYSQL_PORT", "3307")
	t.Setenv("REDIS_DB", "2")

	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`
http_addr: ":8081"
jwt_secret: "from-file"
rate_limit_per_minute: 50
cache_ttl_seconds: 60
mysql:
  host: "mysql"
  port: 3306
  user: "u"
  password: "p"
  database: "db"
redis:
  addr: "redis:6379"
`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9090" || cfg.JWTSecret != "from-file" {
		t.Fatalf("http/jwt config=%+v", cfg)
	}
	if cfg.MySQL.Host != "mysql" || cfg.MySQL.Port != 3307 {
		t.Fatalf("mysql config=%+v", cfg.MySQL)
	}
	if cfg.Redis.Addr != "redis:6379" || cfg.Redis.DB != 2 {
		t.Fatalf("redis config=%+v", cfg.Redis)
	}
}

func TestLoadDefaultsAndInvalidValues(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CacheTTLSeconds != 300 || cfg.RateLimitPerMinute != 100 {
		t.Fatalf("defaults=%+v", cfg)
	}

	t.Setenv("CACHE_TTL_SECONDS", "0")
	if _, err := Load(""); err == nil {
		t.Fatal("zero cache TTL must fail")
	}
}

func TestLoadErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(path, []byte("mysql: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("invalid YAML must fail")
	}

	cases := []Config{
		func() Config { c := Default(); c.JWTSecret = ""; return c }(),
		func() Config { c := Default(); c.RateLimitPerMinute = 0; return c }(),
		func() Config { c := Default(); c.MySQL.Port = 0; return c }(),
	}
	for _, cfg := range cases {
		if err := validate(cfg); err == nil {
			t.Fatalf("config must be invalid: %+v", cfg)
		}
	}
}

func TestEnvHelpers(t *testing.T) {
	t.Setenv("VALUE", "set")
	if got := envString("VALUE", "fallback"); got != "set" {
		t.Fatalf("string=%s", got)
	}
	if got := envString("MISSING_VALUE", "fallback"); got != "fallback" {
		t.Fatalf("fallback=%s", got)
	}
	t.Setenv("BAD_INT", "oops")
	if got := envInt("BAD_INT", 42); got != 42 {
		t.Fatalf("int=%d", got)
	}
}
