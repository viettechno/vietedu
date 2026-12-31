import type { Subscription } from '../api/client'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import { endText, fullText, useSubscription } from '../lib/subscription'
import { money } from '../lib/tuition'
import { contact } from '../product'
import { Card, Loading, LoadError, Page, TextLink } from '../ui'

const studentsText = (limit: number | null) => (limit === null ? 'Không giới hạn học sinh' : `Tối đa ${limit} học sinh`)

export function SubscriptionPage() {
  const { organization_id: id, permissions } = useOrganization()
  const subscription = useSubscription()
  return (
    <Page title="Gói dịch vụ">
      {!permissions.includes('subscription.view') && <p>Chỉ chủ và quản trị xem được mục này.</p>}
      {subscription.isLoading && <Loading />}
      {subscription.isError && !subscription.data && (
        <LoadError error={subscription.error} retry={() => void subscription.refetch()} />
      )}
      {subscription.data && <Plans subscription={subscription.data} />}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function Plans({ subscription }: { subscription: Subscription }) {
  const { status, current, active_students: used, plans, features } = subscription
  const limit = current?.plan.student_limit ?? null
  const inUse = status === 'EXPIRED' ? null : current
  const notes = [endText(subscription, today()), fullText(subscription)].filter((line) => line !== null)

  return (
    <>
      <Card>
        <h2 className="text-lg font-semibold">{inUse ? inUse.plan.name : 'Không có gói đang dùng'}</h2>
        {inUse && (
          <p>
            Từ {showDate(inUse.first_day)} đến hết {showDate(inUse.last_day)}
          </p>
        )}
        {inUse && limit !== null ? (
          <div className="space-y-1">
            <p id="used">
              {used} trên {limit} học sinh
            </p>
            <progress
              aria-labelledby="used"
              value={Math.min(used, limit)}
              max={limit}
              className="h-3 w-full appearance-none overflow-hidden rounded-full bg-slate-200 [&::-moz-progress-bar]:bg-brand [&::-webkit-progress-bar]:bg-slate-200 [&::-webkit-progress-value]:bg-brand"
            />
          </div>
        ) : (
          <p>{used} học sinh</p>
        )}
        <p className="text-sm text-slate-600">Không tính em đã ngừng học. Em học nhiều lớp chỉ tính một lần.</p>
      </Card>
      {notes.map((note) => (
        <p key={note}>{note}</p>
      ))}

      <h2 className="text-lg font-semibold">Các gói</h2>
      <p>Gói nào cũng có hồ sơ học sinh, lớp và lịch học, điểm danh, học bù, học phí, mã QR, nhắc phí và công nợ.</p>
      <ul className="space-y-3">
        {plans.map((plan) => (
          <li key={plan.code}>
            <Card>
              <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <h3 className="font-semibold">
                  {plan.name}
                  {inUse?.plan.code === plan.code && <span className="font-normal text-brand"> (đang dùng)</span>}
                </h3>
                <p>
                  <strong>{money(plan.monthly_price)}</strong> mỗi tháng
                </p>
              </div>
              <p>{studentsText(plan.student_limit)}</p>
              <ul className="space-y-1">
                {features.map(({ code, name }) => {
                  const included = plan.features.includes(code)
                  return (
                    <li key={code} className={included ? '' : 'text-slate-600'}>
                      <span aria-hidden="true" className="inline-block w-6">
                        {included ? '✓' : '–'}
                      </span>
                      {included ? name : `Không có: ${name.charAt(0).toLowerCase()}${name.slice(1)}`}
                    </li>
                  )
                })}
              </ul>
            </Card>
          </li>
        ))}
      </ul>
      <Contact />
    </>
  )
}

function Contact() {
  const look = 'inline-flex min-h-11 items-center font-medium text-brand underline'
  return (
    <Card>
      <h2 className="text-lg font-semibold">Mua hoặc đổi gói</h2>
      <p>Nhắn Zalo, gọi điện hoặc gửi email cho chúng tôi, kèm tên trung tâm và gói bạn chọn.</p>
      <ul className="flex flex-wrap gap-x-6">
        <li>
          <a href={contact.zalo} target="_blank" rel="noreferrer" className={look}>
            Nhắn Zalo
          </a>
        </li>
        <li>
          <a href={`tel:${contact.phone}`} className={look}>
            Gọi {contact.phone}
          </a>
        </li>
        <li>
          <a href={`mailto:${contact.email}`} className={look}>
            {contact.email}
          </a>
        </li>
      </ul>
    </Card>
  )
}
