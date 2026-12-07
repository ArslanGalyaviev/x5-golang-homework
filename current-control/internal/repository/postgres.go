package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"example.com/order-service/internal/order"
)

type PostgresRepository struct {
	db      *sql.DB
	timeout time.Duration
}

func NewPostgresRepository(db *sql.DB, timeout time.Duration) *PostgresRepository {
	return &PostgresRepository{db: db, timeout: timeout}
}

const selectOrders = `SELECT o.id, o.total_price, o.status, o.created_at,
 COALESCE((SELECT json_agg(json_build_object('name', i.name, 'quantity', i.quantity, 'price', i.price) ORDER BY i.id) FROM order_items i WHERE i.order_id = o.id), '[]'::json),
 COALESCE((SELECT json_agg(json_build_object('status', h.status, 'changed_at', h.changed_at) ORDER BY h.id) FROM order_status_history h WHERE h.order_id = o.id), '[]'::json)
 FROM orders o`

func scanOrder(row interface{ Scan(...any) error }) (order.Order, error) {
	var value order.Order
	var items, history []byte
	err := row.Scan(&value.ID, &value.TotalPrice, &value.Status, &value.CreatedAt, &items, &history)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	if err = json.Unmarshal(items, &value.Items); err != nil {
		return order.Order{}, err
	}
	if err = json.Unmarshal(history, &value.History); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *PostgresRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `INSERT INTO orders (total_price, status, created_at) VALUES ($1, $2, $3) RETURNING id`, value.TotalPrice, value.Status, value.CreatedAt).Scan(&value.ID)
	if err != nil {
		return order.Order{}, err
	}
	for _, item := range value.Items {
		_, err = tx.ExecContext(ctx, `INSERT INTO order_items (order_id, name, quantity, price) VALUES ($1, $2, $3, $4)`, value.ID, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, err
		}
	}
	for _, change := range value.History {
		_, err = tx.ExecContext(ctx, `INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)`, value.ID, change.Status, change.ChangedAt)
		if err != nil {
			return order.Order{}, err
		}
	}
	result, err := scanOrder(tx.QueryRowContext(ctx, selectOrders+` WHERE o.id = $1`, value.ID))
	if err != nil {
		return order.Order{}, err
	}
	if err = tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return result, nil
}

func (r *PostgresRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return scanOrder(r.db.QueryRowContext(ctx, selectOrders+` WHERE o.id = $1`, id))
}

func (r *PostgresRepository) List(ctx context.Context) ([]order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	rows, err := r.db.QueryContext(ctx, selectOrders+` ORDER BY o.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]order.Order, 0)
	for rows.Next() {
		value, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (r *PostgresRepository) Update(ctx context.Context, value order.Order, previous order.Status) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()
	var current order.Status
	err = tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, value.ID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	if current != previous {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	_, err = tx.ExecContext(ctx, `UPDATE orders SET status = $1 WHERE id = $2`, value.Status, value.ID)
	if err != nil {
		return order.Order{}, err
	}
	if len(value.History) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	change := value.History[len(value.History)-1]
	_, err = tx.ExecContext(ctx, `INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)`, value.ID, change.Status, change.ChangedAt)
	if err != nil {
		return order.Order{}, err
	}
	result, err := scanOrder(tx.QueryRowContext(ctx, selectOrders+` WHERE o.id = $1`, value.ID))
	if err != nil {
		return order.Order{}, err
	}
	if err = tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return result, nil
}
