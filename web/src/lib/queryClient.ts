import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query'
import { ApiError, type ErrorCode } from '../api/client'

/** Retries lost connections and server errors, never a refusal (4xx). */
export function shouldRetry(failures: number, error: Error) {
  const refused = error instanceof ApiError && error.status < 500
  return !refused && failures < 2
}

const accessChanged: (ErrorCode | undefined)[] = ['unauthenticated', 'forbidden', 'not_found', 'organization_suspended']

export function createQueryClient() {
  // These refusals mean that what the page believes about the user is out of date:
  // the session ended, or their role changed. Asking again moves them where they belong.
  const onError = (error: Error) => {
    if (error instanceof ApiError && accessChanged.includes(error.code)) {
      void client.invalidateQueries({ queryKey: ['me'] })
    }
  }
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    // 'always': by default a query waits silently while the browser is offline;
    // failing instead lets the page say so and offer a retry.
    defaultOptions: { queries: { retry: shouldRetry, networkMode: 'always' }, mutations: { networkMode: 'always' } },
  })
  return client
}
