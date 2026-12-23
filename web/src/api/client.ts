import type { paths } from './schema'

export type Readiness = paths['/readyz']['get']['responses'][200]['content']['application/json']

/** The server answered with an error status. */
export class ApiError extends Error {
  readonly status: number

  constructor(status: number) {
    super(`API returned ${status}`)
    this.name = 'ApiError'
    this.status = status
  }
}

async function get<T>(path: keyof paths, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  if (!response.ok) throw new ApiError(response.status)
  return (await response.json()) as T
}

export const getReadiness = (signal?: AbortSignal) => get<Readiness>('/readyz', signal)
