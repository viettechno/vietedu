import { useQuery } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router-dom'
import { showDate } from '../../src/lib/students'
import { Loading, LoadError, Page, Select } from '../../src/ui'
import { listSubscriptions, type SubscriptionState } from '../client'
import { subscriptionStateNames } from '../messages'

const states = Object.keys(subscriptionStateNames) as SubscriptionState[]

/** Whom to call before or after their plan ends. */
export function SubscriptionsPage() {
  const [query, setQuery] = useSearchParams()
  const state = states.find((one) => one === query.get('loai')) ?? 'ENDING'
  const found = useQuery({
    queryKey: ['subscriptions', state],
    queryFn: ({ signal }) => listSubscriptions(state, signal),
  })

  return (
    <Page title="Gói sắp hết hạn">
      <p>Không gồm nơi đã có gói kế tiếp. Mở từng nơi để xem hoặc bật gói.</p>
      <Select
        label="Xem"
        id="state"
        value={state}
        onChange={(event) => setQuery({ loai: event.target.value }, { replace: true })}
      >
        {states.map((one) => (
          <option key={one} value={one}>
            {subscriptionStateNames[one]}
          </option>
        ))}
      </Select>
      {found.isPending && <Loading />}
      {found.isError && <LoadError error={found.error} retry={() => void found.refetch()} />}
      {found.data && (
        <>
          <p className="text-sm text-slate-600" role="status">
            {found.data.total === 0
              ? 'Không có nơi nào.'
              : found.data.total > found.data.subscriptions.length
                ? `Có ${found.data.total} nơi, đang hiện ${found.data.subscriptions.length} nơi đầu.`
                : `Có ${found.data.total} nơi.`}
          </p>
          <ul className="divide-y divide-slate-200">
            {found.data.subscriptions.map((one) => (
              <li key={one.organization.id}>
                <Link
                  to={`/trung-tam/${one.organization.id}`}
                  className="flex min-h-14 items-center justify-between gap-3 py-2 hover:bg-slate-50"
                >
                  <span className="min-w-0">
                    <span className="block font-semibold break-words">{one.organization.name}</span>
                    <span className="block text-sm text-slate-600">
                      {one.last_day ? `${one.plan_name}, đến hết ${showDate(one.last_day)}` : 'Chưa từng có gói'}
                    </span>
                  </span>
                  <span className="text-right text-sm">
                    {one.active_students}
                    {one.student_limit !== null && `/${one.student_limit}`} học sinh
                    {one.organization.suspended_at && <span className="block text-red-700">Đang tạm khóa</span>}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </Page>
  )
}
