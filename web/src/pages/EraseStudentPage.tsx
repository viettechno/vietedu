import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import {
  ApiError,
  eraseStudent,
  exportStudentUrl,
  getStudent,
  previewErasure,
  type Erasure,
  type ErasureBlocker,
  type Student,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { Button, Download, ErrorNote, Field, Loading, LoadError, Notice, Page, TextLink } from '../ui'

/** What has to be done first, and the page of the student where it is done. Null is the tuition page of the center. */
const blockers: Record<ErasureBlocker, { what: string; page: string | null; link: string }> = {
  ENROLLED: {
    what: 'Em còn ở trong lớp, hoặc ngày học cuối chưa qua. Hãy cho em nghỉ; nếu nghỉ từ hôm nay thì ngày mai xóa được.',
    page: '',
    link: 'Xem các lớp của em',
  },
  OWED: {
    what: 'Em còn nợ học phí. Hãy thu, hoặc giảm khoản đó về 0.',
    page: '/hoc-phi',
    link: 'Xem học phí của em',
  },
  CREDIT: { what: 'Em còn số dư. Hãy hoàn lại cho phụ huynh.', page: '/thu-tien', link: 'Xem số dư của em' },
  PENDING_PAYMENT: {
    what: 'Có khoản tiền chờ xác nhận. Hãy xác nhận hoặc bỏ khoản đó.',
    page: '/thu-tien',
    link: 'Xem khoản chờ xác nhận',
  },
  UNUSED_SESSIONS: {
    what: 'Em còn buổi đã đóng tiền mà chưa học. Hãy chọn cách xử lý phần đó.',
    page: '/hoc-phi',
    link: 'Xem buổi chưa học',
  },
  TUITION_CHANGED: {
    what: 'Học phí một tháng của em bị lệch so với số buổi, có thể phải trả lại. Hãy tính lại hoặc giữ nguyên khoản đó ở mục Học phí bị lệch.',
    page: null,
    link: 'Xem học phí bị lệch',
  },
}

export function EraseStudentPage() {
  const { organization_id: id } = useOrganization()
  const { studentId = '' } = useParams()
  // Apart from the form, whose queries would ask for a student who is gone.
  const [done, setDone] = useState<Erasure['outcome'] | null>(null)
  if (done) {
    return (
      <Page title="Đã xóa hồ sơ">
        <Notice>
          {done === 'DELETE'
            ? 'Hồ sơ của em đã được xóa hẳn.'
            : 'Tên, ngày sinh, địa chỉ và liên hệ của em đã được xóa. Điểm danh và sổ tiền vẫn còn, không kèm tên.'}
        </Notice>
        <TextLink to={`/noi-day/${id}/hoc-sinh`}>Danh sách học sinh</TextLink>
      </Page>
    )
  }
  return <Preview studentId={studentId} done={setDone} />
}

function Preview({ studentId, done }: { studentId: string; done: (outcome: Erasure['outcome']) => void }) {
  const { organization_id: id } = useOrganization()
  const student = useQuery({
    queryKey: ['student', id, studentId],
    queryFn: ({ signal }) => getStudent(id, studentId, signal),
  })
  const erasure = useQuery({
    queryKey: ['erasure', id, studentId],
    queryFn: ({ signal }) => previewErasure(id, studentId, signal),
    // Money and classes change on other pages, and this has to be true now.
    staleTime: 0,
    gcTime: 0,
  })
  const profile = `/noi-day/${id}/hoc-sinh/${studentId}`
  const error = student.error ?? erasure.error

  if (student.data && erasure.data) {
    return (
      <Page title={`Xóa hồ sơ của ${student.data.full_name}`}>
        <Consequences erasure={erasure.data} student={student.data} />
        {erasure.data.blockers.length > 0 ? (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold">Việc cần xong trước</h2>
            <p>Sau khi xóa thì không còn biết liên hệ với ai về những việc này.</p>
            <ul className="space-y-3">
              {erasure.data.blockers.map((code) => (
                <li key={code} className="rounded-lg bg-amber-50 p-3 text-amber-950">
                  <p>{blockers[code].what}</p>
                  <Link
                    to={blockers[code].page === null ? `/noi-day/${id}/hoc-phi` : profile + blockers[code].page}
                    className="inline-flex min-h-11 items-center font-medium underline"
                  >
                    {blockers[code].link}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ) : (
          <Confirm student={student.data} done={done} />
        )}
        <TextLink to={profile}>Quay lại hồ sơ</TextLink>
      </Page>
    )
  }
  if (error) {
    return (
      <Page title="Không mở được">
        <LoadError
          error={error}
          retry={() => {
            void student.refetch()
            void erasure.refetch()
          }}
        />
        <TextLink to={profile}>Quay lại hồ sơ</TextLink>
      </Page>
    )
  }
  return <Loading />
}

function Consequences({ erasure, student }: { erasure: Erasure; student: Student }) {
  const { organization_id: id } = useOrganization()
  return (
    <section className="space-y-3">
      {erasure.outcome === 'DELETE' ? (
        <p>Em chưa học lớp nào và chưa có khoản tiền nào, nên hồ sơ sẽ được xóa hẳn.</p>
      ) : (
        <>
          <p>
            <strong>Sẽ xóa:</strong> tên, ngày sinh, địa chỉ, liên hệ của phụ huynh, quyền xem của tài khoản phụ huynh,
            lý do giảm học phí của em ở lớp và lý do sửa điểm danh, cả ở các bạn được sửa cùng lần đó.
          </p>
          <p>
            <strong>Vẫn giữ:</strong> điểm danh, sổ tiền và ngày phụ huynh đã đồng ý, dưới mã {student.code} và không
            kèm tên. Lý do điều chỉnh, hoàn tiền, hủy khoản thu và hủy buổi học cũng còn, nên tên người ghi trong đó vẫn
            còn. Mã có tên thì hãy sửa mã trước khi xóa.
          </p>
        </>
      )}
      {student.guardians.some((guardian) => guardian.other_students > 0) && (
        <p>Liên hệ dùng chung với anh chị em thì vẫn còn trong hồ sơ của các em đó.</p>
      )}
      {erasure.reserved_sessions > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Em đang bảo lưu {erasure.reserved_sessions} buổi và sẽ mất các buổi này.
        </p>
      )}
      {erasure.uncharged && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Em còn buổi đã học mà chưa điểm danh hoặc chưa tính tiền. Nếu còn muốn thu thì hãy tính tiền và thu xong
          trước, vì xóa rồi thì không tính được nữa.
        </p>
      )}
      <p>Bản sao lưu của hệ thống còn giữ dữ liệu cũ thêm khoảng 5 đến 10 tuần rồi tự hết.</p>
      <Download href={exportStudentUrl(id, student.id)}>Tải hồ sơ của em trước khi xóa</Download>
    </section>
  )
}

function Confirm({ student, done }: { student: Student; done: (outcome: Erasure['outcome']) => void }) {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const erase = useMutation({
    mutationFn: (code: string) => eraseStudent(id, student.id, code),
    onSuccess: ({ outcome }) => {
      done(outcome)
      // The name is in lists of classes, lessons and money too.
      // What was tapped but not saved in other lessons is only here, and has no names.
      client.removeQueries({ type: 'inactive', predicate: ({ queryKey }) => queryKey[0] !== 'attendance-draft' })
      client.removeQueries({ queryKey: ['student', id, student.id] })
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 'erasure_blocked')
        void client.invalidateQueries({ queryKey: ['erasure', id, student.id] })
    },
  })
  return (
    <form
      className="space-y-4 border-t border-slate-200 pt-5"
      onSubmit={onSubmit((value) => erase.mutate(value('code')))}
    >
      <p className="font-semibold text-red-700">Xóa rồi thì không lấy lại được.</p>
      <Field
        label={`Gõ mã ${student.code} để xác nhận`}
        name="code"
        required
        autoComplete="off"
        autoCapitalize="characters"
        error={erase.error}
      />
      <ErrorNote error={erase.error} fields={['code']} />
      <Button type="submit" look="danger" className="w-full" busy={erase.isPending}>
        Xóa vĩnh viễn
      </Button>
    </form>
  )
}
