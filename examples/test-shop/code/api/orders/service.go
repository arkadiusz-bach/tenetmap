package orders

import "context"

// Orders is what the handler can do with an order.
type Orders interface {
	Create(ctx context.Context, user UserID, in NewOrderIn) (Order, PaymentLink, error)
}

// Tx is one transaction of the database.
type Tx interface{}

// Store is the part of the repository the service uses (api/store).
type Store interface {
	LoadCart(ctx context.Context, user UserID) ([]Item, error)
	InsertOrder(ctx context.Context, tx Tx, o Order) (OrderID, error)
}

// Payments starts a payment of an order (api/payments).
type Payments interface {
	Start(ctx context.Context, o Order) (PaymentLink, error)
}

// OrderService holds the rules and the states of an order: new → paid → shipped.
type OrderService struct {
	repo   Store
	pay    Payments
	withTx func(ctx context.Context, fn func(tx Tx) error) error
}

// @logic fn OrderService.Create
func (s *OrderService) Create(ctx context.Context, user UserID, in NewOrderIn) (Order, PaymentLink, error) {
	// @logic call "Load the cart" -> Repository.LoadCart s=6
	items, err := s.repo.LoadCart(ctx, user)
	if err != nil {
		return Order{}, PaymentLink{}, err
	}
	// @logic if "cart empty?" then=yes else=no v="Empty cart"
	if len(items) == 0 {
		// @logic raise ErrEmptyCart "return ErrEmptyCart" s=20 up=21,22
		return Order{}, PaymentLink{}, ErrEmptyCart
	}
	// @logic act "New order"
	o := NewOrder(user, in.Address, in.Delivery)
	// @logic loop "for each item in the cart"
	for _, it := range items {
		// @logic if "product in stock?" then=no else=yes v="Out of stock"
		if it.Stock < it.Qty {
			// @logic raise ErrOutOfStock "return ErrOutOfStock" s=27 up=28,29
			return Order{}, PaymentLink{}, OutOfStock(it.ProductID)
		}
		// @logic act "Add the item"
		o.Add(it.ProductID, it.Qty, it.Price)
	}
	// @logic tx "transaction: withTx"
	err = s.withTx(ctx, func(tx Tx) error {
		// @logic call "Save the order" -> Repository.InsertOrder s=9
		o.ID, err = s.repo.InsertOrder(ctx, tx, o)
		return err
	})
	if err != nil {
		return Order{}, PaymentLink{}, err
	}
	// @logic call "Start the payment" -> PaymentService.Start s=13
	link, err := s.pay.Start(ctx, o)
	if err != nil {
		return Order{}, PaymentLink{}, err
	}
	return o, link, nil
}
