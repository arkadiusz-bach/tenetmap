// The shop's repository: the checkout calls the payment gateway, whose code lives in another repository (../bramka).
package sklep

import (
	"bytes"
	"context"
	"errors"
	"net/http"
)

var ErrDeclined = errors.New("payment declined")

type Checkout struct {
	http *http.Client
	base string
}

// @logic fn Checkout.Pay start=platnosc
func (c *Checkout) Pay(ctx context.Context, body []byte) (string, error) {
	// @logic from klient "Płacę" s=1
	// @logic call "POST /v1/payments" -> "http:POST /v1/payments" s=2
	resp, err := c.http.Post(c.base+"/v1/payments", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	// An error answer of the gateway comes here: its raise across the repositories ends in this handler.
	if resp.StatusCode != http.StatusCreated { // @logic catch
		// @logic end err "„Płatność odrzucona” ({status})"
		return "", ErrDeclined
	}
	// @logic end ok "Przekierowanie do bramki" s=5
	return resp.Header.Get("Location"), nil
}
