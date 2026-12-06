package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// lastLine decodes the most recent JSON log line written to buf.
func lastLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &m); err != nil {
		t.Fatalf("decode log line: %v", err)
	}
	return m
}

func newTestLogger(t *testing.T) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	var buf bytes.Buffer
	return newWithWriter(&buf, "json", "debug"), &buf
}

func TestWithAttrs_AddedToRecords(t *testing.T) {
	log, buf := newTestLogger(t)
	ctx := WithAttrs(context.Background(), slog.String("request_id", "abc"))

	log.InfoContext(ctx, "hello", "k", "v")

	got := lastLine(t, buf)
	if got["request_id"] != "abc" || got["k"] != "v" {
		t.Fatalf("got %v, want request_id=abc and k=v", got)
	}
}

func TestWithAttrs_NoAttrsInContext(t *testing.T) {
	log, buf := newTestLogger(t)

	log.InfoContext(context.Background(), "hello")

	if _, ok := lastLine(t, buf)["request_id"]; ok {
		t.Fatal("unexpected request_id without WithAttrs")
	}
}

func TestWithAttrs_NestedDoesNotLeakIntoParentOrSiblings(t *testing.T) {
	log, buf := newTestLogger(t)
	parent := WithAttrs(context.Background(), slog.String("request_id", "abc"))
	a := WithAttrs(parent, slog.Int("user_id", 1))
	b := WithAttrs(parent, slog.Int("user_id", 2))

	log.InfoContext(a, "a")
	if got := lastLine(t, buf); got["request_id"] != "abc" || got["user_id"] != float64(1) {
		t.Fatalf("child a: got %v", got)
	}
	log.InfoContext(b, "b")
	if got := lastLine(t, buf); got["user_id"] != float64(2) {
		t.Fatalf("child b: got %v", got)
	}
	log.InfoContext(parent, "parent")
	if _, ok := lastLine(t, buf)["user_id"]; ok {
		t.Fatal("child attrs leaked into parent")
	}
}

func TestWithAttrs_DerivedLoggerAndDefault(t *testing.T) {
	log, buf := newTestLogger(t)
	ctx := WithAttrs(context.Background(), slog.String("request_id", "abc"))

	log.With("module", "x").InfoContext(ctx, "derived")
	if got := lastLine(t, buf); got["request_id"] != "abc" || got["module"] != "x" {
		t.Fatalf("derived logger: got %v", got)
	}

	// New sets the default logger, so plain slog.InfoContext gets ctx attrs too.
	slog.InfoContext(ctx, "default")
	if got := lastLine(t, buf); got["request_id"] != "abc" {
		t.Fatalf("default logger: got %v", got)
	}
}
