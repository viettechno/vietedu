import { useState } from 'react'
import {
  listOpenStatements,
  listPayments,
  recordPayments,
  type OpenStatement,
  type Payment,
  type PaymentMethod,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { dueSoon, useCanConfirm } from '../lib/payments'
import { today } from '../lib/students'
import { money, useTuition, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, LinkButton, Loading, LoadError, More, Notice, Page, Select, TextLink } from '../ui'
import { PaymentCard, ReceivedFields, StatementSummary } from '../ui/payments'
import { StudentLine } from '../ui/tuition'

const filters = {
  all: { name: 'Tất cả', fits: () => true },
  overdue: { name: 'Quá hạn', fits: (of: OpenStatement) => of.overdue > 0 },
  soon: { name: 'Đến hạn trong 7 ngày', fits: (of: OpenStatement) => dueSoon(of.due_on) },
  package: {
    name: 'Gói buổi',
    fits: (of: OpenStatement) => of.charges.some((charge) => charge.calculation.method === 'PACKAGE'),
  },
  unreminded: { name: 'Chưa nhắc', fits: (of: OpenStatement) => !of.reminded_at },
}

export function CollectPage() {
  const { organization_id: id } = useOrganization()
  const open = useTuition(['open'], listOpenStatements)
  const payments = useTuition(['payments'], listPayments)
  const failed = [open, payments].find((query) => query.isError && !query.data)
  return (
    <Page title="Thu tiền và nhắc phí">
      {failed?.error ? (
        <LoadError
          error={failed.error}
          retry={() => {
            void open.refetch()
            void payments.refetch()
          }}
        />
      ) : open.data && payments.data ? (
        <Collect open={open.data} payments={payments.data} />
      ) : (
        <Loading />
      )}
      <TextLink to={`/noi-day/${id}`}>Về trang chính</TextLink>
    </Page>
  )
}

function Collect({ open, payments }: { open: OpenStatement[]; payments: Payment[] }) {
  const canConfirm = useCanConfirm()
  const [filter, setFilter] = useState<keyof typeof filters>('all')
  const [chosen, setChosen] = useState<string[]>([])
  // As they were when the user pressed the button: if something changed since, the server refuses.
  const [receiving, setReceiving] = useState<OpenStatement[] | null>(null)
  const pending = payments.filter((payment) => payment.status === 'PENDING')
  const others = payments.filter((payment) => payment.status !== 'PENDING')
  const shown = open.filter(filters[filter].fits)
  // As many as one request takes. Only what can be seen, so that nobody confirms something hidden.
  const picked = shown.filter((of) => chosen.includes(version(of)) && of.pending === 0).slice(0, 100)

  if (receiving)
    return (
      <Receive
        picked={receiving}
        close={() => setReceiving(null)}
        done={() => {
          setReceiving(null)
          setChosen([])
        }}
      />
    )

  return (
    <>
      {pending.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Chờ xác nhận ({pending.length})</h2>
          <p>Xem app ngân hàng hoặc đếm tiền mặt rồi mới xác nhận.</p>
          <ul className="space-y-3">
            {pending.map((payment) => (
              <li key={payment.id}>
                <PaymentCard payment={payment} named />
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Còn phải thu ({open.length})</h2>
        <Select
          label="Lọc"
          id="filter"
          value={filter}
          onChange={(event) => setFilter(event.target.value as keyof typeof filters)}
        >
          {Object.entries(filters).map(([key, { name }]) => (
            <option key={key} value={key}>
              {name}
            </option>
          ))}
        </Select>
        {shown.length === 0 && <p>Không có phiếu nào.</p>}
        <ul className="space-y-3">
          {shown.map((of) => (
            <li key={of.id}>
              <Card>
                <StudentLine student={of} to="thu-tien" />
                <StatementSummary statement={of} />
                {of.credit > 0 && <p>Em có số dư {money(of.credit)}. Bấm tên em để trừ vào khoản còn nợ.</p>}
                {of.pending > 0 ? (
                  <p className="font-medium text-amber-800">Đã ghi {money(of.pending)}, chờ xác nhận.</p>
                ) : (
                  canConfirm && (
                    <label className="flex min-h-11 cursor-pointer items-center gap-3">
                      <input
                        type="checkbox"
                        className="size-5 shrink-0 accent-brand"
                        checked={chosen.includes(version(of))}
                        onChange={(event) =>
                          setChosen(
                            event.target.checked
                              ? [...chosen, version(of)]
                              : chosen.filter((one) => one !== version(of)),
                          )
                        }
                      />
                      <span>
                        <span className="sr-only">{of.full_name}: </span>Đã nhận đủ {money(of.owed)}
                      </span>
                    </label>
                  )
                )}
                <LinkButton to={of.id} look="plain" aria-label={`Nhắc phí ${of.full_name}, ${money(of.owed)}`}>
                  Nhắc phí
                </LinkButton>
              </Card>
            </li>
          ))}
        </ul>
        {picked.length > 0 && (
          <div className="sticky bottom-0 bg-white py-3">
            <Button className="w-full" onClick={() => setReceiving(picked)}>
              Xác nhận {picked.length} phiếu, {money(total(picked))}
            </Button>
          </div>
        )}
      </section>
      {others.length > 0 && (
        <More title="Các khoản gần đây">
          <ul className="space-y-3">
            {others.map((payment) => (
              <li key={payment.id}>
                <PaymentCard payment={payment} named />
              </li>
            ))}
          </ul>
        </More>
      )}
    </>
  )
}

/** Another one once a payment came in, so that a tick never stands for an amount nobody looked at. */
const version = (of: OpenStatement) => `${of.id} ${of.revision} ${of.owed}`

const total = (statements: OpenStatement[]) => statements.reduce((sum, of) => sum + of.owed, 0)

/** Confirms that several statements were paid in full. */
function Receive({ picked, close, done }: { picked: OpenStatement[]; close: () => void; done: () => void }) {
  const record = useTuitionChange(
    (id, { method, received_on }: { method: PaymentMethod; received_on: string }) =>
      recordPayments(id, {
        confirmed: true,
        method,
        received_on,
        payments: picked.map((of) => ({
          student_id: of.student_id,
          statement_id: of.id,
          amount: of.owed,
          revision: of.revision,
        })),
      }),
    done,
  )
  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        record.mutate({ method: value('method') as PaymentMethod, received_on: value('received_on') || today() }),
      )}
    >
      <Notice>Xác nhận {money(total(picked))} đã về. Các khoản này sẽ được ghi là đã đóng.</Notice>
      <ul className="space-y-1">
        {picked.map((of) => (
          <li key={of.id} className="flex justify-between gap-3">
            <span className="break-words">{of.full_name}</span>
            <span>{money(of.owed)}</span>
          </li>
        ))}
      </ul>
      <ReceivedFields error={record.error} />
      <ErrorNote error={record.error} fields={['received_on']} />
      <div className="grid grid-cols-2 gap-3">
        <Button type="submit" busy={record.isPending}>
          Đã nhận tiền
        </Button>
        <Button look="plain" onClick={close}>
          Quay lại
        </Button>
      </div>
    </form>
  )
}
