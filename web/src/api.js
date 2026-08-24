const BASE = '/api/v1'

export function getToken() { return localStorage.getItem('token') || '' }
export function setToken(t) { localStorage.setItem('token', t) }
export function clearToken() { localStorage.removeItem('token') }

export async function api(path, opts = {}) {
  const res = await fetch(BASE + path, {
    headers: {
      'Content-Type': 'application/json',
      Authorization: 'Bearer ' + getToken(),
      ...opts.headers,
    },
    ...opts,
  })
  if (res.status === 401) {
    clearToken()
    window.location.href = '/login'
    throw new Error('unauthorized')
  }
  if (res.status === 204) return null
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.error || res.statusText)
  return data
}

export const get = (p) => api(p)
export const post = (p, body) => api(p, { method: 'POST', body: body ? JSON.stringify(body) : undefined })
export const patch = (p, body) => api(p, { method: 'PATCH', body: body ? JSON.stringify(body) : undefined })
export const del = (p) => api(p, { method: 'DELETE' })
