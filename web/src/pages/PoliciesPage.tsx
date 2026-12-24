import { useState } from 'react'
import {
  ApiError,
  createTuitionPolicy,
  listTuitionPolicies,
  updateTuitionPolicy,
  type Installment,
  type TuitionMethod,
  type TuitionPolicy,
  type TuitionTerms,
} from '../api/client'
import { errorMessage } from '../api/messages'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import {
  addMonths,
  describeTerms,
  leavingNames,
  groupDigits,
  readMoney,
  showMonth,
  tuitionMethodNames,
  useTuition,
  useTuitionChange,
} from '../lib/tuition'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Page, SaveButtons, Select, TextLink } from '../ui'
import { MoneyField } from '../ui/tuition'

export function PoliciesPage() {
  const { organization_id: id } = useOrganization()
  const [editing, setEditing] = useState<TuitionPolicy | 'new' | null>(null)
  const policies = useTuition(['policies'], listTuitionPolicies)
  if (editing) return <EditPolicy policy={editing === 'new' ? undefined : editing} close={() => setEditing(null)} />
  return (
    <Page title="Cách tính học phí">
      <Button className="w-full" onClick={() => setEditing('new')}>
        Thêm cách tính
      </Button>
      {policies.isPending && <Loading />}
      {policies.isError && !policies.data && <LoadError error={policies.error} retry={() => void policies.refetch()} />}
      {policies.data?.length === 0 && <p>Chưa có cách tính nào. Thêm một cách tính, rồi chọn cho từng lớp.</p>}
      <ul className="space-y-3">
        {policies.data?.map((policy) => (
          <li key={policy.id}>
            <Card>
              <div>
                <p className="font-semibold break-words">{policy.name}</p>
                <p className="text-sm text-slate-600">{tuitionMethodNames[policy.method]}</p>
              </div>
              <p>{describeTerms(policy.method, policy.current)}.</p>
              {policy.upcoming.map((version) => (
                <p key={version.effective_from}>
                  Từ {showDate(version.effective_from)}: {describeTerms(policy.method, version)}.
                </p>
              ))}
              <Button look="plain" aria-label={`Sửa ${policy.name}`} onClick={() => setEditing(policy)}>
                Sửa
              </Button>
            </Card>
          </li>
        ))}
      </ul>
      <TextLink to={`/noi-day/${id}/hoc-phi`}>Về học phí</TextLink>
    </Page>
  )
}

type Part = { amount: string; due_on: string }

function EditPolicy({ policy, close }: { policy?: TuitionPolicy; close: () => void }) {
  const terms = policy?.upcoming.at(-1) ?? policy?.current
  const [method, setMethod] = useState<TuitionMethod>(policy?.method ?? 'MONTHLY')
  const [parts, setParts] = useState<Part[]>(
    terms?.installments?.length
      ? terms.installments.map(({ amount, due_on }) => ({ amount: groupDigits(String(amount)), due_on }))
      : [{ amount: '', due_on: today() }],
  )
  const save = useTuitionChange(
    (id, body: { name: string; terms: TuitionTerms; from: string }) =>
      policy
        ? updateTuitionPolicy(id, policy.id, { name: body.name, terms: body.terms, effective_from: body.from })
        : createTuitionPolicy(id, { name: body.name, terms: body.terms, method }),
    close,
  )
  const amountLabels = { MONTHLY: 'Học phí một tháng', PACKAGE: 'Giá một buổi', COURSE: 'Học phí cả khóa' }
  const now = today().slice(0, 7)

  const read = (value: (name: string) => string): TuitionTerms => {
    const amount = readMoney(value('amount'))
    if (method === 'MONTHLY')
      return {
        amount,
        monthly_due: value('monthly_due') as 'START' | 'END',
        excused_absence_reduces: value('excused_absence_reduces') !== '',
      }
    if (method === 'PACKAGE')
      return {
        amount,
        package_sessions: Number(value('package_sessions')),
        package_valid_days: Number(value('package_valid_days')),
      }
    // A single installment is the whole fee.
    const installments: Installment[] = parts.map((part) => ({
      amount: parts.length === 1 ? amount : readMoney(part.amount),
      due_on: part.due_on,
    }))
    return {
      amount,
      course_sessions: Number(value('course_sessions')),
      on_leaving: value('on_leaving') as TuitionTerms['on_leaving'],
      installments,
    }
  }

  return (
    <Page title={policy ? `Sửa ${policy.name}` : 'Thêm cách tính học phí'}>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          save.mutate({ name: value('name'), terms: read(value), from: value('effective_from') }),
        )}
      >
        <Field
          label="Tên"
          name="name"
          autoComplete="off"
          required
          maxLength={100}
          hint="Ví dụ: Toán 6, 800 nghìn một tháng."
          defaultValue={policy?.name}
          error={save.error}
        />
        {!policy && (
          <Select
            label="Kiểu tính"
            id="method"
            value={method}
            onChange={(event) => setMethod(event.target.value as TuitionMethod)}
          >
            {Object.entries(tuitionMethodNames).map(([value, name]) => (
              <option key={value} value={value}>
                {name}
              </option>
            ))}
          </Select>
        )}
        <MoneyField
          label={amountLabels[method]}
          name="amount"
          required
          defaultAmount={terms?.amount}
          error={save.error}
        />
        {method === 'MONTHLY' && (
          <>
            <Select
              label="Thu lúc nào"
              id="monthly_due"
              name="monthly_due"
              defaultValue={terms?.monthly_due || 'START'}
            >
              <option value="START">Đầu tháng</option>
              <option value="END">Cuối tháng</option>
            </Select>
            <label className="flex min-h-11 cursor-pointer items-center gap-3">
              <input
                type="checkbox"
                name="excused_absence_reduces"
                defaultChecked={terms?.excused_absence_reduces}
                className="size-5 shrink-0 accent-brand"
              />
              Giảm một buổi khi vắng có phép mà không học bù
            </label>
          </>
        )}
        {method === 'PACKAGE' && (
          <>
            <Field
              label="Số buổi mỗi gói"
              name="package_sessions"
              type="number"
              inputMode="numeric"
              min={1}
              max={200}
              required
              defaultValue={terms?.package_sessions || 12}
              error={save.error}
            />
            <Field
              label="Dùng trong bao nhiêu ngày"
              name="package_valid_days"
              type="number"
              inputMode="numeric"
              min={0}
              max={1000}
              hint="Để trống là không hết hạn. Hết hạn thì hệ thống nhắc, không tự bỏ buổi."
              defaultValue={terms?.package_valid_days || ''}
              error={save.error}
            />
          </>
        )}
        {method === 'COURSE' && (
          <>
            <Field
              label="Số buổi của khóa"
              name="course_sessions"
              type="number"
              inputMode="numeric"
              min={1}
              max={500}
              required
              hint="Em vào muộn chỉ đóng cho số buổi còn lại."
              defaultValue={terms?.course_sessions || ''}
              error={save.error}
            />
            <Select
              label="Khi em nghỉ giữa khóa"
              id="on_leaving"
              name="on_leaving"
              defaultValue={terms?.on_leaving || 'NONE'}
            >
              {Object.entries(leavingNames).map(([value, name]) => (
                <option key={value} value={value}>
                  {name}
                </option>
              ))}
            </Select>
            <Installments parts={parts} setParts={setParts} error={save.error} />
          </>
        )}
        {policy && method === 'MONTHLY' && (
          <Select label="Áp dụng từ" id="effective_from" name="effective_from" defaultValue={`${addMonths(now, 1)}-01`}>
            {[0, 1, 2, 3, 4, 5, 6].map((count) => (
              <option key={count} value={`${addMonths(now, count)}-01`}>
                {showMonth(addMonths(now, count))}
              </option>
            ))}
          </Select>
        )}
        {policy && method !== 'MONTHLY' && (
          <Field
            label="Áp dụng từ ngày"
            name="effective_from"
            type="date"
            required
            defaultValue={today()}
            error={save.error}
          />
        )}
        {policy && <p className="text-sm text-slate-600">Các khoản đã phát hành giữ nguyên số tiền.</p>}
        <ErrorNote
          error={save.error}
          fields={[
            'name',
            'amount',
            'package_sessions',
            'package_valid_days',
            'course_sessions',
            'installments',
            ...(method === 'MONTHLY' ? [] : ['effective_from']),
          ]}
        />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
    </Page>
  )
}

function Installments({
  parts,
  setParts,
  error,
}: {
  parts: Part[]
  setParts: (parts: Part[]) => void
  error: Error | null
}) {
  const complaint = error instanceof ApiError && error.field === 'installments' ? errorMessage(error) : undefined
  const change = (at: number, part: Partial<Part>) =>
    setParts(parts.map((old, index) => (index === at ? { ...old, ...part } : old)))
  return (
    <fieldset className="space-y-3">
      <legend className="mb-1 font-medium">Các đợt đóng</legend>
      {parts.map((part, index) => (
        <div key={index} className="space-y-3 rounded-xl border border-slate-300 p-4">
          {parts.length > 1 && (
            <Field
              label={`Số tiền đợt ${index + 1}`}
              name={`part-${index}`}
              inputMode="numeric"
              autoComplete="off"
              required
              value={part.amount}
              onChange={(event) => change(index, { amount: groupDigits(event.target.value) })}
            />
          )}
          <Field
            label={parts.length > 1 ? `Hạn đợt ${index + 1}` : 'Hạn đóng'}
            name={`due-${index}`}
            type="date"
            required
            value={part.due_on}
            onChange={(event) => change(index, { due_on: event.target.value })}
          />
          {parts.length > 1 && (
            <Button look="plain" onClick={() => setParts(parts.filter((_, other) => other !== index))}>
              Bỏ đợt {index + 1}
            </Button>
          )}
        </div>
      ))}
      {complaint && (
        <p role="alert" className="text-red-700">
          {complaint}
        </p>
      )}
      {parts.length < 12 && (
        <Button look="plain" className="w-full" onClick={() => setParts([...parts, { amount: '', due_on: '' }])}>
          Chia thêm một đợt
        </Button>
      )}
    </fieldset>
  )
}
