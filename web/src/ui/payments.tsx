import { useState } from 'react'
import {
  decidePayment,
  type OpenStatement,
  type Payment,
  type PaymentDecision,
  type PaymentMethod,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { dayOf, describePayment, paymentMethodNames, paymentStatusNames, useCanConfirm } from '../lib/payments'
import { today } from '../lib/students'
import { chargeName, chargeOf, dueText, money, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, Field, Select } from '.'
import { StudentLine } from './tuition'

/** What a statement still asks for. */
export function StatementSummary({ statement }: { statement: OpenStatement }) {
  return (
    <>
      <div>
        <p className="font-semibold">Còn phải đóng {money(statement.owed)}</p>
        <p className={statement.overdue > 0 ? 'font-medium text-red-700' : 'text-sm text-slate-600'}>
          {dueText(statement.due_on)}
          {statement.overdue > 0 && `, quá hạn ${money(statement.overdue)}`}
        </p>
      </div>
      <ul className="text-sm break-words text-slate-600">
        {statement.charges.map((charge, at) => (
          <li key={at}>
            {chargeName(charge)}, {chargeOf(charge)}: {money(charge.owed)}
          </li>
        ))}
      </ul>
      <p className="text-sm text-slate-600">
        {statement.reminded_at ? `Đã mở tin để gửi ngày ${dayOf(statement.reminded_at)}.` : 'Chưa nhắc.'}
      </p>
    </>
  )
}

export function MethodSelect({ initial = 'BANK_TRANSFER' }: { initial?: PaymentMethod }) {
  return (
    <Select label="Hình thức" id="method" name="method" defaultValue={initial}>
      {Object.entries(paymentMethodNames).map(([method, name]) => (
        <option key={method} value={method}>
          {name}
        </option>
      ))}
    </Select>
  )
}

/** How and when the money came. */
export function ReceivedFields({ error }: { error: Error | null }) {
  return (
    <>
      <MethodSelect />
      <Field
        label="Ngày nhận tiền"
        name="received_on"
        type="date"
        required
        max={today()}
        defaultValue={today()}
        error={error}
      />
    </>
  )
}

export function PaymentCard({ payment, named = false }: { payment: Payment; named?: boolean }) {
  const canConfirm = useCanConfirm()
  // What the form was opened for: dropping a pending payment never turns into reversing one confirmed meanwhile.
  const [asked, setAsked] = useState<PaymentDecision | null>(null)
  const decide = useTuitionChange(
    (id, { action, reason }: { action: PaymentDecision; reason: string }) =>
      decidePayment(id, payment.id, { action, reason }),
    () => setAsked(null),
  )
  const pending = payment.status === 'PENDING'
  const action = pending ? 'REJECT' : 'REVERSE'
  const closing = asked === action
  const canClose = pending ? canConfirm || payment.mine : payment.status === 'CONFIRMED' && canConfirm
  const what = `${money(payment.amount)} của ${payment.full_name}`
  return (
    <Card>
      {named && <StudentLine student={payment} to="thu-tien" />}
      <div>
        <p className="flex flex-wrap justify-between gap-x-3 font-semibold">
          <span>{money(payment.amount)}</span>
          <span
            className={pending ? 'text-amber-800' : payment.status === 'CONFIRMED' ? 'text-brand' : 'text-slate-600'}
          >
            {paymentStatusNames[payment.status]}
          </span>
        </p>
        <p className="text-sm break-words text-slate-600">{describePayment(payment)}</p>
        <p className="text-sm break-words text-slate-600">
          {payment.recorded_by} ghi
          {payment.confirmed_by && `, ${payment.confirmed_by} xác nhận`}
        </p>
        {payment.closed_by && (
          <p className="text-sm break-words text-slate-600">
            {payment.closed_by} {pending || payment.status === 'REJECTED' ? 'bỏ' : 'hủy'}. Lý do:{' '}
            {payment.closed_reason}
          </p>
        )}
      </div>
      {closing ? (
        <form className="space-y-3" onSubmit={onSubmit((value) => decide.mutate({ action, reason: value('reason') }))}>
          <p>
            {pending
              ? 'Khoản này sẽ không được tính nữa.'
              : 'Em sẽ nợ lại số tiền này. Số dư có từ khoản này cũng mất, kể cả phần đã trừ vào khoản khác.'}
          </p>
          <Field label="Lý do" name="reason" autoComplete="off" required maxLength={200} error={decide.error} />
          <ErrorNote error={decide.error} fields={['reason']} />
          <div className="grid grid-cols-2 gap-3">
            <Button type="submit" look="danger" busy={decide.isPending}>
              {pending ? 'Bỏ khoản này' : 'Hủy xác nhận'}
            </Button>
            <Button
              look="plain"
              onClick={() => {
                setAsked(null)
                decide.reset()
              }}
            >
              Để nguyên
            </Button>
          </div>
        </form>
      ) : (
        <>
          <ErrorNote error={decide.error} />
          <div className="flex flex-wrap gap-3 empty:hidden">
            {pending && canConfirm && (
              <Button
                busy={decide.isPending}
                aria-label={`Đã nhận ${what}`}
                onClick={() => decide.mutate({ action: 'CONFIRM', reason: '' })}
              >
                Đã nhận tiền
              </Button>
            )}
            {canClose && (
              <Button
                look="plain"
                disabled={decide.isPending}
                aria-label={`${pending ? 'Bỏ' : 'Hủy xác nhận'} ${what}`}
                onClick={() => setAsked(action)}
              >
                {pending ? 'Bỏ' : 'Hủy xác nhận'}
              </Button>
            )}
          </div>
        </>
      )}
    </Card>
  )
}
