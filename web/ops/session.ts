import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getMe, logout, type Me, type Permission } from './client'

const meKey = ['me']
/** What the next person here must not find. A setup link belongs to whoever opened it, and looking again would spoil it. */
const isPersonal = ({ queryKey }: { queryKey: readonly unknown[] }) => queryKey[0] !== 'me' && queryKey[0] !== 'setup'

export const useMe = () =>
  useQuery({ queryKey: meKey, queryFn: ({ signal }) => getMe(signal), staleTime: 30_000, refetchOnWindowFocus: true })

/** Only decides what is shown. The server checks each request by itself. */
export function useCan() {
  const { data: me } = useMe()
  return (...permissions: Permission[]) => permissions.some((one) => me?.permissions.includes(one))
}

function useBecome() {
  const client = useQueryClient()
  return async (me: Me | null) => {
    // An older answer still on its way would undo this.
    await client.cancelQueries({ queryKey: meKey })
    client.removeQueries({ predicate: isPersonal })
    client.setQueryData(meKey, me)
  }
}

/** Stores the answer of a request that signs someone in. */
export const useSignIn = useBecome

export function useLogout() {
  const become = useBecome()
  return useMutation({ mutationFn: logout, onSuccess: () => become(null) })
}
