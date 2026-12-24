import { skipToken, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ApiError,
  getAttendance,
  markAttendance,
  type Attendance,
  type AttendanceSheet,
  type AttendanceStatus,
} from '../api/client'
import { useOrganization } from './organization'

export const statusNames: Record<AttendanceStatus, string> = {
  PRESENT: 'Có mặt',
  LATE: 'Đi muộn',
  ABSENT: 'Vắng',
  EXCUSED: 'Có phép',
  NOT_MARKED: 'Chưa điểm danh',
}
export const choices = ['PRESENT', 'LATE', 'ABSENT', 'EXCUSED'] as const

/** What was tapped but not saved yet, for the version of the student that was on the screen. */
type Draft = Record<string, { status: AttendanceStatus; version: number }>

const reloads = ['attendance_changed', 'consent_refused', 'session_not_today', 'conflict']

export function useAttendance(sessionId: string) {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const queryKey = ['attendance', id, sessionId]
  // In the cache, not in the page: leaving before saving, as with the phone's
  // back button, loses nothing. Signing out clears it.
  const draftKey = ['attendance-draft', id, sessionId]
  const { data: draft = {} } = useQuery<Draft>({
    queryKey: draftKey,
    queryFn: skipToken,
    initialData: {},
    staleTime: Infinity,
    gcTime: Infinity,
  })
  const sheet = useQuery({ queryKey, queryFn: ({ signal }) => getAttendance(id, sessionId, signal) })

  // Once someone else has changed a student, what was tapped before no longer counts.
  const pending = (student: Attendance) => {
    const tapped = draft[student.student_id]
    return tapped?.version === student.version && tapped.status !== student.status && student.markable
      ? tapped.status
      : undefined
  }
  const changed = sheet.data?.students.filter((student) => pending(student)) ?? []

  const save = useMutation({
    mutationFn: (reason: string) =>
      markAttendance(id, sessionId, {
        marks: changed.map((student) => ({
          student_id: student.student_id,
          status: pending(student)!,
          version: student.version,
        })),
        reason,
      }),
    onSuccess: async (saved: AttendanceSheet) => {
      await client.cancelQueries({ queryKey })
      client.setQueryData(queryKey, saved)
      // Only what was sent: someone may have gone on tapping meanwhile.
      client.setQueryData<Draft>(draftKey, (kept = {}) =>
        Object.fromEntries(
          Object.entries(kept).filter(
            ([id, { version }]) => saved.students.find((s) => s.student_id === id)?.version === version,
          ),
        ),
      )
      void client.invalidateQueries({ queryKey: ['sessions', id] })
    },
    onError: (error) => {
      if (error instanceof ApiError && reloads.includes(error.code ?? '')) void client.invalidateQueries({ queryKey })
    },
  })

  const mark = (students: Attendance[], status: AttendanceStatus) => {
    if (save.isSuccess) save.reset()
    client.setQueryData<Draft>(draftKey, (before) => ({
      ...before,
      ...Object.fromEntries(students.map((s) => [s.student_id, { status, version: s.version }])),
    }))
  }

  return {
    sheet,
    save,
    mark,
    changed,
    statusOf: (student: Attendance) => pending(student) ?? student.status,
    needsReason: sheet.data?.ended === true && changed.some((student) => student.status !== 'NOT_MARKED'),
  }
}
