import { useOrganization } from '../lib/organization'
import { today } from '../lib/students'
import { endText, fullText, useSubscription } from '../lib/subscription'
import { TextLink } from '.'

/** Reminds the owner and administrators that their plan is about to end or to be full. */
export function PlanReminder() {
  const { organization_id: id } = useOrganization()
  const { data } = useSubscription()
  const lines = data ? [endText(data, today(), 14), fullText(data)].filter((line) => line !== null) : []
  if (lines.length === 0) return null
  return (
    <div role="status" className="space-y-1 rounded-lg bg-amber-50 px-3 pt-3 text-amber-950">
      {lines.map((line) => (
        <p key={line}>{line}</p>
      ))}
      <TextLink to={`/noi-day/${id}/goi-dich-vu`}>Xem gói dịch vụ</TextLink>
    </div>
  )
}
