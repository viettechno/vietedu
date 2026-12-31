import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  getClass,
  type Class,
  type ClassImportColumn,
  type EnrollmentPeriod,
  type SessionTime,
  type Slot,
  type TeacherInput,
} from '../api/client'
import { addDays, showTime, weekdayNames } from './dates'
import { useOrganization } from './organization'
import { showDate, today } from './students'

export const teacherRoleNames: Record<TeacherInput['role'], string> = { MAIN: 'Dạy chính', ASSISTANT: 'Trợ giảng' }

export const classColumnNames: Record<ClassImportColumn, string> = {
  name: 'Tên lớp',
  subject: 'Môn',
  course: 'Khóa',
  teachers: 'Giáo viên',
  assistants: 'Trợ giảng',
  schedule: 'Lịch học',
  from: 'Học từ ngày',
  to: 'Đến ngày',
}

export const showSlot = ({ weekday, start_time, duration_minutes }: Slot) =>
  `${weekdayNames[weekday - 1]}, ${showTime(start_time, duration_minutes)}`

export const isOpen = ({ status }: EnrollmentPeriod) =>
  status === 'PENDING' || status === 'ACTIVE' || status === 'SUSPENDED'

/** Still comes to class, also when their last day is set but not over. */
export const isCurrent = (enrollment: EnrollmentPeriod) =>
  isOpen(enrollment) || (enrollment.ends_on !== '' && enrollment.ends_on >= today())

/** What the status and the dates of an enrollment mean today. */
export function describeEnrollment(enrollment: EnrollmentPeriod): string {
  const { status, starts_on, ends_on, paused_from, paused_to } = enrollment
  const now = today()
  switch (status) {
    case 'PENDING':
      return `Chờ duyệt, muốn học từ ${showDate(starts_on)}`
    case 'REJECTED':
      return 'Không được duyệt'
    case 'SUSPENDED':
      return `${paused_from > now ? 'Sẽ tạm nghỉ' : 'Tạm nghỉ'} từ ${showDate(paused_from)}`
    case 'ACTIVE':
      if (starts_on > now) return `Bắt đầu học ngày ${showDate(starts_on)}`
      if (paused_to >= now) return `Học lại từ ${showDate(addDays(paused_to, 1))}`
      return `Học từ ${showDate(starts_on)}`
    case 'COMPLETED':
      return `Học xong, từ ${showDate(starts_on)} đến ${showDate(ends_on)}`
    case 'WITHDRAWN':
      if (!ends_on) return 'Đã rút trước khi học'
      if (ends_on >= now) return `Học hết ngày ${showDate(ends_on)} rồi nghỉ`
      return `Đã nghỉ, học từ ${showDate(starts_on)} đến ${showDate(ends_on)}`
  }
}

export function useClass(classId: string) {
  const { organization_id: id } = useOrganization()
  return useQuery({ queryKey: ['class', id, classId], queryFn: ({ signal }) => getClass(id, classId, signal) })
}

/** Makes every page show what a change of classes, lessons or enrollments did. */
export function useRefreshClasses() {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  return async (changed?: Class) => {
    if (changed) {
      const key = ['class', id, changed.id]
      await client.cancelQueries({ queryKey: key })
      client.setQueryData(key, changed)
    }
    void client.invalidateQueries({
      predicate: ({ queryKey }) =>
        queryKey[1] === id &&
        ['class', 'classes', 'class-options', 'sessions', 'owed-makeups', 'student', 'students'].includes(
          String(queryKey[0]),
        ) &&
        !(changed && queryKey[0] === 'class' && queryKey[2] === changed.id),
    })
  }
}

/** Runs change, shows its result everywhere, then runs done. */
export function useClassChange<T>(
  change: (organizationId: string, input: T) => Promise<Class>,
  done?: (changed: Class) => void,
) {
  const { organization_id: id } = useOrganization()
  const refresh = useRefreshClasses()
  return useMutation({
    mutationFn: (input: T) => change(id, input),
    onSuccess: async (changed) => {
      await refresh(changed)
      done?.(changed)
    },
  })
}

export const sessionTimeFields = ['date', 'start_time']
export const readSessionTime = (value: (name: string) => string): SessionTime => ({
  date: value('date'),
  start_time: value('start_time'),
  duration_minutes: Number(value('duration_minutes')),
})

const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3))

/** Whether two lessons of the same day are on at the same time. */
export const overlaps = (a: SessionTime, b: SessionTime) =>
  minutes(a.start_time) < minutes(b.start_time) + b.duration_minutes &&
  minutes(b.start_time) < minutes(a.start_time) + a.duration_minutes

export const classFields = ['name', 'subject', 'course']
export const chosenTeachers = (teachers: TeacherInput[]) => teachers.filter((teacher) => teacher.membership_id !== '')

export const nextSlot = (slots: Slot[]): Slot => {
  const last = slots.at(-1)
  return last ? { ...last, weekday: (last.weekday % 7) + 1 } : { weekday: 1, start_time: '18:00', duration_minutes: 90 }
}
