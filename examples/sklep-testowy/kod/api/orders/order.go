package orders

import "errors"

type (
	UserID    int64
	OrderID   int64
	ProductID int64
	Money     int64
)

// Errors of the order service; the handler turns them into HTTP codes (api/http/orders.go, writeError).
var (
	ErrEmptyCart  = errors.New("empty cart")
	ErrOutOfStock = errors.New("out of stock")
	ErrGateway    = errors.New("payment gateway unavailable")
)

// OutOfStock is ErrOutOfStock for one product.
func OutOfStock(id ProductID) error { return &stockError{id} }

type stockError struct{ id ProductID }

func (e *stockError) Error() string { return "out of stock" }
func (e *stockError) Unwrap() error { return ErrOutOfStock }

type Item struct {
	ProductID ProductID
	Qty       int
	Stock     int
	Price     Money
}

type NewOrderIn struct {
	Address  string
	Delivery string
}

type Order struct {
	ID       OrderID
	User     UserID
	Address  string
	Delivery string
	Items    []Item
	Status   string
}

func NewOrder(user UserID, address, delivery string) Order {
	return Order{User: user, Address: address, Delivery: delivery, Status: "new"}
}

func (o *Order) Add(id ProductID, qty int, price Money) {
	o.Items = append(o.Items, Item{ProductID: id, Qty: qty, Price: price})
}

func (o Order) Total() Money {
	var t Money
	for _, it := range o.Items {
		t += it.Price * Money(it.Qty)
	}
	return t
}

type PaymentLink struct{ URL string }
