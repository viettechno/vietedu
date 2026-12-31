import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError } from '../../src/api/client'
import { onSubmit } from '../../src/lib/forms'
import { showDate } from '../../src/lib/students'
import { money } from '../../src/lib/tuition'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Notice, SaveButtons, Select } from '../../src/ui'
import { addPeriod, listPeriods, listPlans, stopPeriod, type PlanHistory, type PlanPeriod } from '../client'
import { periodKindNames, periodStateNames, planStatusNames } from '../messages'
import { ReasonField, Section } from '../ui'

/** Turns the plans of a place on and off. `open` is 'plan' for the form of a new plan, or the period to stop. */
export function PlanSection({
  id,
  open,
  setOpen,
}: {
  id: string
  open: string | null
  setOpen: (open: string | null) => void
}) {
  const client = useQueryClient()
  const key = ['organization', id, 'periods']
  const history = useQuery({ queryKey: key, queryFn: ({ signal }) => listPeriods(id, signal) })
  const settle = (changed: PlanHistory) => {
    client.setQueryData(key, changed)
    void client.invalidateQueries({ queryKey: ['subscriptions'] })
    setOpen(null)
  }
  const add = useMutation({
    mutationFn: (body: Parameters<typeof addPeriod>[1]) => addPeriod(id, body),
    onSuccess: settle,
  })
  const stop = useMutation({
    mutationFn: ({ period, reason }: { period: string; reason: string }) => stopPeriod(id, period, { reason }),
    onSuccess: settle,
    onError: (error) => {
      // A colleague was faster: show what they left.
      if (error instanceof ApiError && error.status === 409) {
        setOpen(null)
        void client.invalidateQueries({ queryKey: key })
      }
    },
  })

  const show = (what: string) => {
    add.reset()
    stop.reset()
    setOpen(what)
  }

  if (history.isPending) return <Loading />
  if (!history.data) return <LoadError error={history.error} retry={() => void history.refetch()} />

  const { status, active_students: students, student_limit: limit, limited_from, free_from, periods } = history.data

  return (
    <Section title="Gói dịch vụ">
      <p>
        <strong>{periods.length === 0 ? 'Chưa từng có gói' : planStatusNames[status]}</strong>.{' '}
        {limit === null ? `${students} học sinh đang học.` : `${students} trên ${limit} học sinh.`}
        {status !== 'EXPIRED' &&
          limited_from &&
          !periods.some(({ state, first_day }) => state === 'PLANNED' && first_day <= limited_from) &&
          ` Từ ${showDate(limited_from)} không thêm được học sinh nếu chưa có gói mới.`}
      </p>
      {add.isSuccess && open === null && <Notice>Đã bật gói.</Notice>}
      {stop.isSuccess && open === null && <Notice>Đã dừng gói.</Notice>}
      {open === null && <ErrorNote error={stop.error} />}
      <ul className="space-y-3">
        {periods.map((period) => (
          <li key={period.id}>
            <Card>
              <PeriodLine period={period} />
              {(period.state === 'CURRENT' || period.state === 'PLANNED') &&
                (open === period.id ? (
                  <form
                    className="space-y-4"
                    onSubmit={onSubmit((value) => stop.mutate({ period: period.id, reason: value('reason') }))}
                  >
                    <p>
                      {period.state === 'CURRENT'
                        ? 'Gói dừng ngay và không có 14 ngày dùng thêm. Muốn đổi gói thì bật gói mới từ hôm nay ngay sau khi dừng.'
                        : 'Gói này sẽ không bắt đầu nữa.'}{' '}
                      Không mở lại được, chỉ bật gói mới.
                    </p>
                    <ReasonField hint="Được ghi vào nhật ký nội bộ." error={stop.error} />
                    <ErrorNote error={stop.error} fields={['reason']} />
                    <div className="flex flex-wrap gap-3">
                      <Button type="submit" look="danger" busy={stop.isPending}>
                        Dừng gói
                      </Button>
                      <Button look="plain" onClick={() => setOpen(null)}>
                        Hủy
                      </Button>
                    </div>
                  </form>
                ) : (
                  <Button look="plain" onClick={() => show(period.id)}>
                    Dừng gói…
                  </Button>
                ))}
            </Card>
          </li>
        ))}
      </ul>
      {open === 'plan' ? (
        <AddPlan
          firstDay={free_from}
          busy={add.isPending}
          error={add.error}
          submit={add.mutate}
          close={() => setOpen(null)}
        />
      ) : (
        <Button onClick={() => show('plan')}>Bật gói…</Button>
      )}
    </Section>
  )
}

function PeriodLine({ period }: { period: PlanPeriod }) {
  return (
    <div>
      <p className="font-semibold">
        {period.plan_name}, {periodKindNames[period.kind].toLowerCase()}
      </p>
      <p className="text-sm text-slate-600">
        {showDate(period.first_day)} đến hết {showDate(period.last_day)}. {periodStateNames[period.state]}.
      </p>
    </div>
  )
}

function AddPlan({
  firstDay,
  busy,
  error,
  submit,
  close,
}: {
  firstDay: string
  busy: boolean
  error: Error | null
  submit: (body: Parameters<typeof addPeriod>[1]) => void
  close: () => void
}) {
  const list = useQuery({ queryKey: ['plans'], queryFn: ({ signal }) => listPlans(signal) })

  if (list.isPending) return <Loading />
  if (!list.data) return <LoadError error={list.error} retry={() => void list.refetch()} />

  return (
    <Card>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          submit({
            plan_id: value('plan_id'),
            kind: value('kind') === 'GRANT' ? 'GRANT' : 'PAID',
            first_day: value('first_day'),
            months: Number(value('months')),
            reason: value('reason'),
          }),
        )}
      >
        <Select label="Gói" id="plan_id" name="plan_id" defaultValue={list.data.plans.find((one) => one.on_sale)?.id}>
          {list.data.plans.map((plan) => (
            <option key={plan.id} value={plan.id}>
              {plan.name}: {plan.student_limit === null ? 'không giới hạn' : `${plan.student_limit} học sinh`},{' '}
              {plan.monthly_price === 0 ? 'miễn phí' : `${money(plan.monthly_price)}/tháng`}
            </option>
          ))}
        </Select>
        <Select label="Hình thức" id="kind" name="kind">
          <option value="PAID">{periodKindNames.PAID}</option>
          <option value="GRANT">{periodKindNames.GRANT}</option>
        </Select>
        <Field
          label="Ngày bắt đầu"
          name="first_day"
          type="date"
          required
          defaultValue={firstDay}
          hint="Đã chọn sẵn ngày đầu chưa có gói. Chọn hôm nay thì dùng được ngay."
          error={error}
        />
        <Field
          label="Số tháng"
          name="months"
          type="number"
          inputMode="numeric"
          required
          min={1}
          max={36}
          defaultValue={1}
          error={error}
        />
        <ReasonField hint="Ví dụ: khách chuyển khoản ngày 05/03. Được ghi vào nhật ký nội bộ." error={error} />
        <ErrorNote error={error} fields={['first_day', 'months', 'reason']} />
        <SaveButtons busy={busy} close={close} />
      </form>
    </Card>
  )
}
