package memory

import (
	"context"
	"sort"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu     sync.RWMutex
	items  map[int64]order.Order
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{items: make(map[int64]order.Order), nextID: 1}
}

func copyOrder(value order.Order) order.Order {
	value.Items = append([]order.Item{}, value.Items...)
	value.History = append([]order.StatusChange{}, value.History...)
	return value
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}
	value.ID = r.nextID
	r.nextID++
	r.items[value.ID] = copyOrder(value)
	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}
	value, ok := r.items[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	return copyOrder(value), nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := make([]order.Order, 0, len(r.items))
	for _, value := range r.items {
		result = append(result, copyOrder(value))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order, previous order.Status) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return order.Order{}, err
	}
	existing, ok := r.items[value.ID]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	if existing.Status != previous {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	r.items[value.ID] = copyOrder(value)
	return value, nil
}
