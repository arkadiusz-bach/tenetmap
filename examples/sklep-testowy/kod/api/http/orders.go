package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"sklep/api/orders"
)

type created struct {
	Order       orders.OrderID `json:"order_id"`
	RedirectURL string         `json:"redirect_url"`
}

// OrderHandler serves /orders: decodes, calls the service, encodes the answer.
type OrderHandler struct {
	svc orders.Orders
}

// @logic fn OrderHandler.Create start=zamowienie
func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	user := userOf(r)
	// @logic act "Odczytaj i sprawdź ciało" s=4
	in, err := decodeOrder(r)
	// @logic if "ciało poprawne?" then=nie else=tak
	if err != nil {
		// @logic end err "400 Bad Request"
		writeError(w, err)
		return
	}
	// @logic call "Utwórz zamówienie" -> OrderService.Create s=5
	order, link, err := h.svc.Create(r.Context(), user, in)
	if err != nil { // @logic catch
		// @logic act "writeError → {status}"
		writeError(w, err)
		// @logic end err "{status} {code}"
		return
	}
	// @logic act "201 + redirect_url" s=18
	writeJSON(w, http.StatusCreated, created{order.ID, link.URL})
	// @logic end ok "201 Created" s=19
}

func decodeOrder(r *http.Request) (orders.NewOrderIn, error) {
	var in orders.NewOrderIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return in, err
	}
	if in.Address == "" {
		return in, errors.New("address required")
	}
	return in, nil
}

// writeError turns the errors of the service into HTTP codes.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, orders.ErrEmptyCart): // @logic error ErrEmptyCart status=422 code=empty_cart
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "empty_cart"})
	case errors.Is(err, orders.ErrOutOfStock): // @logic error ErrOutOfStock status=409 code=out_of_stock
		writeJSON(w, http.StatusConflict, map[string]string{"error": "out_of_stock"})
	case errors.Is(err, orders.ErrGateway): // @logic error ErrGateway status=502 code=payment_unavailable
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "payment_unavailable"})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func userOf(r *http.Request) orders.UserID { return 1 }
