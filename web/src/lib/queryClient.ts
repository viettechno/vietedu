import { QueryClient } from '@tanstack/react-query'
import { ApiError } from '../api/client'

/** Retries lost connections and server errors, never a refusal (4xx). */
export function shouldRetry(failures: number, error: Error) {
  const refused = error instanceof ApiError && error.status < 500
  return !refused && failures < 2
}

export const createQueryClient = () => new QueryClient({ defaultOptions: { queries: { retry: shouldRetry } } })
