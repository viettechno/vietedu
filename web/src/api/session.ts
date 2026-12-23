import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getMe, logout, type Me, type Membership } from './client'

const meKey = ['me']

/** Another person's data must not stay cached on a shared phone. An invitation belongs to its link, not to a user. */
const isPersonal = ({ queryKey }: { queryKey: readonly unknown[] }) =>
  queryKey[0] !== 'me' && queryKey[0] !== 'invitation'

export const useMe = () =>
  useQuery({ queryKey: meKey, queryFn: ({ signal }) => getMe(signal), staleTime: 60_000, refetchOnWindowFocus: true })

/** Stores the answer of a request that signs someone in. */
export function useSignIn() {
  const client = useQueryClient()
  return async (me: Me) => {
    // An older answer still on its way would sign them out again.
    await client.cancelQueries({ queryKey: meKey })
    client.removeQueries({ predicate: isPersonal })
    client.setQueryData(meKey, me)
  }
}

export function useLogout() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: logout,
    onSuccess: async () => {
      await client.cancelQueries()
      client.removeQueries({ predicate: isPersonal })
      client.setQueryData(meKey, null)
    },
  })
}

/** Puts a new or changed organization into the list of the signed-in user. */
export function useStoreMembership() {
  const client = useQueryClient()
  return async (membership: Membership) => {
    await client.cancelQueries({ queryKey: meKey })
    client.setQueryData<Me | null>(
      meKey,
      (me) =>
        me && {
          ...me,
          memberships: [
            ...me.memberships.filter((m) => m.organization_id !== membership.organization_id),
            membership,
          ].sort((a, b) => a.organization_name.localeCompare(b.organization_name, 'vi')),
        },
    )
  }
}

export function useRefreshMe() {
  const client = useQueryClient()
  return () => client.invalidateQueries({ queryKey: meKey })
}
