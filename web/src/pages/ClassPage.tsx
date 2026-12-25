import { useMutation, useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  addSession,
  changeEnrollment,
  endClass,
  getClassOptions,
  listClasses,
  setClassSchedule,
  updateClass,
  type Class,
  type ClassOptions,
  type Enrollment,
  type EnrollmentChange,
  type SessionTime,
  type Slot,
  type TeacherInput,
} from '../api/client'
import {
  chosenTeachers,
  classFields,
  describeEnrollment,
  isCurrent,
  isOpen,
  nextSlot,
  readSessionTime,
  sessionTimeFields,
  showSlot,
  teacherRoleNames,
  useClass,
  useClassChange,
  useRefreshClasses,
} from '../lib/classes'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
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
import { ApprovalField, ClassFields, SessionTimeFields, SlotsEditor, TeachersEditor } from '../ui/classes'
import { ConsentBadge } from '../ui/students'

/** The part being edited, one at a time. */
type Editing = 'class' | 'schedule' | 'session' | 'end' | Enrollment | null

export function ClassPage() {
  const { organization_id: id, permissions } = useOrganization()
  const { classId = '' } = useParams()
  const [editing, setEditing] = useState<Editing>(null)
  const query = useClass(classId)
  const back = <TextLink to={`/noi-day/${id}/lop`}>Danh sách lớp</TextLink>

  if (query.isPending) return <Loading />
  if (!query.data) {
    return (
      <Page title="Không mở được">
        <LoadError error={query.error} retry={() => void query.refetch()} />
        {back}
      </Page>
    )
  }

  const opened = query.data
  const props = { opened, close: () => setEditing(null) }
  if (editing === 'class') return <EditClass {...props} />
  if (editing === 'schedule') return <EditSchedule {...props} />
  if (editing === 'session') return <AddSession {...props} />
  if (editing === 'end') return <EndClass {...props} />
  if (editing) return <EditEnrollment {...props} enrollment={editing} />

  const active = opened.status === 'ACTIVE'
  const canManage = active && permissions.includes('class.manage')
  const canEnroll = active && permissions.includes('student.manage')
  const now = today()
  const current = active ? opened.enrollments.filter(isCurrent) : []
  const past = opened.enrollments.filter((enrollment) => !current.includes(enrollment))

  return (
    <Page title={opened.name}>
      {!active && <p className="rounded-lg bg-slate-100 p-3">Lớp này đã kết thúc.</p>}
      <Card>
        <p className="break-words">
          {opened.subject}
          {opened.course !== opened.subject && ` · ${opened.course}`}
        </p>
        {opened.teachers.length === 0 && <p>Chưa xếp người dạy.</p>}
        <ul>
          {opened.teachers.map((teacher) => (
            <li key={teacher.membership_id} className="break-words">
              {teacherRoleNames[teacher.role]}: {teacher.display_name}
              {!teacher.active && ' (đã ngừng làm việc)'}
            </li>
          ))}
        </ul>
        {canManage && (
          <Button look="plain" onClick={() => setEditing('class')}>
            Sửa lớp
          </Button>
        )}
      </Card>

      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Lịch hằng tuần</h2>
        <Card>
          {opened.schedule.length === 0 && <p>Không có lịch hằng tuần.</p>}
          <ul className="space-y-1">
            {opened.schedule.map((slot, index) => (
              <li key={index}>
                {showSlot(slot)}
                {slot.valid_from > now && `, từ ${showDate(slot.valid_from)}`}
                {slot.valid_to && `, đến hết ${showDate(slot.valid_to)}`}
              </li>
            ))}
          </ul>
          <LinkButton to={`/noi-day/${id}/lich?lop=${opened.id}`} look="plain" className="w-full">
            Xem các buổi học
          </LinkButton>
          {canManage && (
            <div className="grid grid-cols-2 gap-3">
              <Button look="plain" onClick={() => setEditing('schedule')}>
                Đổi lịch
              </Button>
              <Button look="plain" onClick={() => setEditing('session')}>
                Thêm buổi lẻ
              </Button>
            </div>
          )}
        </Card>
      </section>

      {permissions.includes('tuition.manage') && (
        <LinkButton to="hoc-phi" look="plain" className="w-full">
          Học phí của lớp
        </LinkButton>
      )}

      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Học sinh ({opened.students})</h2>
        {canEnroll && (
          <LinkButton to="ghi-danh" className="w-full">
            Thêm học sinh vào lớp
          </LinkButton>
        )}
        {current.length === 0 && active && <p>Lớp chưa có học sinh.</p>}
        <ul className="space-y-3">
          {current.map((enrollment) => (
            <li key={enrollment.id}>
              <EnrollmentCard enrollment={enrollment}>
                {canEnroll && isOpen(enrollment) && enrollment.status !== 'PENDING' && (
                  <Button
                    look="plain"
                    aria-label={`Thay đổi: ${enrollment.full_name}`}
                    onClick={() => setEditing(enrollment)}
                  >
                    Thay đổi
                  </Button>
                )}
                {canEnroll && enrollment.status === 'PENDING' && <Approve opened={opened} enrollment={enrollment} />}
              </EnrollmentCard>
            </li>
          ))}
        </ul>
        {past.length > 0 && (
          <More title={`Đã nghỉ hoặc học xong (${past.length})`}>
            <ul className="space-y-3">
              {past.map((enrollment) => (
                <li key={enrollment.id}>
                  <EnrollmentCard enrollment={enrollment} />
                </li>
              ))}
            </ul>
          </More>
        )}
      </section>

      {canManage && (
        <Button look="danger" className="w-full" onClick={() => setEditing('end')}>
          Kết thúc lớp
        </Button>
      )}
      {back}
    </Page>
  )
}

function EnrollmentCard({ enrollment, children }: { enrollment: Enrollment; children?: ReactNode }) {
  const { organization_id: id } = useOrganization()
  return (
    <Card>
      <div>
        <Link
          to={`/noi-day/${id}/hoc-sinh/${enrollment.student_id}`}
          className="flex min-h-11 flex-wrap items-center justify-between gap-x-3 font-semibold break-words text-brand underline"
        >
          {enrollment.full_name}
          <span className="text-sm font-normal text-slate-600">{enrollment.code}</span>
        </Link>
        <p className="text-sm text-slate-600">{describeEnrollment(enrollment)}</p>
      </div>
      {enrollment.consent !== 'GRANTED' && (
        <div>
          <ConsentBadge status={enrollment.consent} />
        </div>
      )}
      {children}
    </Card>
  )
}

interface PartProps {
  opened: Class
  close: () => void
}

function Approve({ opened, enrollment }: { opened: Class; enrollment: Enrollment }) {
  const answer = useClassChange((id, action: 'APPROVE' | 'REJECT') =>
    changeEnrollment(id, opened.id, enrollment.id, { action }),
  )
  return (
    <>
      <ErrorNote error={answer.error} />
      <div className="grid grid-cols-2 gap-3">
        <Button
          aria-label={`Duyệt: ${enrollment.full_name}`}
          busy={answer.isPending}
          onClick={() => answer.mutate('APPROVE')}
        >
          Duyệt
        </Button>
        <Button
          look="plain"
          aria-label={`Không duyệt: ${enrollment.full_name}`}
          busy={answer.isPending}
          onClick={() => answer.mutate('REJECT')}
        >
          Không duyệt
        </Button>
      </div>
    </>
  )
}

function EditClass(props: PartProps) {
  const { organization_id: id } = useOrganization()
  const options = useQuery({
    queryKey: ['class-options', id],
    queryFn: ({ signal }) => getClassOptions(id, signal),
  })
  return (
    <Page title="Sửa lớp">
      {options.isPending && <Loading />}
      {!options.data && options.error && <LoadError error={options.error} retry={() => void options.refetch()} />}
      {options.data && <EditClassForm {...props} options={options.data} />}
    </Page>
  )
}

function EditClassForm({ opened: latest, close, options }: PartProps & { options: ClassOptions }) {
  const { organization_kind: kind } = useOrganization()
  const alone = kind === 'INDIVIDUAL'
  // As it was when the form opened, so that a colleague's change to another field stays.
  const [opened] = useState(latest)
  const [teachers, setTeachers] = useState<TeacherInput[]>(
    opened.teachers.map(({ membership_id, role }) => ({ membership_id, role })),
  )
  const save = useClassChange((id, body: Parameters<typeof updateClass>[2]) => updateClass(id, opened.id, body), close)
  const left = opened.teachers
    .filter((teacher) => !teacher.active)
    .map((teacher) => ({ ...teacher, display_name: `${teacher.display_name} (đã ngừng làm việc)` }))

  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) => {
        const course = value('course').trim() || value('subject').trim()
        const chosen = chosenTeachers(teachers)
        const key = (list: TeacherInput[]) => list.map((teacher) => teacher.membership_id + teacher.role).join()
        const approval = value('needs_approval') === 'on'
        save.mutate({
          ...(value('name') !== opened.name && { name: value('name') }),
          ...((value('subject') !== opened.subject || course !== opened.course) && {
            subject: value('subject'),
            course,
          }),
          ...(!alone && key(chosen) !== key(opened.teachers) && { teachers: chosen }),
          ...(!alone && approval !== opened.needs_approval && { needs_approval: approval }),
        })
      })}
    >
      <ClassFields opened={opened} options={options} error={save.error} />
      {!alone && (
        <>
          <TeachersEditor value={teachers} onChange={setTeachers} people={[...options.teachers, ...left]} />
          <ApprovalField checked={opened.needs_approval} />
        </>
      )}
      <ErrorNote error={save.error} fields={classFields} />
      <SaveButtons busy={save.isPending} close={close} />
    </form>
  )
}

function EditSchedule({ opened, close }: PartProps) {
  const now = today()
  // The schedule of today, or the first one if the class has yet to start.
  const first = opened.schedule.map((slot) => slot.valid_from).sort()[0]
  const start = first > now ? first : now
  const [slots, setSlots] = useState<Slot[]>(() =>
    opened.schedule
      .filter((slot) => slot.valid_from <= start)
      .map(({ weekday, start_time, duration_minutes }) => ({ weekday, start_time, duration_minutes })),
  )
  const next = opened.schedule.find((slot) => slot.valid_from > start)
  // Not the end of the slots of today: that can be where the next ones begin.
  const ends = opened.schedule.map((slot) => slot.valid_to).sort()
  const last = ends[0] ? ends.at(-1) : ''
  const save = useClassChange(
    (id, body: Parameters<typeof setClassSchedule>[2]) => setClassSchedule(id, opened.id, body),
    close,
  )
  return (
    <Page title="Đổi lịch hằng tuần">
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => save.mutate({ from: value('from'), to: value('to'), slots }))}
      >
        <SlotsEditor value={slots} onChange={setSlots} error={save.error} />
        <Field
          label="Áp dụng từ ngày"
          name="from"
          type="date"
          required
          defaultValue={start}
          hint="Các buổi trước ngày này không đổi. Buổi đổi giờ mà đã xếp người dạy thay thì cần xếp lại."
          error={save.error}
        />
        <Field
          label="Đến ngày (không bắt buộc)"
          name="to"
          type="date"
          hint="Để trống nếu lớp học liên tục."
          defaultValue={last}
          error={save.error}
        />
        {next && (
          <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
            Lớp đã đặt trước một lịch khác từ {showDate(next.valid_from)}. Lịch bạn lưu ở đây thay cả lịch đó.
          </p>
        )}
        <p className="rounded-lg bg-slate-100 p-3">
          Từ ngày đó, buổi theo lịch cũ được thay bằng lịch mới. Buổi bạn đã dời, đã hủy, thêm lẻ hoặc đã điểm danh thì
          giữ nguyên; lịch mới trùng với buổi đó thì không thêm buổi nữa.
        </p>
        <ErrorNote error={save.error} fields={['slots', 'from', 'to']} />
        <SaveButtons busy={save.isPending} close={close} />
      </form>
    </Page>
  )
}

function AddSession({ opened, close }: PartProps) {
  const { organization_id: id } = useOrganization()
  const refresh = useRefreshClasses()
  const add = useMutation({
    mutationFn: (body: SessionTime) => addSession(id, opened.id, body),
    onSuccess: async () => {
      await refresh()
      close()
    },
  })
  const { start_time, duration_minutes } = opened.schedule[0] ?? nextSlot([])
  return (
    <Page title="Thêm buổi lẻ">
      <p>Dùng cho buổi học thêm ngoài lịch hằng tuần của lớp {opened.name}.</p>
      <form className="space-y-4" onSubmit={onSubmit((value) => add.mutate(readSessionTime(value)))}>
        <SessionTimeFields time={{ date: today(), start_time, duration_minutes }} error={add.error} />
        <ErrorNote error={add.error} fields={sessionTimeFields} />
        <SaveButtons busy={add.isPending} close={close} />
      </form>
    </Page>
  )
}

function EndClass({ opened, close }: PartProps) {
  const end = useClassChange((id, on: string) => endClass(id, opened.id, { on }), close)
  return (
    <Page title={`Kết thúc lớp ${opened.name}`}>
      <p>
        Mọi học sinh của lớp được ghi là học xong, và các buổi sau ngày cuối bị bỏ. Lớp đã kết thúc thì không mở lại
        được, nhưng vẫn xem lại được.
      </p>
      <form className="space-y-4" onSubmit={onSubmit((value) => end.mutate(value('on')))}>
        <Field
          label="Ngày học cuối của lớp"
          name="on"
          type="date"
          required
          max={today()}
          defaultValue={today()}
          error={end.error}
        />
        <ErrorNote error={end.error} fields={['on']} />
        <div className="grid grid-cols-2 gap-3">
          <Button type="submit" look="danger" busy={end.isPending}>
            Kết thúc lớp
          </Button>
          <Button look="plain" onClick={close}>
            Giữ lại
          </Button>
        </div>
      </form>
    </Page>
  )
}

type Action = Exclude<EnrollmentChange['action'], 'APPROVE' | 'REJECT'>
const actions: Record<Action, { name: string; date: string }> = {
  PAUSE: { name: 'Tạm nghỉ', date: 'Ngày nghỉ đầu tiên' },
  RESUME: { name: 'Học lại', date: 'Ngày học lại đầu tiên' },
  TRANSFER: { name: 'Chuyển sang lớp khác', date: 'Ngày đầu tiên ở lớp mới' },
  COMPLETE: { name: 'Học xong', date: 'Ngày học cuối' },
  WITHDRAW: { name: 'Nghỉ hẳn lớp này', date: 'Ngày học cuối' },
}

function EditEnrollment({ opened, enrollment, close }: PartProps & { enrollment: Enrollment }) {
  const { organization_id: id } = useOrganization()
  const possible = (Object.keys(actions) as Action[]).filter(
    (action) =>
      (action !== 'PAUSE' || enrollment.status === 'ACTIVE') &&
      // Someone who has yet to come back can do so on another day.
      (action !== 'RESUME' || enrollment.status === 'SUSPENDED' || enrollment.paused_to >= today()),
  )
  const [action, setAction] = useState<Action>(possible[0])
  const classes = useQuery({
    queryKey: ['classes', id, false],
    queryFn: ({ signal }) => listClasses(id, false, signal),
    enabled: action === 'TRANSFER',
  })
  const others = classes.data?.filter((other) => other.id !== opened.id)
  const save = useClassChange(
    (organizationId, body: EnrollmentChange) => changeEnrollment(organizationId, opened.id, enrollment.id, body),
    close,
  )
  return (
    <Page title={enrollment.full_name}>
      <p className="text-slate-600">
        Lớp {opened.name}. {describeEnrollment(enrollment)}.
      </p>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          save.mutate({
            action,
            on: value('on'),
            ...(action === 'TRANSFER' && { to_class_id: value('to_class_id') }),
          }),
        )}
      >
        <fieldset>
          <legend className="font-medium">Thay đổi</legend>
          {possible.map((choice) => (
            <label key={choice} className="flex min-h-11 cursor-pointer items-center gap-3">
              <input
                type="radio"
                name="action"
                value={choice}
                checked={action === choice}
                onChange={() => {
                  setAction(choice)
                  save.reset()
                }}
                className="size-5 accent-brand"
              />
              {actions[choice].name}
            </label>
          ))}
        </fieldset>
        {action === 'TRANSFER' && (
          <>
            {classes.isLoading && <Loading />}
            {classes.error && <LoadError error={classes.error} retry={() => void classes.refetch()} />}
            {others?.length === 0 && <p>Chưa có lớp nào khác đang mở.</p>}
            {others && others.length > 0 && (
              <Select label="Lớp mới" id="to_class_id" name="to_class_id" required defaultValue="">
                <option value="" disabled>
                  Chọn
                </option>
                {others.map((other) => (
                  <option key={other.id} value={other.id}>
                    {other.name}
                  </option>
                ))}
              </Select>
            )}
          </>
        )}
        <Field label={actions[action].date} name="on" type="date" required defaultValue={today()} error={save.error} />
        <ErrorNote error={save.error} fields={['on']} />
        <div className="grid grid-cols-2 gap-3">
          <Button type="submit" busy={save.isPending} disabled={action === 'TRANSFER' && !others?.length}>
            Lưu
          </Button>
          <Button look="plain" onClick={close}>
            Hủy
          </Button>
        </div>
      </form>
    </Page>
  )
}
