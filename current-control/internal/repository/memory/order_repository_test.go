package memory

import (
	"context"
	"errors"
	"testing"

	"example.com/order-service/internal/order"
)

func TestRepository(t *testing.T) {
	ctx := context.Background()
	r := NewOrderRepository()
	values, err := r.List(ctx)
	if err != nil || len(values) != 0 {
		t.Fatal(values, err)
	}
	value, err := r.Create(ctx, order.Order{Status: order.StatusNew, Items: []order.Item{{Name: "A"}}, History: []order.StatusChange{{Status: order.StatusNew}}})
	if err != nil || value.ID != 1 {
		t.Fatal(value, err)
	}
	value.Items[0].Name = "changed"
	got, err := r.GetByID(ctx, value.ID)
	if err != nil || got.Items[0].Name != "A" {
		t.Fatal(got, err)
	}
	got.Status = order.StatusProcessing
	if _, err = r.Update(ctx, got, order.StatusNew); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Update(ctx, got, order.StatusNew); !errors.Is(err, order.ErrInvalidStatusTransition) {
		t.Fatal(err)
	}
	values, err = r.List(ctx)
	if err != nil || len(values) != 1 || values[0].Status != order.StatusProcessing {
		t.Fatal(values, err)
	}
	if _, err = r.GetByID(ctx, 99); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatal(err)
	}
	if _, err = r.Update(ctx, order.Order{ID: 99}, order.StatusNew); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = r.Create(cancelled, value); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = r.GetByID(cancelled, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = r.List(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = r.Update(cancelled, value, order.StatusNew); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
