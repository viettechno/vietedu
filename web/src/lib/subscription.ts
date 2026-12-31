import { useQuery } from '@tanstack/react-query'
import { getSubscription, type Subscription } from '../api/client'
import { addDays } from './dates'
import { useOrganization } from './organization'
import { showDate } from './students'

/** The service plan, for those who may see it. */
export function useSubscription() {
  const { organization_id: id, permissions } = useOrganization()
  return useQuery({
    queryKey: ['subscription', id],
    queryFn: ({ signal }) => getSubscription(id, signal),
    enabled: permissions.includes('subscription.view'),
  })
}

const still = 'Điểm danh và thu học phí vẫn làm được.'
const blocked = 'không thêm được học sinh, lớp và ghi danh mới'

/** What to say about the end of the plan: always once it ended, before that within its last `days`. */
export function endText(
  { status, current, limited_from, next }: Subscription,
  today: string,
  days = Infinity,
): string | null {
  // A plan that starts by then leaves no day without new students.
  const covered = next !== null && limited_from !== null && next.first_day <= limited_from
  const follows = next && `Gói ${next.plan.name} bắt đầu từ ${showDate(next.first_day)}.`
  if (status === 'EXPIRED')
    return `${current ? 'Gói dịch vụ đã hết hạn' : 'Nơi này chưa có gói dịch vụ'} nên ${blocked}. ${still}${follows ? ` ${follows}` : ''}`
  if (!current || !limited_from) return null
  if (covered) return days === Infinity ? follows : null
  if (status === 'GRACE')
    return `Gói ${current.plan.name} đã hết hạn ngày ${showDate(current.last_day)}. Từ ${showDate(limited_from)} sẽ ${blocked}. ${still}${follows ? ` ${follows}` : ''}`
  // The last day itself is one of the days left.
  if (days !== Infinity && current.last_day >= addDays(today, days)) return null
  return `Gói ${current.plan.name} dùng đến hết ngày ${showDate(current.last_day)}. ${follows ? `${follows} Trong khoảng trống,` : 'Nếu chưa có gói mới,'} từ ${showDate(limited_from)} sẽ ${blocked}. ${still}`
}

/** What to say once nine tenths of the students that the plan allows are there. */
export function fullText({ status, current, active_students: used }: Subscription): string | null {
  const limit = current?.plan.student_limit
  if (status === 'EXPIRED' || !limit || used < limit * 0.9) return null
  return `Đang có ${used} học sinh, gói ${current.plan.name} cho tối đa ${limit}.`
}
