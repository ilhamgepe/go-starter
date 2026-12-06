package config

import (
	"strings"
	"testing"
)

func TestLoad_ReportsAllErrorsAtOnce(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env here
	t.Setenv("DB_URL", "")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("HTTP_READ_TIMEOUT", "abc")
	t.Setenv("DB_MAX_CONNS", "ten")
	t.Setenv("LOG_FORMAT", "xml")

	_, err := Load()
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	for _, want := range []string{"DB_URL", "REDIS_ADDR", "READ_TIMEOUT", "MAX_CONNS", "LOG_FORMAT"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error should mention %s, got:\n%s", want, msg)
		}
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DB_URL", "postgres://x")
	t.Setenv("REDIS_ADDR", "localhost:6379")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.Addr != ":8080" || cfg.HTTP.ReadTimeout.String() != "10s" || cfg.Log.Format != "text" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
}

func TestLoad_SemanticRules(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string // empty: must load fine
	}{
		{"wildcard CORS allowed outside production", map[string]string{"APP_ENV": "staging"}, ""},
		{"wildcard CORS rejected in production", map[string]string{"APP_ENV": "production"}, "HTTP_CORS_ORIGINS"},
		{"explicit CORS fine in production", map[string]string{"APP_ENV": "production", "HTTP_CORS_ORIGINS": "https://app.example.com"}, ""},
		{"request timeout must be positive", map[string]string{"HTTP_REQUEST_TIMEOUT": "0s"}, "HTTP_REQUEST_TIMEOUT"},
		{"request timeout below write timeout", map[string]string{"HTTP_REQUEST_TIMEOUT": "10s", "HTTP_WRITE_TIMEOUT": "10s"}, "HTTP_REQUEST_TIMEOUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("DB_URL", "postgres://x")
			t.Setenv("REDIS_ADDR", "localhost:6379")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			_, err := Load()
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("error should mention %s, got: %v", tt.wantErr, err)
			}
		})
	}
}
