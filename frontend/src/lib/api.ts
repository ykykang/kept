import { localizeError } from '@/lib/api-errors'

export class ApiError extends Error {
  status: number
  expired: boolean
  constructor(message: string, status: number, expired = false) {
    super(message)
    this.status = status
    this.expired = expired
  }
}

let onUnauthorized: () => void = () => {}
export const setUnauthorizedHandler = (fn: () => void) => { onUnauthorized = fn }

// a 401 on this endpoint does not mean the session expired (wrong password, etc.)
const NO_REDIRECT = ['/api/auth/login', '/api/auth/register', '/api/auth/me', '/api/auth/password', '/api/auth/account']

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  if (method !== 'GET') headers['X-Requested-With'] = 'keuangan'
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  let res: Response
  try {
    res = await fetch(path, {
      method, headers, credentials: 'same-origin',
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError('Tidak dapat terhubung ke server.', 0)
  }
  if (res.status === 204) return undefined as T
  let data: any = null
  try { data = await res.json() } catch { /* empty body */ }
  if (!res.ok) {
    const expired = res.status === 401 && !NO_REDIRECT.includes(path)
    if (expired) onUnauthorized()
    throw new ApiError(localizeError(data?.error || `Error ${res.status}`), res.status, expired)
  }
  return data as T
}
