import { useOwedMakeups } from '../lib/attendance'
import { useOrganization } from '../lib/organization'
import { TextLink } from '.'

/** Says that makeups were dropped because they could not take place, until someone has dealt with each. */
export function DroppedNotice() {
  const { organization_id: id } = useOrganization()
  const { data } = useOwedMakeups()
  if (!data || data.dropped === 0) return null
  return (
    <div role="status" className="rounded-lg bg-amber-50 px-3 pt-3 text-amber-950">
      <p>{data.dropped} lượt học bù đã bị bỏ. Hãy báo phụ huynh và xếp buổi khác nếu cần.</p>
      <TextLink to={`/noi-day/${id}/hoc-bu`}>Xem các em bị bỏ lượt bù</TextLink>
    </div>
  )
}
