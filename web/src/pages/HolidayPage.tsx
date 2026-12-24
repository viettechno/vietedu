import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { ApiError, cancelSessions, listClasses, listSessions } from '../api/client'
import { useRefreshClasses } from '../lib/classes'
import { isDate, showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import { Button, ErrorNote, Field, Loading, LoadError, More, Notice, Page, TextLink } from '../ui'

const maxLessons = 1000 // at once, as in api/openapi.yaml

/** Cancels the lessons of some days for several classes at once, as for Tet. */
export function HolidayPage() {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const refresh = useRefreshClasses()
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [reason, setReason] = useState('')
  const [kept, setKept] = useState<string[]>([]) // classes that go on
  const [asking, setAsking] = useState(false)

  const queryKey = ['sessions', id, 'holiday', from, to]
  const sessions = useQuery({
    queryKey,
    queryFn: ({ signal }) => listSessions(id, from, to, '', signal),
    enabled: isDate(from) && isDate(to) && from <= to,
  })
  const active = useQuery({
    queryKey: ['classes', id, false],
    queryFn: ({ signal }) => listClasses(id, false, signal),
  })

  const planned = sessions.data?.filter((session) => session.status === 'SCHEDULED') ?? []
  const marked = sessions.data?.filter((session) => session.status === 'COMPLETED').length ?? 0
  const classes = (active.data ?? [])
    .map(({ id: classId, name }) => ({
      id: classId,
      name,
      lessons: planned.filter((session) => session.class_id === classId),
    }))
    .filter(({ lessons }) => lessons.length > 0)
  const chosen = classes.filter((found) => !kept.includes(found.id))
  const lessons = chosen.flatMap((found) => found.lessons)

  const cancel = useMutation({
    mutationFn: () => cancelSessions(id, { session_ids: lessons.map((lesson) => lesson.id), reason }),
    onSuccess: () => refresh(),
    onError: (error) => {
      if (error instanceof ApiError && error.code === 'sessions_changed') void client.invalidateQueries({ queryKey })
    },
    onSettled: () => setAsking(false),
  })
  const change = (set: () => void) => {
    set()
    setAsking(false)
    cancel.reset()
  }

  const error = sessions.error ?? active.error
  return (
    <Page title="Cho nghỉ nhiều ngày">
      <p>Hủy các buổi học trong những ngày nghỉ, ví dụ nghỉ Tết. Mỗi lần tối đa 42 ngày.</p>
      <div className="grid grid-cols-2 gap-3">
        <Field
          label="Nghỉ từ ngày"
          name="from"
          type="date"
          value={from}
          onChange={(event) => change(() => setFrom(event.target.value))}
        />
        <Field
          label="Đến hết ngày"
          name="to"
          type="date"
          min={from}
          value={to}
          onChange={(event) => change(() => setTo(event.target.value))}
        />
      </div>
      {from && to && from > to && (
        <p role="alert" className="text-red-700">
          Ngày cuối phải sau ngày đầu.
        </p>
      )}
      {cancel.data && (
        <Notice>
          <p>Đã hủy {cancel.data.canceled} buổi.</p>
          <p>Nhớ báo phụ huynh, hệ thống không tự nhắn.</p>
        </Notice>
      )}
      <ErrorNote error={cancel.error} fields={['reason']} />
      {(sessions.isLoading || (sessions.data && active.isPending)) && <Loading />}
      {error && (
        <LoadError
          error={error}
          retry={() => {
            void sessions.refetch()
            void active.refetch()
          }}
        />
      )}
      {sessions.data && active.data && !error && (
        <>
          {marked > 0 && (
            <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
              {marked} buổi trong những ngày này đã điểm danh nên không hủy được.
            </p>
          )}
          {classes.length === 0 ? (
            <p>{cancel.data ? 'Không còn buổi nào' : 'Không có buổi nào'} để hủy trong những ngày này.</p>
          ) : (
            <form className="space-y-4" onSubmit={onSubmit(() => setAsking(true))}>
              <fieldset className="space-y-3">
                <legend className="mb-1 font-medium">
                  {cancel.data ? 'Các lớp còn buổi trong những ngày này' : 'Các lớp nghỉ'}
                </legend>
                {classes.map((found) => (
                  <div key={found.id} className="rounded-xl border border-slate-300 px-4 py-2">
                    <label className="flex min-h-11 cursor-pointer items-center gap-3">
                      <input
                        type="checkbox"
                        checked={!kept.includes(found.id)}
                        onChange={(event) =>
                          change(() =>
                            setKept(event.target.checked ? kept.filter((k) => k !== found.id) : [...kept, found.id]),
                          )
                        }
                        className="size-5 shrink-0 accent-brand"
                      />
                      <span className="min-w-0 break-words">
                        {found.name}, {found.lessons.length} buổi
                      </span>
                    </label>
                    <More title="Xem các buổi">
                      <ul className="space-y-1 pb-2 text-sm">
                        {found.lessons.map((lesson) => (
                          <li key={lesson.id}>
                            {weekdayNames[weekdayOf(lesson.date) - 1]} {showDate(lesson.date)},{' '}
                            {showTime(lesson.start_time, lesson.duration_minutes)}
                          </li>
                        ))}
                      </ul>
                    </More>
                  </div>
                ))}
              </fieldset>
              <Field
                label="Lý do nghỉ"
                name="reason"
                autoComplete="off"
                required
                maxLength={200}
                hint="Ví dụ: nghỉ Tết."
                value={reason}
                onChange={(event) => change(() => setReason(event.target.value))}
                error={cancel.error}
              />
              {lessons.length > maxLessons && (
                <p role="alert" className="text-red-700">
                  Mỗi lần hủy tối đa {maxLessons} buổi. Hãy chọn ít ngày hoặc ít lớp hơn.
                </p>
              )}
              {asking && lessons.length > 0 ? (
                <div role="alert" className="space-y-3 rounded-xl border border-red-300 p-4">
                  <p className="font-medium">
                    Hủy {lessons.length} buổi của {chosen.length} lớp, từ {showDate(from)} đến {showDate(to)}?
                  </p>
                  <p>
                    Đã hủy thì không lấy lại được. Học phí tháng và khóa không giảm: các em được tính là còn nợ buổi bù
                    cho tới khi lớp có buổi thêm hoặc em được xếp học bù.
                  </p>
                  <div className="grid grid-cols-2 gap-3">
                    <Button look="danger" busy={cancel.isPending} onClick={() => cancel.mutate()}>
                      Hủy {lessons.length} buổi
                    </Button>
                    <Button look="plain" disabled={cancel.isPending} onClick={() => setAsking(false)}>
                      Quay lại
                    </Button>
                  </div>
                </div>
              ) : (
                <Button
                  type="submit"
                  look="danger"
                  className="w-full"
                  disabled={lessons.length === 0 || lessons.length > maxLessons}
                >
                  {lessons.length === 0 ? 'Chưa chọn lớp nào' : `Tiếp tục với ${lessons.length} buổi`}
                </Button>
              )}
            </form>
          )}
        </>
      )}
      <TextLink to={`/noi-day/${id}/lich`}>Quay lại lịch học</TextLink>
    </Page>
  )
}
