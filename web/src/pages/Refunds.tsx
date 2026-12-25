import { useState } from 'react'
import { refundCredit, reverseRefund, type PaymentMethod, type StudentPayments } from '../api/client'
import { onSubmit } from '../lib/forms'
import { describeRefund, useCanRefund } from '../lib/payments'
import { today } from '../lib/students'
import { money, readMoney, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, Field } from '../ui'
import { MethodSelect } from '../ui/payments'
import { MoneyField } from '../ui/tuition'

/** Records credit that was handed back to the parent. */
export function RefundForm({ of, close }: { of: StudentPayments; close: () => void }) {
  // What the user has looked at, so that a colleague's refund is not repeated unseen.
  const [seen, setSeen] = useState(of.revision)
  const refund = useTuitionChange(
    (id, input: { amount: number; method: PaymentMethod; refunded_on: string; reason: string }) =>
      refundCredit(id, of.student_id, { ...input, revision: seen }),
    close,
  )
  const changed = !refund.isPending && of.revision !== seen
  return (
    <form
      className="space-y-4 rounded-xl border border-slate-300 p-4"
      onSubmit={onSubmit((value) =>
        refund.mutate({
          amount: readMoney(value('amount')),
          method: value('method') as PaymentMethod,
          refunded_on: value('refunded_on'),
          reason: value('reason'),
        }),
      )}
    >
      <h2 className="text-lg font-semibold">Hoàn tiền cho phụ huynh</h2>
      {of.owed > 0 && (
        <p className="font-medium text-amber-800">
          Em còn nợ {money(of.owed)}. Bạn có thể trừ số dư vào khoản nợ thay vì hoàn tiền.
        </p>
      )}
      <MoneyField
        key={of.credit}
        label="Số tiền hoàn"
        name="amount"
        required
        defaultAmount={of.credit}
        hint={`Nhiều nhất ${money(of.credit)}, là số dư của em.`}
        error={refund.error}
      />
      <MethodSelect initial="CASH" />
      <Field
        label="Ngày hoàn tiền"
        name="refunded_on"
        type="date"
        required
        max={today()}
        defaultValue={today()}
        error={refund.error}
      />
      <Field label="Lý do" name="reason" autoComplete="off" required maxLength={200} error={refund.error} />
      {changed ? (
        <div role="alert" className="space-y-3 rounded-lg bg-amber-50 p-3 text-amber-950">
          <p>Số liệu vừa có thay đổi, có thể người khác đã hoàn khoản này. Xem lại số dư và tiền đã hoàn.</p>
          <Button
            look="plain"
            onClick={() => {
              setSeen(of.revision)
              refund.reset()
            }}
          >
            Đã xem lại
          </Button>
        </div>
      ) : (
        <ErrorNote error={refund.error} fields={['amount', 'refunded_on', 'reason']} />
      )}
      <div className="grid grid-cols-2 gap-3">
        <Button type="submit" busy={refund.isPending} disabled={changed}>
          Đã trả tiền
        </Button>
        <Button look="plain" onClick={close}>
          Đóng
        </Button>
      </div>
    </form>
  )
}

export function RefundCard({ refund }: { refund: StudentPayments['refunds'][number] }) {
  const canRefund = useCanRefund()
  const [asked, setAsked] = useState(false)
  const undo = useTuitionChange(
    (id, reason: string) => reverseRefund(id, refund.id, { reason }),
    () => setAsked(false),
  )
  return (
    <Card>
      <div>
        <p className="flex flex-wrap justify-between gap-x-3 font-semibold">
          <span className={refund.reversed ? 'line-through' : ''}>{money(refund.amount)}</span>
          {refund.reversed && <span className="text-slate-600">Đã hủy</span>}
        </p>
        <p className="text-sm break-words text-slate-600">{describeRefund(refund)}</p>
        <p className="text-sm break-words text-slate-600">
          {refund.refunded_by} ghi. Lý do: {refund.reason}
        </p>
        {refund.reversed && (
          <p className="text-sm break-words text-slate-600">
            {refund.reversed_by} hủy. Lý do: {refund.reversed_reason}
          </p>
        )}
      </div>
      {asked && !refund.reversed ? (
        <form className="space-y-3" onSubmit={onSubmit((value) => undo.mutate(value('reason')))}>
          <p>Chỉ hủy khi ghi nhầm. {money(refund.amount)} sẽ trở lại số dư của em.</p>
          <Field label="Lý do" name="reason" autoComplete="off" required maxLength={200} error={undo.error} />
          <ErrorNote error={undo.error} fields={['reason']} />
          <div className="grid grid-cols-2 gap-3">
            <Button type="submit" look="danger" busy={undo.isPending}>
              Hủy hoàn tiền
            </Button>
            <Button
              look="plain"
              onClick={() => {
                setAsked(false)
                undo.reset()
              }}
            >
              Để nguyên
            </Button>
          </div>
        </form>
      ) : (
        canRefund &&
        !refund.reversed && (
          <Button
            look="plain"
            aria-label={`Hủy lần hoàn ${money(refund.amount)}, ${describeRefund(refund)}`}
            onClick={() => setAsked(true)}
          >
            Ghi nhầm
          </Button>
        )
      )}
    </Card>
  )
}
