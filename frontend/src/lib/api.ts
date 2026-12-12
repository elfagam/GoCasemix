import type { ApiErrorEnvelope, ApiSuccessEnvelope, HealthResponse } from '@/types/casemix'

export const API_BASE_URL = '/api/v1'

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Record<string, unknown>

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Record<string, unknown>,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

function getCookieValue(name: string): string | null {
  if (typeof document === 'undefined') return null
  const match = document.cookie
    .split('; ')
    .find((row) => row.startsWith(`${name}=`))
  if (!match) return null
  return decodeURIComponent(match.split('=').slice(1).join('='))
}

function getCsrfToken(): string | null {
  return getCookieValue('csrf_token') ?? getCookieValue('XSRF-TOKEN')
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown
  query?: Record<string, string | number | boolean | null | undefined>
}

function buildUrl(
  path: string,
  query?: Record<string, string | number | boolean | null | undefined>,
): string {
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  const base = normalizedPath.startsWith(API_BASE_URL)
    ? normalizedPath
    : `${API_BASE_URL}${normalizedPath}`

  if (!query) return base

  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== '') {
      params.set(key, String(value))
    }
  }
  const qs = params.toString()
  return qs ? `${base}?${qs}` : base
}

export async function apiRequest<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const { body, query, headers: customHeaders, method = 'GET', ...rest } = options
  const upperMethod = method.toUpperCase()

  const headers = new Headers(customHeaders)
  headers.set('Accept', 'application/json')

  if (body !== undefined && !(body instanceof FormData)) {
    headers.set('Content-Type', 'application/json; charset=utf-8')
  }

  if (MUTATING_METHODS.has(upperMethod)) {
    const csrfToken = getCsrfToken()
    if (csrfToken && !headers.has('X-CSRF-Token')) {
      headers.set('X-CSRF-Token', csrfToken)
    }
  }

  const response = await fetch(buildUrl(path, query), {
    ...rest,
    method: upperMethod,
    credentials: 'include',
    headers,
    body:
      body === undefined
        ? undefined
        : body instanceof FormData
          ? body
          : JSON.stringify(body),
  })

  if (response.status === 204) {
    return undefined as T
  }

  const contentType = response.headers.get('content-type') ?? ''
  const isJson = contentType.includes('application/json')

  if (!response.ok) {
    if (isJson) {
      const errPayload = (await response.json().catch(() => null)) as ApiErrorEnvelope | null
      if (errPayload?.error) {
        throw new ApiError(
          response.status,
          errPayload.error.code || `HTTP_${response.status}`,
          errPayload.error.message || response.statusText,
          errPayload.error.details,
        )
      }
    }
    throw new ApiError(
      response.status,
      `HTTP_${response.status}`,
      response.statusText || 'Permintaan ke server gagal.',
    )
  }

  if (!isJson) {
    return (await response.text()) as unknown as T
  }

  return (await response.json()) as T
}

export function apiGet<T>(
  path: string,
  query?: RequestOptions['query'],
  options?: Omit<RequestOptions, 'method' | 'query' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'GET', query })
}

export function apiPost<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'POST', body })
}

export function apiPut<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PUT', body })
}

export function apiPatch<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PATCH', body })
}

export function apiDelete<T>(
  path: string,
  options?: Omit<RequestOptions, 'method'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'DELETE' })
}

export async function fetchHealth(): Promise<HealthResponse> {
  const res = await apiGet<HealthResponse | ApiSuccessEnvelope<HealthResponse>>('/health')
  if (res && typeof res === 'object' && 'data' in res && res.data) {
    return {
      ...res.data,
      enable_idrg: res.data.enable_idrg ?? res.meta?.enable_idrg,
    }
  }
  return res as HealthResponse
}
