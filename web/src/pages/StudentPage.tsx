import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  addGuardian,
  exportStudentUrl,
  getConsentForm,
  getStudent,
  recordConsent,
  removeGuardian,
  updateGuardian,
  updateStudent,
  type ConsentRecord,
  type Guardian,
  type Student,
} from '../api/client'
import { describeEnrollment } from '../lib/classes'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import {
  consentNames,
  guardianFields,
  methodNames,
  readGuardian,
  relationNames,
  showDate,
  studentFields,
  today,
} from '../lib/students'
import {
  Button,
  Download,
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
import { GuardianAccount } from '../ui/GuardianAccount'
import { StudentFields } from '../ui/StudentFields'
import { ConsentBadge, GuardianFields } from '../ui/students'

const card = 'space-y-3 rounded-xl border border-slate-300 p-4'

/** The part being edited: one at a time, 'contact' being a new one. */
type Editing = 'student' | 'consent' | 'contact' | Guardian | null

export function StudentPage() {
  const { organization_id: id, permissions } = useOrganization()
  const { studentId = '' } = useParams()
  const [editing, setEditing] = useState<Editing>(null)
  const query = useQuery({
    queryKey: ['student', id, studentId],
    queryFn: ({ signal }) => getStudent(id, studentId, signal),
  })
  const back = <TextLink to={`/noi-day/${id}/hoc-sinh`}>Danh sách học sinh</TextLink>

  if (query.isPending) return <Loading />
  if (!query.data) {
    return (
      <Page title="Không mở được">
        <LoadError error={query.error} retry={() => void query.refetch()} />
        {back}
      </Page>
    )
  }

  const student = query.data
  const canManage = permissions.includes('student.manage')
  const close = () => setEditing(null)

  if (editing === 'student') return <EditStudent student={student} close={close} />
  if (editing === 'consent') return <RecordConsent student={student} close={close} />
  if (editing)
    return <EditGuardian student={student} guardian={editing === 'contact' ? undefined : editing} close={close} />

  if (student.erased) return <Erased student={student}>{back}</Erased>

  return (
    <Page title={student.full_name}>
      {student.archived && <p className="rounded-lg bg-slate-100 p-3">Em này đã ngừng học.</p>}
      <section className={card}>
        <dl className="space-y-2">
          <Detail name="Mã học sinh">{student.code}</Detail>
          <Detail name="Ngày sinh">{showDate(student.birth_date) || 'Chưa ghi'}</Detail>
          <Detail name="Địa chỉ">{student.address || 'Chưa ghi'}</Detail>
        </dl>
        {canManage && (
          <div className="flex flex-wrap gap-3">
            <Button look="plain" onClick={() => setEditing('student')}>
              Sửa hồ sơ
            </Button>
            <Archive student={student} />
          </div>
        )}
      </section>
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Đồng ý của phụ huynh</h2>
        <Consent student={student} />
        {canManage && (
          <Button look={student.consent === 'GRANTED' ? 'plain' : 'primary'} onClick={() => setEditing('consent')}>
            {student.consent === 'GRANTED' ? 'Phụ huynh rút đồng ý' : 'Ghi câu trả lời của phụ huynh'}
          </Button>
        )}
      </section>
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Liên hệ</h2>
        <ul className="space-y-3">
          {student.guardians.map((guardian) => (
            <li key={guardian.id} className={card}>
              <div>
                <p className="font-semibold break-words">{guardian.full_name}</p>
                <p className="text-sm text-slate-600">{relationNames[guardian.relation]}</p>
              </div>
              {guardian.phone && (
                <a href={`tel:${guardian.phone}`} className="flex min-h-11 items-center text-brand underline">
                  {guardian.phone}
                </a>
              )}
              {guardian.email && <p className="wrap-anywhere">{guardian.email}</p>}
              <GuardianAccount studentId={student.id} guardian={guardian} canManage={canManage} />
              {canManage && (
                <Button look="plain" onClick={() => setEditing(guardian)}>
                  Sửa liên hệ
                </Button>
              )}
            </li>
          ))}
        </ul>
        {canManage && (
          <Button look="plain" className="w-full" onClick={() => setEditing('contact')}>
            Thêm liên hệ
          </Button>
        )}
      </section>
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Lớp học</h2>
        {student.enrollments.length === 0 && <p>Chưa học lớp nào.</p>}
        <ul className="space-y-3">
          {student.enrollments.map((enrollment) => (
            <li key={enrollment.id}>
              <Link
                to={`/noi-day/${id}/lop/${enrollment.class_id}`}
                className="block space-y-1 rounded-xl border border-slate-300 p-4 hover:bg-slate-50"
              >
                <span className="block font-semibold break-words">{enrollment.class_name}</span>
                <span className="block text-sm text-slate-600">{describeEnrollment(enrollment)}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>
      <MoneyLinks />
      {permissions.includes('organization.manage') && (
        <section className="space-y-3 border-t border-slate-200 pt-5">
          <h2 className="text-lg font-semibold">Khi phụ huynh yêu cầu</h2>
          <p>
            Phụ huynh có quyền xin bản sao hoặc xin xóa dữ liệu của con. File có cả ghi chú nội bộ như lý do giảm học
            phí, nên hãy xem lại trước khi gửi.
          </p>
          <Download href={exportStudentUrl(id, student.id)}>Tải hồ sơ của em</Download>
          <LinkButton to="xoa" look="danger" className="w-full">
            Xóa hồ sơ của em
          </LinkButton>
        </section>
      )}
      {back}
    </Page>
  )
}

function MoneyLinks({ payments = 'Thu tiền của em' }) {
  const { permissions } = useOrganization()
  return (
    <>
      {permissions.includes('payment.record') && (
        <LinkButton to="thu-tien" look="plain" className="w-full">
          {payments}
        </LinkButton>
      )}
      {permissions.includes('tuition.manage') && (
        <LinkButton to="hoc-phi" look="plain" className="w-full">
          Học phí của em
        </LinkButton>
      )}
    </>
  )
}

/** What is left once a parent had the data of their child erased. */
function Erased({ student, children }: { student: Student; children: ReactNode }) {
  return (
    <Page title={student.full_name}>
      <p className="rounded-lg bg-slate-100 p-3">
        Thông tin của em đã được xóa theo yêu cầu và không lấy lại được. Chỉ còn điểm danh và sổ tiền dưới mã{' '}
        {student.code}.
      </p>
      <MoneyLinks payments="Tiền đã nhận của em" />
      {children}
    </Page>
  )
}

function Detail({ name, children }: { name: string; children: string }) {
  return (
    <div>
      <dt className="text-sm text-slate-600">{name}</dt>
      <dd className="break-words">{children}</dd>
    </div>
  )
}

/** Changes the student, shows the result and runs done. */
function useChange<T>(
  student: Student,
  change: (organizationId: string, input: T) => Promise<Student>,
  done?: () => void,
) {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: T) => change(id, input),
    onSuccess: async (changed) => {
      const key = ['student', id, student.id]
      await client.cancelQueries({ queryKey: key })
      client.setQueryData(key, changed)
      // A sibling can share the contact that was changed.
      void client.invalidateQueries({
        queryKey: ['student', id],
        predicate: ({ queryKey }) => queryKey[2] !== student.id,
      })
      void client.invalidateQueries({ queryKey: ['students', id] })
      done?.()
    },
  })
}

function Archive({ student }: { student: Student }) {
  const [confirming, setConfirming] = useState(false)
  const archive = useChange(
    student,
    (id, archived: boolean) => updateStudent(id, student.id, { archived }),
    () => setConfirming(false),
  )
  if (student.archived) {
    return (
      <>
        <Button look="plain" busy={archive.isPending} onClick={() => archive.mutate(false)}>
          Cho học lại
        </Button>
        <ErrorNote error={archive.error} />
      </>
    )
  }
  if (!confirming) {
    return (
      <Button look="danger" onClick={() => setConfirming(true)}>
        Ngừng học
      </Button>
    )
  }
  return (
    <div className="w-full space-y-3 rounded-lg bg-slate-100 p-3">
      <p>Em sẽ chuyển sang danh sách đã ngừng. Hồ sơ vẫn còn và có thể cho học lại.</p>
      <ErrorNote error={archive.error} />
      <div className="flex flex-wrap gap-3">
        <Button look="danger" busy={archive.isPending} onClick={() => archive.mutate(true)}>
          Xác nhận ngừng học
        </Button>
        <Button look="plain" onClick={() => setConfirming(false)}>
          Giữ lại
        </Button>
      </div>
    </div>
  )
}

/** What was changed here, so that a colleague's change to another field stays. */
const changedFields = <T extends object>(opened: { [Field in keyof T]: unknown }, now: T): Partial<T> =>
  Object.fromEntries(Object.entries(now).filter(([field, value]) => opened[field as keyof T] !== value)) as Partial<T>

function EditStudent({ student, close }: { student: Student; close: () => void }) {
  const save = useChange(
    student,
    (id, body: Parameters<typeof updateStudent>[2]) => updateStudent(id, student.id, body),
    close,
  )
  const [opened] = useState(student)
  return (
    <Page title="Sửa hồ sơ">
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => {
          save.mutate(
            changedFields(opened, {
              full_name: value('full_name'),
              code: value('code'),
              birth_date: value('birth_date'),
              address: value('address'),
            }),
          )
        })}
      >
        <StudentFields student={opened} error={save.error} />
        <ErrorNote error={save.error} fields={studentFields} />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
    </Page>
  )
}

function EditGuardian({ student, guardian, close }: { student: Student; guardian?: Guardian; close: () => void }) {
  const save = useChange(
    student,
    (id, body: Parameters<typeof addGuardian>[2]) =>
      guardian
        ? updateGuardian(id, student.id, guardian.id, changedFields(guardian, body))
        : addGuardian(id, student.id, body),
    close,
  )
  const remove = useChange(student, (id, guardianId: string) => removeGuardian(id, student.id, guardianId), close)
  return (
    <Page title={guardian ? 'Sửa liên hệ' : 'Thêm liên hệ'}>
      {guardian && guardian.other_students > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Liên hệ này dùng chung với {guardian.other_students} học sinh khác. Tên, số điện thoại và email sẽ đổi cho cả
          các em đó.
        </p>
      )}
      {guardian && (guardian.access === 'ACTIVE' || guardian.sibling_access) && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Liên hệ này đang có tài khoản xem được {guardian.access === 'ACTIVE' ? 'em này' : 'một em khác'}, và vẫn xem
          được sau khi bạn sửa. Nếu đổi sang người khác, hãy thu hồi quyền xem ở hồ sơ từng em rồi mời lại.
        </p>
      )}
      <form className="space-y-4" onSubmit={onSubmit((value) => save.mutate(readGuardian(value)))}>
        <GuardianFields guardian={guardian} error={save.error} />
        <ErrorNote error={save.error} fields={guardianFields} />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
      {guardian && student.guardians.length > 1 && (
        <div className="space-y-3 border-t border-slate-200 pt-5">
          <p>Chỉ bỏ khi nhập nhầm. {student.full_name} sẽ không còn liên hệ này.</p>
          <ErrorNote error={remove.error} />
          <Button look="danger" busy={remove.isPending} onClick={() => remove.mutate(guardian.id)}>
            Bỏ liên hệ này
          </Button>
        </div>
      )}
    </Page>
  )
}

function Consent({ student }: { student: Student }) {
  const [latest, ...older] = student.consents
  return (
    <div className={card}>
      <ConsentBadge status={student.consent} />
      {student.consent === 'PENDING' && (
        <p>Hãy xin đồng ý của phụ huynh. Trong lúc chờ, vẫn điểm danh và tính học phí được.</p>
      )}
      {(student.consent === 'DECLINED' || student.consent === 'WITHDRAWN') && (
        <p>
          Phụ huynh không cho dùng dữ liệu của em, nên hệ thống đã ngừng điểm danh và thu học phí mới cho em. Hãy trao
          đổi với phụ huynh.
        </p>
      )}
      {latest && <ConsentLine record={latest} />}
      {older.length > 0 && (
        <More title={`Các lần trả lời trước (${older.length})`}>
          <ul className="space-y-3">
            {older.map((record) => (
              <li key={record.id}>
                <ConsentLine record={record} />
              </li>
            ))}
          </ul>
        </More>
      )}
    </div>
  )
}

function ConsentLine({ record }: { record: ConsentRecord }) {
  return (
    <p className="text-sm break-words text-slate-700">
      {consentNames[record.decision]} ngày {showDate(record.decided_on)}: {record.guardian_name} (
      {relationNames[record.relation].toLowerCase()}). {methodNames[record.method]}: {record.evidence_note}.{' '}
      {record.recorded_by && `${record.recorded_by} ghi lại. `}Mẫu số {record.form_version}.
    </p>
  )
}

function RecordConsent({ student, close }: { student: Student; close: () => void }) {
  const { organization_id: id } = useOrganization()
  const form = useQuery({
    queryKey: ['consent-form', id],
    queryFn: ({ signal }) => getConsentForm(id, signal),
    staleTime: Infinity,
  })
  const save = useChange(
    student,
    (organizationId, body: Parameters<typeof recordConsent>[2]) => recordConsent(organizationId, student.id, body),
    close,
  )
  const parents = student.guardians.filter((guardian) => guardian.relation !== 'OTHER')
  const decisions =
    student.consent === 'GRANTED'
      ? (['WITHDRAWN'] as const)
      : student.consent === 'PENDING'
        ? (['GRANTED', 'DECLINED'] as const)
        : (['GRANTED'] as const)

  if (form.isPending) return <Loading />
  if (!form.data) return <LoadError error={form.error} retry={() => void form.refetch()} />
  const { version, body } = form.data

  return (
    <Page title="Câu trả lời của phụ huynh">
      {student.consent !== 'GRANTED' && <AskForConsent body={body} />}
      {parents.length === 0 ? (
        <>
          <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
            Chưa có liên hệ nào là cha, mẹ hoặc người giám hộ. Hãy thêm, hoặc sửa quan hệ của liên hệ đang có.
          </p>
          <Button look="plain" onClick={close}>
            Quay lại hồ sơ
          </Button>
        </>
      ) : (
        <form
          className="space-y-4"
          onSubmit={onSubmit((value) =>
            save.mutate({
              guardian_id: value('guardian_id'),
              decision: value('decision') as (typeof decisions)[number],
              method: value('method') as 'PAPER' | 'MESSAGE',
              decided_on: value('decided_on'),
              evidence_note: value('evidence_note'),
              form_version: version,
            }),
          )}
        >
          <h2 className="text-lg font-semibold">Ghi lại câu trả lời</h2>
          <Select label="Người trả lời" id="guardian_id" name="guardian_id">
            {parents.map((guardian) => (
              <option key={guardian.id} value={guardian.id}>
                {guardian.full_name} ({relationNames[guardian.relation].toLowerCase()})
              </option>
            ))}
          </Select>
          <fieldset>
            <legend className="font-medium">Câu trả lời</legend>
            {decisions.map((decision) => (
              <label key={decision} className="flex min-h-11 cursor-pointer items-center gap-3">
                <input type="radio" name="decision" value={decision} required className="size-5 accent-brand" />
                {{ GRANTED: 'Đồng ý', DECLINED: 'Không đồng ý', WITHDRAWN: 'Rút lại đồng ý' }[decision]}
              </label>
            ))}
          </fieldset>
          <Select label="Trả lời qua" id="method" name="method" required defaultValue="">
            <option value="" disabled>
              Chọn
            </option>
            <option value="MESSAGE">{methodNames.MESSAGE}</option>
            <option value="PAPER">{methodNames.PAPER}</option>
          </Select>
          <Field
            label="Ngày trả lời"
            name="decided_on"
            type="date"
            required
            max={today()}
            defaultValue={today()}
            error={save.error}
          />
          <Field
            label="Bằng chứng ở đâu"
            name="evidence_note"
            autoComplete="off"
            required
            maxLength={500}
            hint="Ví dụ: tin nhắn Zalo của cô Lan, hoặc bản giấy ở tủ hồ sơ."
            error={save.error}
          />
          <ErrorNote error={save.error} fields={['decided_on', 'evidence_note']} />
          <p className="text-sm text-slate-600">Đã lưu thì không sửa hay xóa được, chỉ ghi thêm câu trả lời mới.</p>
          <SaveButtons busy={save.isPending} close={close} />
        </form>
      )}
    </Page>
  )
}

function AskForConsent({ body }: { body: string }) {
  const { organization_name: name } = useOrganization()
  const [copied, setCopied] = useState<boolean | null>(null)
  const text = `${name} xin phép phụ huynh:\n\n${body.trim()}`
  const copy = () =>
    // Refused without permission, or over plain HTTP: the text is there to copy by hand.
    (navigator.clipboard?.writeText(text) ?? Promise.reject(new Error('no clipboard'))).then(
      () => setCopied(true),
      () => setCopied(false),
    )
  return (
    <section className={card}>
      <h2 className="text-lg font-semibold">Mẫu xin đồng ý</h2>
      <p>Sao chép và gửi cho phụ huynh, ví dụ qua Zalo. Có câu trả lời thì ghi lại ở dưới.</p>
      <Button look="plain" className="w-full" onClick={() => void copy()}>
        {copied ? 'Đã sao chép' : 'Sao chép mẫu'}
      </Button>
      {copied === false && <p role="alert">Máy không cho sao chép. Hãy mở mẫu và chọn chữ để sao chép.</p>}
      <More title="Xem mẫu">
        <p className="text-sm break-words whitespace-pre-line">{text}</p>
      </More>
    </section>
  )
}
