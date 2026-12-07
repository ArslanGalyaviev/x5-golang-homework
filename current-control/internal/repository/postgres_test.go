package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	_ "github.com/lib/pq"
)

func TestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("orders_test_%d", time.Now().UnixNano())
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	params := parsed.Query()
	params.Set("search_path", schema)
	parsed.RawQuery = params.Encode()
	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrate := func(file string) {
		t.Helper()
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, string(data)); err != nil {
			t.Fatal(err)
		}
	}
	migrate("001_init.up.sql")
	migrate("001_init.up.sql")
	repo := NewPostgresRepository(db, 3*time.Second)
	svc := service.NewOrderService(repo)
	values, err := svc.List(ctx)
	if err != nil || len(values) != 0 {
		t.Fatal(values, err)
	}
	input := order.CreateOrderInput{Items: []order.Item{{Name: "A", Quantity: 2, Price: 100}, {Name: "B", Quantity: 1, Price: 50}}}
	value, err := svc.Create(ctx, input)
	if err != nil || value.TotalPrice != 250 || len(value.Items) != 2 || len(value.History) != 1 {
		t.Fatal(value, err)
	}
	got, err := svc.GetByID(ctx, value.ID)
	if err != nil || got.Status != order.StatusNew || len(got.Items) != 2 {
		t.Fatal(got, err)
	}
	if _, err = svc.GetByID(ctx, -1); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatal(err)
	}
	if _, err = svc.UpdateStatus(ctx, value.ID, order.StatusCompleted); !errors.Is(err, order.ErrInvalidStatusTransition) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.UpdateStatus(ctx, value.ID, order.StatusProcessing)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, order.ErrInvalidStatusTransition) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal(success, conflicts)
	}
	if _, err = svc.UpdateStatus(ctx, value.ID, order.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	history, err := svc.History(ctx, value.ID)
	if err != nil || len(history) != 3 || history[2].Status != order.StatusCompleted {
		t.Fatal(history, err)
	}
	bad := order.Order{TotalPrice: 100, Status: order.StatusNew, CreatedAt: time.Now(), Items: []order.Item{{Name: "good", Quantity: 1, Price: 100}, {Name: "bad", Quantity: 0, Price: 100}}}
	if _, err = repo.Create(ctx, bad); err == nil {
		t.Fatal("expected constraint error")
	}
	values, err = repo.List(ctx)
	if err != nil || len(values) != 1 {
		t.Fatal(values, err)
	}
	var itemCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM order_items").Scan(&itemCount); err != nil || itemCount != 2 {
		t.Fatal(itemCount, err)
	}
	invalid := got
	invalid.Status = order.StatusProcessing
	invalid.History = append(invalid.History, order.StatusChange{Status: "bad", ChangedAt: time.Now()})
	if _, err = repo.Update(ctx, invalid, order.StatusCompleted); err == nil {
		t.Fatal("expected history constraint failure")
	}
	got, err = repo.GetByID(ctx, value.ID)
	if err != nil || got.Status != order.StatusCompleted || len(got.History) != 3 {
		t.Fatal(got, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = repo.GetByID(cancelled, value.ID); err == nil {
		t.Fatal("expected cancellation")
	}
	migrate("001_init.down.sql")
	migrate("001_init.down.sql")
	migrate("001_init.up.sql")
	values, err = repo.List(ctx)
	if err != nil || len(values) != 0 {
		t.Fatal(values, err)
	}
}
