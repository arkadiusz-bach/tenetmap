// The checkout: address and delivery, then the order and the way to the payment gateway.
import { FormEvent, useState } from 'react'
import { ApiError, createOrder } from '../api/client'

// What the client reads for each error code of POST /orders.
const messages: Record<string, string> = {
  empty_cart: 'Koszyk jest pusty', // @logic error ErrEmptyCart msg="Koszyk jest pusty"
  out_of_stock: 'Produktu zabrakło, popraw koszyk', // @logic error ErrOutOfStock msg="Produktu zabrakło, popraw koszyk"
  payment_unavailable: 'Spróbuj zapłacić za chwilę', // @logic error ErrGateway msg="Spróbuj zapłacić za chwilę"
}

export function CheckoutPage() {
  const [address, setAddress] = useState('')
  const [delivery, setDelivery] = useState('kurier')
  const [error, setError] = useState('')

  // @logic fn CheckoutPage.submit start=zamowienie
  async function submit(e: FormEvent) {
    // @logic from klient "Zamawiam i płacę" s=1
    e.preventDefault()
    // @logic act "Adres i dostawa" s=2
    const body = { address, delivery }
    try {
      // @logic call "createOrder()" -> createOrder s=3
      const created = await createOrder(body)
      // @logic end ok "Przekierowanie do bramki" s=19
      window.location.assign(created.redirect_url)
    } catch (err) { // @logic catch
      // @logic end err "„{msg}”"
      setError(messages[(err as ApiError).code] ?? 'Coś poszło nie tak, spróbuj ponownie')
    }
  }

  return (
    <form onSubmit={submit}>
      <input value={address} onChange={(e) => setAddress(e.target.value)} placeholder="Adres" />
      <select value={delivery} onChange={(e) => setDelivery(e.target.value)}>
        <option value="kurier">Kurier</option>
        <option value="paczkomat">Paczkomat</option>
      </select>
      {error && <p role="alert">{error}</p>}
      <button type="submit">Zamawiam i płacę</button>
    </form>
  )
}
