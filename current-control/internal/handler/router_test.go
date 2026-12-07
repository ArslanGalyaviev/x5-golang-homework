package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
)

func TestRoutes(t *testing.T) {
	router := NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewTextHandler(io.Discard, nil)))
	cases := []struct {
		method, path, body string
		status             int
		contains           string
	}{
		{"GET", "/health", "", 200, `"status":"ok"`},
		{"GET", "/api/v1/orders", "", 200, `[]`},
		{"POST", "/api/v1/orders", `{`, 400, `INVALID_JSON`},
		{"POST", "/api/v1/orders", `{"items":[]} {}`, 400, `INVALID_JSON`},
		{"POST", "/api/v1/orders", `{"items":[]}`, 400, `INVALID_ORDER`},
		{"POST", "/api/v1/orders", `{"items":[{"name":"A","quantity":2,"price":100}]}`, 201, `"total_price":200`},
		{"GET", "/api/v1/orders", "", 200, `"id":1`},
		{"GET", "/api/v1/orders/1", "", 200, `"status":"new"`},
		{"GET", "/api/v1/orders/no", "", 400, `INVALID_ID`},
		{"GET", "/api/v1/orders/999", "", 404, `ORDER_NOT_FOUND`},
		{"PATCH", "/api/v1/orders/0/status", `{}`, 400, `INVALID_ID`},
		{"PATCH", "/api/v1/orders/1/status", `{`, 400, `INVALID_JSON`},
		{"PATCH", "/api/v1/orders/1/status", `{"status":"wrong"}`, 400, `INVALID_STATUS`},
		{"PATCH", "/api/v1/orders/1/status", `{"status":"completed"}`, 409, `INVALID_STATUS_TRANSITION`},
		{"PATCH", "/api/v1/orders/999/status", `{"status":"processing"}`, 404, `ORDER_NOT_FOUND`},
		{"PATCH", "/api/v1/orders/1/status", `{"status":"processing"}`, 200, `"status":"processing"`},
		{"PATCH", "/api/v1/orders/1/status", `{"status":"completed"}`, 200, `"status":"completed"`},
		{"GET", "/api/v1/orders/1/history", "", 200, `"status":"completed"`},
		{"GET", "/api/v1/orders/x/history", "", 400, `INVALID_ID`},
		{"GET", "/api/v1/orders/999/history", "", 404, `ORDER_NOT_FOUND`},
		{"GET", "/swagger/doc.json", "", 200, `"swagger"`},
		{"GET", "/swagger/index.html", "", 200, `SwaggerUIBundle`},
	}
	for _, tc := range cases {
		t.Run(tc.method+tc.path+tc.body, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.contains) {
				t.Fatalf("got %d %s, want %d containing %s", rec.Code, rec.Body.String(), tc.status, tc.contains)
			}
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing request id")
			}
			if !strings.HasPrefix(tc.path, "/swagger/index") && !json.Valid(rec.Body.Bytes()) {
				t.Fatal("invalid JSON")
			}
		})
	}
}

type brokenService struct{ OrderService }

func (brokenService) List(context.Context) ([]order.Order, error) {
	return nil, errors.New("database failure")
}
func (brokenService) GetByID(context.Context, int64) (order.Order, error) { panic("test panic") }

func TestInternalErrors(t *testing.T) {
	router := NewRouter(brokenService{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, path := range []string{"/api/v1/orders", "/api/v1/orders/1"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 500 || !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") || strings.Contains(rec.Body.String(), "database failure") || strings.Contains(rec.Body.String(), "test panic") {
			t.Fatalf("unexpected response %d %s", rec.Code, rec.Body.String())
		}
	}
}
