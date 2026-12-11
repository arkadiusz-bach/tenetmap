package payments

import (
	"context"

	"shop/api/orders"
)

// Payment is a payment of an order at the gateway.
type Payment struct {
	Order      orders.OrderID
	ProviderID string
	Amount     orders.Money
	URL        string
}

// Gateway is the payment gateway as the service sees it.
type Gateway interface {
	CreatePayment(ctx context.Context, amount orders.Money, returnURL string) (Payment, error)
}

// Store is the part of the repository payments use (api/store).
type Store interface {
	InsertPayment(ctx context.Context, p Payment) error
	SetStatus(ctx context.Context, id orders.OrderID, status string) error
}

// PaymentService talks to the gateway: start, confirmation from the webhook, refund.
type PaymentService struct {
	gw   Gateway
	repo Store
}

// @logic fn PaymentService.Start
func (s *PaymentService) Start(ctx context.Context, o orders.Order) (orders.PaymentLink, error) {
	// @logic call "Create the payment at the gateway" -> PayClient.CreatePayment s=14
	p, err := s.gw.CreatePayment(ctx, o.Total(), returnURL(o))
	if err != nil { // @logic catch
		// @logic act "status = payment_failed" s=23,24
		_ = s.repo.SetStatus(ctx, o.ID, "payment_failed")
		return orders.PaymentLink{}, err
	}
	p.Order = o.ID
	// @logic call "Save the payment" -> Repository.InsertPayment s=16
	err = s.repo.InsertPayment(ctx, p)
	return orders.PaymentLink{URL: p.URL}, err
}

func returnURL(o orders.Order) string { return "https://shop.example/orders/" + itoa(int64(o.ID)) }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
