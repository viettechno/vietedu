import { QueryClient } from '@tanstack/react-query'
import { ApiError } from '../api/client'

/** Retries lost connections and server errors, never a refusal (4xx). */
export function shouldRetry(failures: number, error: Error) {
  const refused = error instanceof ApiError && error.status < 500
  return !refused && failures < 2
}

export const createQueryClient = () =>
  new QueryClient({
    // 'always': by default a query waits silently while the browser is offline;
    // failing instead lets the page say so and offer a retry.
    defaultOptions: { queries: { retry: shouldRetry, networkMode: 'always' } },
  })
