package main

import (
	"io"
	"log/slog"
	"testing"
)

func TestConfig(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	if envOrDefault("HTTP_ADDR", ":8080") != ":8080" {
		t.Fatal("default address")
	}
	t.Setenv("HTTP_ADDR", ":8081")
	if envOrDefault("HTTP_ADDR", ":8080") != ":8081" {
		t.Fatal("custom address")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv("DATABASE_URL", "")
	if run(logger) == nil {
		t.Fatal("expected missing database error")
	}
	t.Setenv("DATABASE_URL", "postgres://%invalid")
	if run(logger) == nil {
		t.Fatal("expected invalid database URL error")
	}
}
