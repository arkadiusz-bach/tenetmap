// The checkout: address and delivery, then the order and the way to the payment gateway.
import { FormEvent, useState } from 'react'
import { ApiError, createOrder } from '../api/client'

// What the customer reads for each error code of POST /orders.
const messages: Record<string, string> = {
  empty_cart: 'Your cart is empty', // @logic error ErrEmptyCart msg="Your cart is empty"
  out_of_stock: 'A product is out of stock. Update your cart.', // @logic error ErrOutOfStock msg="A product is out of stock. Update your cart."
  payment_unavailable: 'Try paying again in a moment', // @logic error ErrGateway msg="Try paying again in a moment"
}

export function CheckoutPage() {
  const [address, setAddress] = useState('')
  const [delivery, setDelivery] = useState('courier')
  const [error, setError] = useState('')

  // @logic fn CheckoutPage.submit start=place-order
  async function submit(e: FormEvent) {
    // @logic from customer "Order and pay" s=1
    e.preventDefault()
    // @logic act "Address and delivery" s=2
    const body = { address, delivery }
    try {
      // @logic call "createOrder()" -> createOrder s=3
      const created = await createOrder(body)
      // @logic end ok "Redirect to the gateway" s=19
      window.location.assign(created.redirect_url)
    } catch (err) { // @logic catch
      // @logic end err "“{msg}”"
      setError(messages[(err as ApiError).code] ?? 'Something went wrong. Try again.')
    }
  }

  return (
    <form onSubmit={submit}>
      <input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="Address" />
      <select value={delivery} onChange={(e) => setDelivery(e.target.value)}>
        <option value="courier">Courier</option>
        <option value="locker">Parcel locker</option>
      </select>
      {error && <p role="alert">{error}</p>}
      <button type="submit">Order and pay</button>
    </form>
  )
}
