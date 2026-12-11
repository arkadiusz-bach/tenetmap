// The shared HTTP client of the shop's page: adds the session token, turns error answers into ApiError.

export type NewOrder = { address: string; delivery: string }
export type Created = { order_id: number; redirect_url: string }

export class ApiError extends Error {
  constructor(public status: number, public code: string) {
    super(code)
  }
}

function session(): Record<string, string> {
  const token = localStorage.getItem('session') ?? ''
  return { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' }
}

// @logic fn createOrder
export async function createOrder(body: NewOrder): Promise<Created> {
  // @logic call "POST /orders" -> "http:POST /orders" s=4
  const res = await fetch('/api/orders', { method: 'POST', headers: session(), body: JSON.stringify(body) })
  if (!res.ok) { // @logic ignore: the handler's error answer, drawn where the handler gives it
    throw new ApiError(res.status, (await res.json()).error)
  }
  return res.json()
}
