package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"sklep/api/orders"
	"sklep/api/payments"
)

const (
	selectCart    = `SELECT items FROM carts WHERE user_id = $1`
	insertOrder   = `INSERT INTO orders(user_id, status, total, address) VALUES ($1, 'new', $2, $3) RETURNING id`
	insertItem    = `INSERT INTO order_items(order_id, product_id, qty, price) VALUES ($1, $2, $3, $4)`
	deleteCart    = `DELETE FROM carts WHERE user_id = $1`
	insertPayment = `INSERT INTO payments(order_id, provider_id, status, amount) VALUES ($1, $2, 'pending', $3)`
	setStatus     = `UPDATE orders SET status = $2 WHERE id = $1`
)

// Repository holds the SQL of the shop's database.
type Repository struct {
	db *sql.DB
}

// @logic fn Repository.LoadCart
func (r *Repository) LoadCart(ctx context.Context, user orders.UserID) ([]orders.Item, error) {
	var raw []byte
	// @logic act "SELECT items FROM carts" s=7,8
	err := r.db.QueryRowContext(ctx, selectCart, user).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var items []orders.Item
	return items, json.Unmarshal(raw, &items)
}

// @logic fn Repository.InsertOrder
func (r *Repository) InsertOrder(ctx context.Context, t orders.Tx, o orders.Order) (orders.OrderID, error) {
	tx := t.(*sql.Tx)
	var id orders.OrderID
	// @logic act "INSERT orders" s=10
	err := tx.QueryRowContext(ctx, insertOrder, o.User, o.Total(), o.Address).Scan(&id)
	if err != nil {
		return 0, err
	}
	for _, it := range o.Items { // @logic act "INSERT order_items" s=11
		if _, err = tx.ExecContext(ctx, insertItem, id, it.ProductID, it.Qty, it.Price); err != nil {
			return 0, err
		}
	}
	// @logic act "DELETE carts" s=12
	_, err = tx.ExecContext(ctx, deleteCart, o.User)
	return id, err
}

// @logic fn Repository.InsertPayment
func (r *Repository) InsertPayment(ctx context.Context, p payments.Payment) error {
	// @logic act "INSERT payments" s=17
	_, err := r.db.ExecContext(ctx, insertPayment, p.Order, p.ProviderID, p.Amount)
	return err
}

// SetStatus sets the status of an order outside a transaction.
func (r *Repository) SetStatus(ctx context.Context, id orders.OrderID, status string) error {
	_, err := r.db.ExecContext(ctx, setStatus, id, status)
	return err
}
