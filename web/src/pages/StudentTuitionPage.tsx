import { useState } from 'react'
import { useParams } from 'react-router-dom'
import { adjustCharge, getStudentTuition, type Charge, type StudentTuition } from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import {
  chargeName,
  chargeOf,
  describeOpening,
  describeSessionsLeft,
  dueText,
  explain,
  money,
  readMoney,
  useTuition,
  useTuitionChange,
} from '../lib/tuition'
import {
  Button,
  Card,
  ErrorNote,
  Field,
  LinkButton,
  Loading,
  LoadError,
  More,
  Page,
  SaveButtons,
  Select,
  TextLink,
} from '../ui'
import { ConsentBadge } from '../ui/students'
import { MoneyField, Settle } from '../ui/tuition'

export function StudentTuitionPage() {
  const { organization_id: id } = useOrganization()
  const { studentId = '' } = useParams()
  const [editing, setEditing] = useState<string | null>(null)
  const query = useTuition(['student', studentId], (org, signal) => getStudentTuition(org, studentId, signal))
  const back = <TextLink to={`/noi-day/${id}/hoc-sinh/${studentId}`}>Hồ sơ của em</TextLink>

  if (query.isPending) return <Loading />
  if (!query.data) {
    return (
      <Page title="Không mở được">
        <LoadError error={query.error} retry={() => void query.refetch()} />
        {back}
      </Page>
    )
  }

  const tuition = query.data
  // From what was just read, so that the form always echoes the latest cost.
  const charge = tuition.charges.find((one) => one.id === editing)
  if (charge) return <Adjust charge={charge} close={() => setEditing(null)} />

  return (
    <Page title={`Học phí của ${tuition.full_name}`}>
      <Card>
        <p className="text-xl font-bold">{tuition.owed > 0 ? `Còn nợ ${money(tuition.owed)}` : 'Không còn nợ'}</p>
        {tuition.overdue > 0 && <p className="font-medium text-red-700">Quá hạn {money(tuition.overdue)}</p>}
        {tuition.credit > 0 && <p>Số dư {money(tuition.credit)}</p>}
        {tuition.consent !== 'GRANTED' && <ConsentBadge status={tuition.consent} />}
        <LinkButton to={`/noi-day/${id}/hoc-sinh/${studentId}/thu-tien`} className="w-full">
          Thu tiền và nhắc phí
        </LinkButton>
      </Card>
      {(tuition.enrollments.length > 0 || tuition.settlements.length > 0) && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Buổi học đã mua</h2>
          <ul className="space-y-3">
            {tuition.enrollments.map((enrollment) => (
              <li key={enrollment.enrollment_id}>
                <Card>
                  <p className="font-semibold break-words">{enrollment.class_name}</p>
                  <p>{describeSessionsLeft(enrollment.sessions_left)}.</p>
                  {enrollment.opening && <p className="text-sm">{describeOpening(enrollment.opening)}.</p>}
                  {tuition.settlements
                    .filter((one) => one.enrollment_id === enrollment.enrollment_id)
                    .map((one) => (
                      <Settle key={one.enrollment_id} of={one} />
                    ))}
                </Card>
              </li>
            ))}
            {tuition.settlements
              .filter((one) => one.method === 'COURSE')
              .map((one) => (
                <li key={one.enrollment_id}>
                  <Card>
                    <p className="font-semibold break-words">{one.class_name}</p>
                    <Settle of={one} />
                  </Card>
                </li>
              ))}
          </ul>
        </section>
      )}
      {tuition.reserved.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Buổi bảo lưu</h2>
          <ul className="space-y-3">
            {tuition.reserved.map((one) => (
              <li key={one.enrollment_id}>
                <Card>
                  <p className="font-semibold break-words">
                    Còn {one.sessions} buổi của {one.class_name}
                  </p>
                  <p className="break-words">
                    Tự trừ khi em vào lớp khác của khóa {one.course_name}. Khi ghi danh lại, chọn ngày bắt đầu là buổi
                    học tiếp phù hợp với em.
                  </p>
                </Card>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Các khoản học phí</h2>
        {tuition.charges.length === 0 && <p>Chưa có khoản nào.</p>}
        <ul className="space-y-3">
          {tuition.charges.map((one) => (
            <li key={one.id}>
              <ChargeCard charge={one} edit={() => setEditing(one.id)} />
            </li>
          ))}
        </ul>
      </section>
      {tuition.statements.length > 0 && <Statements tuition={tuition} />}
      {back}
    </Page>
  )
}

const signed = (amount: number) => `${amount > 0 ? 'Tăng' : 'Giảm'} ${money(Math.abs(amount))}`

function ChargeCard({ charge, edit }: { charge: Charge; edit: () => void }) {
  return (
    <Card>
      <div>
        <p className="flex flex-wrap justify-between gap-x-3 font-semibold break-words">
          <span>{chargeName(charge)}</span>
          <span>{money(charge.cost)}</span>
        </p>
        <p className="text-sm break-words text-slate-600">
          {charge.class_name && `${charge.class_name}: `}
          {explain(charge.calculation)}
        </p>
      </div>
      <p className={charge.overdue ? 'font-medium text-red-700' : ''}>
        {charge.owed > 0
          ? `${charge.overdue ? 'Quá hạn' : 'Còn phải đóng'} ${money(charge.owed)}. ${dueText(charge.due_on)}.`
          : charge.cost > 0
            ? 'Đã đóng đủ.'
            : 'Không phải đóng.'}
      </p>
      {charge.paid > 0 && charge.owed > 0 && <p>Đã đóng {money(charge.paid)}.</p>}
      {charge.adjustments.length > 0 && (
        <More title={`Đã điều chỉnh ${charge.adjustments.length} lần`}>
          <ul className="space-y-2">
            <li>Lúc phát hành: {money(charge.original)}</li>
            {charge.adjustments.map((one) => (
              <li key={`${one.at} ${one.amount}`} className="break-words">
                <p>{signed(one.amount)}</p>
                <p className="text-sm text-slate-600">
                  {one.by}. Lý do: {one.reason}
                </p>
              </li>
            ))}
          </ul>
        </More>
      )}
      <Button look="plain" aria-label={`Điều chỉnh ${chargeName(charge)}, ${chargeOf(charge)}`} onClick={edit}>
        Điều chỉnh
      </Button>
    </Card>
  )
}

function Adjust({ charge, close }: { charge: Charge; close: () => void }) {
  const save = useTuitionChange(
    (id, { amount, reason }: { amount: number; reason: string }) =>
      adjustCharge(id, charge.id, { amount, reason, cost: charge.cost }),
    close,
  )
  return (
    <Page title={`Điều chỉnh ${chargeName(charge).toLowerCase()}`}>
      <p>
        {chargeOf(charge)}, hiện là {money(charge.cost)}.
      </p>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          save.mutate({ amount: readMoney(value('amount')) * Number(value('sign')), reason: value('reason') }),
        )}
      >
        <Select label="Giảm hay tăng" id="sign" name="sign" defaultValue="-1">
          <option value="-1">Giảm</option>
          <option value="1">Tăng</option>
        </Select>
        <MoneyField
          label="Số tiền"
          name="amount"
          required
          hint="Phần giảm vượt số còn nợ sẽ vào số dư của em."
          error={save.error}
        />
        <Field label="Lý do" name="reason" autoComplete="off" required maxLength={200} error={save.error} />
        <ErrorNote error={save.error} fields={['amount', 'reason']} />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
    </Page>
  )
}

function Statements({ tuition }: { tuition: StudentTuition }) {
  const names = new Map(tuition.charges.map((one) => [one.id, chargeName(one)]))
  return (
    <More title={`Phiếu đã phát hành (${tuition.statements.length})`}>
      <ul className="space-y-3">
        {tuition.statements.map((statement) => (
          <li key={statement.id}>
            <Card>
              <p className="font-semibold">
                {money(statement.amount)}, ngày {showDate(statement.issued_on)}
              </p>
              <p className="text-sm text-slate-600">
                Mã {statement.ref_code}. {dueText(statement.due_on)}.
              </p>
              <p className="break-words">{statement.charges.map((one) => names.get(one)).join(', ')}</p>
              <p>{statement.owed > 0 ? `Còn phải đóng ${money(statement.owed)}.` : 'Không còn nợ.'}</p>
            </Card>
          </li>
        ))}
      </ul>
    </More>
  )
}
