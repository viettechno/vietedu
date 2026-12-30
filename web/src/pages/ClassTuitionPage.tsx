import { useState } from 'react'
import { useParams } from 'react-router-dom'
import {
  getClassTuition,
  listTuitionPolicies,
  setClassTuition,
  setEnrollmentTuition,
  type ClassTuition,
  type EnrollmentTuition,
  type TuitionPolicy,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import {
  describePeriod,
  describeSessionsLeft,
  describeTerms,
  money,
  readMoney,
  suggestPeriodDay,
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
  Notice,
  Page,
  SaveButtons,
  Select,
  TextLink,
} from '../ui'
import { MoneyField, StudentLine } from '../ui/tuition'
import { CarriedOver, UndoCarriedOver } from './CarriedOver'

export function ClassTuitionPage() {
  const { organization_id: id } = useOrganization()
  const { classId = '' } = useParams()
  const [editing, setEditing] = useState<EnrollmentTuition | null>(null)
  const [carrying, setCarrying] = useState(false)
  const tuition = useTuition(['class', classId], (org, signal) => getClassTuition(org, classId, signal))
  const policies = useTuition(['policies'], listTuitionPolicies)
  const back = <TextLink to={`/noi-day/${id}/lop/${classId}`}>Về lớp</TextLink>

  if (tuition.isPending || policies.isPending) return <Loading />
  if (!tuition.data || !policies.data) {
    const failed = tuition.data ? policies : tuition
    return (
      <Page title="Không mở được">
        {failed.error && <LoadError error={failed.error} retry={() => void failed.refetch()} />}
        {back}
      </Page>
    )
  }
  if (editing) {
    return <EditEnrollment enrollment={editing} policies={policies.data} close={() => setEditing(null)} />
  }

  if (carrying) {
    return <CarriedOver tuition={tuition.data} policies={policies.data} close={() => setCarrying(false)} />
  }

  const current = tuition.data.enrollments.filter((enrollment) => !enrollment.over)
  const past = tuition.data.enrollments.filter((enrollment) => enrollment.over)
  const card = (enrollment: EnrollmentTuition) => (
    <li key={enrollment.enrollment_id}>
      <Enrollment enrollment={enrollment} policies={policies.data} edit={() => setEditing(enrollment)} />
    </li>
  )
  return (
    <Page title={`Học phí ${tuition.data.class_name}`}>
      {policies.data.length === 0 ? (
        <>
          <p>Trung tâm chưa có cách tính học phí nào.</p>
          <LinkButton to={`/noi-day/${id}/hoc-phi/cach-tinh`} className="w-full">
            Thêm cách tính học phí
          </LinkButton>
        </>
      ) : (
        <ClassPolicy tuition={tuition.data} policies={policies.data} />
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Học sinh ({current.length})</h2>
        {current.length === 0 && <p>Lớp chưa có học sinh.</p>}
        {tuition.data.enrollments.some((enrollment) => enrollment.can_carry) && (
          <Button look="plain" className="w-full" onClick={() => setCarrying(true)}>
            Nhập gói mang sang
          </Button>
        )}
        <ul className="space-y-3">{current.map(card)}</ul>
        {past.length > 0 && (
          <More title={`Đã nghỉ hoặc học xong (${past.length})`}>
            <ul className="space-y-3">{past.map(card)}</ul>
          </More>
        )}
      </section>
      {back}
    </Page>
  )
}

function PolicyOptions({ policies }: { policies: TuitionPolicy[] }) {
  return policies.map((policy) => (
    <option key={policy.id} value={policy.id}>
      {policy.name}
    </option>
  ))
}

const monthDays = Array.from({ length: 31 }, (_, index) => index + 1)

function ClassPolicy({ tuition, policies }: { tuition: ClassTuition; policies: TuitionPolicy[] }) {
  const [chosen, setChosen] = useState(tuition.policy_id ?? '')
  // Until a policy is chosen, the opening day is a better guess than what is stored.
  const [day, setDay] = useState(tuition.policy_id ? tuition.period_day : suggestPeriodDay(tuition.first_lesson))
  const policy = policies.find((one) => one.id === chosen)
  // Only months have a first day.
  const periodDay = policy?.method === 'MONTHLY' ? day : tuition.period_day
  const save = useTuitionChange((id) =>
    setClassTuition(id, tuition.class_id, { policy_id: chosen || null, period_day: periodDay }),
  )
  const unsaved = chosen !== (tuition.policy_id ?? '') || periodDay !== tuition.period_day
  return (
    <form className="space-y-3" onSubmit={onSubmit(() => save.mutate(undefined))}>
      <Select label="Cách tính của lớp" id="policy" value={chosen} onChange={(event) => setChosen(event.target.value)}>
        <option value="">Chưa chọn</option>
        <PolicyOptions policies={policies} />
      </Select>
      {policy && <p>{describeTerms(policy.method, policy.current)}.</p>}
      {policy?.method === 'MONTHLY' && (
        <>
          <Select
            label="Kỳ học phí bắt đầu từ"
            id="period_day"
            value={day}
            onChange={(event) => setDay(Number(event.target.value))}
          >
            {monthDays.map((value) => (
              <option key={value} value={value}>
                Ngày {value}
              </option>
            ))}
          </Select>
          <p className="text-sm text-slate-600">
            Mỗi kỳ {describePeriod(day)}. Phát hành học phí tháng đầu tiên rồi thì không đổi được ngày này.
          </p>
        </>
      )}
      {chosen === '' && <p>Lớp chưa chọn cách tính thì hệ thống không tính học phí.</p>}
      <ErrorNote error={save.error} />
      {save.isSuccess && !unsaved && <Notice>Đã lưu cách tính.</Notice>}
      {unsaved && (
        <Button type="submit" className="w-full" busy={save.isPending}>
          Lưu cách tính
        </Button>
      )}
    </form>
  )
}

function Enrollment({
  enrollment,
  policies,
  edit,
}: {
  enrollment: EnrollmentTuition
  policies: TuitionPolicy[]
  edit: () => void
}) {
  const { discount_percent: percent, discount_amount: amount, discount_until: until } = enrollment
  const own = policies.find((policy) => policy.id === enrollment.policy_id)
  return (
    <Card>
      <StudentLine student={enrollment} />
      {own && <p className="break-words">Tính riêng: {own.name}</p>}
      {(percent > 0 || amount > 0) && (
        <p className="break-words">
          Giảm {percent > 0 ? `${percent}%` : money(amount)}
          {until && ` đến hết ${showDate(until)}`}: {enrollment.discount_reason}
        </p>
      )}
      {(enrollment.method === 'PACKAGE' || enrollment.packages > 0) && (
        <p>{enrollment.packages === 0 ? 'Chưa có gói buổi.' : `${describeSessionsLeft(enrollment.sessions_left)}.`}</p>
      )}
      {enrollment.opening && <UndoCarriedOver enrollment={enrollment} opening={enrollment.opening} />}
      <Button look="plain" aria-label={`Giảm giá hoặc tính riêng: ${enrollment.full_name}`} onClick={edit}>
        Giảm giá hoặc tính riêng
      </Button>
    </Card>
  )
}

type DiscountKind = 'none' | 'percent' | 'amount'

function EditEnrollment({
  enrollment,
  policies,
  close,
}: {
  enrollment: EnrollmentTuition
  policies: TuitionPolicy[]
  close: () => void
}) {
  const [kind, setKind] = useState<DiscountKind>(
    enrollment.discount_percent > 0 ? 'percent' : enrollment.discount_amount > 0 ? 'amount' : 'none',
  )
  const save = useTuitionChange(
    (id, body: Parameters<typeof setEnrollmentTuition>[2]) => setEnrollmentTuition(id, enrollment.enrollment_id, body),
    close,
  )
  return (
    <Page title={`Học phí của ${enrollment.full_name}`}>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          save.mutate({
            policy_id: value('policy_id') || null,
            discount_percent: Number(value('discount_percent')),
            discount_amount: readMoney(value('discount_amount')),
            discount_reason: value('discount_reason'),
            discount_until: value('discount_until'),
          }),
        )}
      >
        <Select label="Cách tính" id="policy_id" name="policy_id" defaultValue={enrollment.policy_id ?? ''}>
          <option value="">Theo lớp</option>
          <PolicyOptions policies={policies} />
        </Select>
        <Select
          label="Giảm giá"
          id="discount"
          value={kind}
          onChange={(event) => setKind(event.target.value as DiscountKind)}
        >
          <option value="none">Không giảm</option>
          <option value="percent">Theo phần trăm</option>
          <option value="amount">Theo số tiền</option>
        </Select>
        {kind === 'percent' && (
          <Field
            label="Giảm bao nhiêu phần trăm"
            name="discount_percent"
            type="number"
            inputMode="numeric"
            min={1}
            max={100}
            required
            defaultValue={enrollment.discount_percent || ''}
            error={save.error}
          />
        )}
        {kind === 'amount' && (
          <MoneyField
            label="Giảm bao nhiêu tiền"
            name="discount_amount"
            required
            hint="Giảm cho mỗi tháng, mỗi gói hoặc cả khóa."
            defaultAmount={enrollment.discount_amount}
            error={save.error}
          />
        )}
        {kind !== 'none' && (
          <>
            <Field
              label="Lý do giảm"
              name="discount_reason"
              autoComplete="off"
              required
              maxLength={200}
              hint="Ví dụ: có anh chị em cùng học."
              defaultValue={enrollment.discount_reason}
              error={save.error}
            />
            <Field
              label="Giảm đến hết ngày (không bắt buộc)"
              name="discount_until"
              type="date"
              defaultValue={enrollment.discount_until}
              error={save.error}
            />
          </>
        )}
        <p className="text-sm text-slate-600">
          Chỉ áp dụng cho các khoản phát hành sau này. Muốn giảm khoản đã phát hành, ví dụ gói buổi hoặc học phí khóa
          tạo lúc ghi danh, hãy mở khoản đó trong học phí của em và bấm Điều chỉnh.
        </p>
        <ErrorNote
          error={save.error}
          fields={kind === 'none' ? [] : ['discount_percent', 'discount_amount', 'discount_reason', 'discount_until']}
        />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
    </Page>
  )
}
