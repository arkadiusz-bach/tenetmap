package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"shop/api/orders"
)

// PayClient is the HTTP client of the gateway, with a limit of 10 s.
type PayClient struct {
	http *http.Client
	base string
}

func NewPayClient(base string) *PayClient {
	return &PayClient{http: &http.Client{Timeout: 10 * time.Second}, base: base}
}

// @logic fn PayClient.CreatePayment
func (c *PayClient) CreatePayment(ctx context.Context, amount orders.Money, returnURL string) (Payment, error) {
	body, _ := json.Marshal(map[string]any{"amount": amount, "currency": "EUR", "return_url": returnURL})
	req, err := http.NewRequest(http.MethodPost, c.base+"/v1/payments", bytes.NewReader(body))
	if err != nil {
		return Payment{}, err
	}
	// @logic act "POST /v1/payments, 10 s limit" s=14
	resp, err := c.http.Do(req.WithContext(ctx))
	// @logic if "response within 10 s?" then=no else=yes v="Gateway not responding" s=15
	if errors.Is(err, context.DeadlineExceeded) {
		// @logic raise ErrGateway up=25,26
		return Payment{}, orders.ErrGateway
	}
	if err != nil {
		return Payment{}, err
	}
	defer resp.Body.Close()
	var p Payment
	err = json.NewDecoder(resp.Body).Decode(&p)
	return p, err
}
