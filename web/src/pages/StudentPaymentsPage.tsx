import { useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  getStudentPayments,
  recordPayments,
  spendCredit,
  type PaymentMethod,
  type StudentPayments,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { useCanConfirm, useCanRefund } from '../lib/payments'
import { money, readMoney, useTuition, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, LinkButton, Loading, LoadError, Page, Select, TextLink } from '../ui'
import { RefundCard, RefundForm } from './Refunds'
import { PaymentCard, ReceivedFields, StatementSummary } from '../ui/payments'
import { MoneyField } from '../ui/tuition'

export function StudentPaymentsPage() {
  const { organization_id: id } = useOrganization()
  const { studentId = '' } = useParams()
  const [recording, setRecording] = useState(false)
  const [refunding, setRefunding] = useState(false)
  const canRefund = useCanRefund()
  const query = useTuition(['student-payments', studentId], (org, signal) => getStudentPayments(org, studentId, signal))
  const back = <TextLink to={`/noi-day/${id}/thu-tien`}>Thu tiền và nhắc phí</TextLink>

  if (query.isPending) return <Loading />
  if (!query.data) {
    return (
      <Page title="Không mở được">
        <LoadError error={query.error} retry={() => void query.refetch()} />
        {back}
      </Page>
    )
  }

  const of = query.data
  return (
    <Page title={`Thu tiền của ${of.full_name}`}>
      <Card>
        <p className="text-xl font-bold">{of.owed > 0 ? `Còn nợ ${money(of.owed)}` : 'Không còn nợ'}</p>
        {of.credit > 0 && <Credit of={of} />}
        {canRefund && of.credit > 0 && !recording && !refunding && (
          <Button look="plain" onClick={() => setRefunding(true)}>
            Hoàn tiền
          </Button>
        )}
      </Card>
      {refunding ? (
        <RefundForm of={of} close={() => setRefunding(false)} />
      ) : recording ? (
        <Record of={of} close={() => setRecording(false)} />
      ) : of.erased ? (
        <p>Thông tin của em đã được xóa, nên không ghi thêm tiền được.</p>
      ) : (
        <Button className="w-full" onClick={() => setRecording(true)}>
          Ghi tiền đã nhận
        </Button>
      )}
      {of.statements.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Phiếu còn phải thu</h2>
          <ul className="space-y-3">
            {of.statements.map((statement) => (
              <li key={statement.id}>
                <Card>
                  <StatementSummary statement={statement} />
                  <LinkButton
                    to={`/noi-day/${id}/thu-tien/${statement.id}`}
                    look="plain"
                    aria-label={`Nhắc phí ${money(statement.owed)}`}
                  >
                    Nhắc phí
                  </LinkButton>
                </Card>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Các khoản đã ghi</h2>
        {of.payments.length === 0 && <p>Chưa có khoản nào.</p>}
        <ul className="space-y-3">
          {of.payments.map((payment) => (
            <li key={payment.id}>
              <PaymentCard payment={payment} />
            </li>
          ))}
        </ul>
      </section>
      {of.refunds.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Tiền đã hoàn</h2>
          <ul className="space-y-3">
            {of.refunds.map((refund) => (
              <li key={refund.id}>
                <RefundCard refund={refund} />
              </li>
            ))}
          </ul>
        </section>
      )}
      {back}
    </Page>
  )
}

function Credit({ of }: { of: StudentPayments }) {
  const canConfirm = useCanConfirm()
  const use = useTuitionChange((id) => spendCredit(id, of.student_id, { revision: of.revision }))
  return (
    <>
      <p>Số dư {money(of.credit)}</p>
      <ErrorNote error={use.error} />
      {canConfirm && of.owed > 0 && (
        <Button look="plain" busy={use.isPending} onClick={() => use.mutate(undefined)}>
          Trừ {money(Math.min(of.credit, of.owed))} vào khoản còn nợ
        </Button>
      )}
    </>
  )
}

function Record({ of, close }: { of: StudentPayments; close: () => void }) {
  const canConfirm = useCanConfirm()
  const [statementId, setStatementId] = useState(of.statements[0]?.id ?? '')
  const statement = of.statements.find((one) => one.id === statementId)
  // What the user has looked at. Sending a newer one unseen would let them record what a colleague just did.
  const [seen, setSeen] = useState(of.revision)
  const pending = of.payments.filter((one) => one.status === 'PENDING').reduce((sum, one) => sum + one.amount, 0)
  const record = useTuitionChange(
    (id, input: { amount: number; method: PaymentMethod; received_on: string }) =>
      recordPayments(id, {
        confirmed: canConfirm,
        method: input.method,
        received_on: input.received_on,
        payments: [
          {
            student_id: of.student_id,
            statement_id: statement?.id ?? null,
            amount: input.amount,
            revision: seen,
          },
        ],
      }),
    close,
  )
  const changed = !record.isPending && of.revision !== seen
  return (
    <form
      className="space-y-4 rounded-xl border border-slate-300 p-4"
      onSubmit={onSubmit((value) =>
        record.mutate({
          amount: readMoney(value('amount')),
          method: value('method') as PaymentMethod,
          received_on: value('received_on'),
        }),
      )}
    >
      {pending > 0 && (
        <p className="font-medium text-amber-800">
          Đã có {money(pending)} chờ xác nhận. Chỉ ghi thêm nếu đây là lần đóng khác.
        </p>
      )}
      {of.statements.length > 0 && (
        <Select
          label="Đóng cho"
          id="statement"
          value={statement?.id ?? ''}
          onChange={(event) => setStatementId(event.target.value)}
        >
          {of.statements.map((one) => (
            <option key={one.id} value={one.id}>
              Phiếu {one.ref_code}, {money(one.owed)}
            </option>
          ))}
          <option value="">Không theo phiếu nào</option>
        </Select>
      )}
      <MoneyField
        // The amount suggested is never an old one.
        key={`${statement?.id} ${statement?.owed}`}
        label="Số tiền"
        name="amount"
        required
        defaultAmount={statement?.owed}
        hint="Đóng dư thì phần dư trả các khoản nợ khác, rồi vào số dư của em."
        error={record.error}
      />
      <ReceivedFields error={record.error} />
      {changed ? (
        <div role="alert" className="space-y-3 rounded-lg bg-amber-50 p-3 text-amber-950">
          <p>Số liệu vừa có thay đổi, có thể người khác đã ghi khoản này. Xem lại các khoản đã ghi ở dưới.</p>
          <Button
            look="plain"
            onClick={() => {
              setSeen(of.revision)
              record.reset()
            }}
          >
            Đã xem lại
          </Button>
        </div>
      ) : (
        <ErrorNote error={record.error} fields={['amount', 'received_on']} />
      )}
      {!canConfirm && <p>Khoản này chờ chủ hoặc kế toán xác nhận rồi mới trừ vào nợ.</p>}
      <div className="grid grid-cols-2 gap-3">
        <Button type="submit" busy={record.isPending} disabled={changed}>
          {canConfirm ? 'Đã nhận tiền' : 'Ghi lại'}
        </Button>
        <Button look="plain" onClick={close}>
          Hủy
        </Button>
      </div>
    </form>
  )
}
