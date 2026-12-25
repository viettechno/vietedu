import { useState } from 'react'
import {
  createTuitionCharges,
  listTuitionTasks,
  recalculateCharge,
  type ChangedCharge,
  type ChargeTask,
} from '../api/client'
import { useOrganization } from '../lib/organization'
import { today } from '../lib/students'
import {
  describeSessionsLeft,
  explain,
  money,
  showMonth,
  tuitionMethodNames,
  useTuition,
  useTuitionChange,
} from '../lib/tuition'
import { Button, Card, ErrorNote, LinkButton, Loading, LoadError, Page, TextLink } from '../ui'
import { Settle, StudentLine } from '../ui/tuition'

export function TuitionPage() {
  const { organization_id: id } = useOrganization()
  const tasks = useTuition(['tasks'], listTuitionTasks)
  return (
    <Page title="Học phí và công nợ">
      <div className="space-y-3">
        <LinkButton to={`thang/${today().slice(0, 7)}`} className="w-full">
          Chốt học phí tháng
        </LinkButton>
        <LinkButton to={`/noi-day/${id}/thu-tien`} look="plain" className="w-full">
          Thu tiền và nhắc phí
        </LinkButton>
        <LinkButton to="cong-no" look="plain" className="w-full">
          Công nợ
        </LinkButton>
        <LinkButton to="no-cu" look="plain" className="w-full">
          Nhập nợ cũ
        </LinkButton>
        <LinkButton to="cach-tinh" look="plain" className="w-full">
          Cách tính học phí
        </LinkButton>
      </div>
      {tasks.isPending && <Loading />}
      {tasks.isError && !tasks.data && <LoadError error={tasks.error} retry={() => void tasks.refetch()} />}
      {tasks.data && (
        <>
          {Object.values(tasks.data).every((list) => list.length === 0) && <p>Không còn việc nào cần xử lý.</p>}
          {tasks.data.to_charge.length > 0 && <ToCharge tasks={tasks.data.to_charge} />}
          {tasks.data.to_settle.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-lg font-semibold">Còn buổi chưa học ({tasks.data.to_settle.length})</h2>
              <p>Em đã nghỉ, hoặc gói đã hết hạn.</p>
              <ul className="space-y-3">
                {tasks.data.to_settle.map((task) => (
                  <li key={task.enrollment_id}>
                    <Card>
                      <StudentLine student={task}>{task.class_name}</StudentLine>
                      <Settle of={task} />
                    </Card>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {tasks.data.changed.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-lg font-semibold">Học phí bị lệch ({tasks.data.changed.length})</h2>
              <p>Buổi học hoặc điểm danh đã thay đổi sau khi phát hành.</p>
              <ul className="space-y-3">
                {tasks.data.changed.map((charge) => (
                  <li key={charge.charge_id}>
                    <Changed charge={charge} />
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
      <TextLink to={`/noi-day/${id}`}>Về trang chính</TextLink>
    </Page>
  )
}

const refused = ({ consent }: ChargeTask) => consent === 'DECLINED' || consent === 'WITHDRAWN'

function ToCharge({ tasks }: { tasks: ChargeTask[] }) {
  const [chosen, setChosen] = useState<string[]>([])
  const charge = useTuitionChange(
    (id, picked: ChargeTask[]) =>
      createTuitionCharges(id, {
        enrollments: picked.map(({ enrollment_id, packages, amount }) => ({ enrollment_id, packages, amount })),
      }),
    () => setChosen([]),
  )
  const possible = tasks.filter((task) => !refused(task) && !task.waits)
  // As many as one request takes.
  const picked = possible.filter((task) => chosen.includes(task.enrollment_id)).slice(0, 300)
  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold">Cần thu gói buổi hoặc khóa ({tasks.length})</h2>
      {possible.length > 1 && (
        <Button
          look="plain"
          onClick={() => setChosen(picked.length === possible.length ? [] : possible.map((task) => task.enrollment_id))}
        >
          {picked.length === possible.length ? 'Bỏ chọn tất cả' : 'Chọn tất cả'}
        </Button>
      )}
      <ul className="space-y-3">
        {tasks.map((task) => (
          <li key={task.enrollment_id}>
            <Card>
              <StudentLine
                student={task}
              >{`${task.class_name}, ${tuitionMethodNames[task.method].toLowerCase()}`}</StudentLine>
              {task.method === 'PACKAGE' && (
                <p>{task.packages === 0 ? 'Chưa có gói nào.' : `${describeSessionsLeft(task.sessions_left)}.`}</p>
              )}
              {task.method === 'COURSE' && <Unclear task={task} />}
              {refused(task) ? (
                <p className="text-sm">Phụ huynh không cho dùng dữ liệu của em nên không thu khoản mới.</p>
              ) : task.waits ? (
                <p className="text-sm">
                  Phát hành khoản kia của em trước đã, vì hai lớp cùng dùng buổi bảo lưu của em.
                </p>
              ) : (
                <label className="flex min-h-11 cursor-pointer items-center gap-3">
                  <input
                    type="checkbox"
                    className="size-5 shrink-0 accent-brand"
                    disabled={charge.isPending}
                    checked={chosen.includes(task.enrollment_id)}
                    onChange={(event) =>
                      setChosen(
                        event.target.checked
                          ? [...chosen, task.enrollment_id]
                          : chosen.filter((id) => id !== task.enrollment_id),
                      )
                    }
                  />
                  <span>
                    <span className="sr-only">{task.full_name}: </span>
                    {task.sessions > 0
                      ? `Thu ${task.sessions} buổi, ${money(task.amount)}`
                      : 'Ghi nhận, không phải đóng'}
                  </span>
                </label>
              )}
            </Card>
          </li>
        ))}
      </ul>
      <ErrorNote error={charge.error} />
      {picked.length > 0 && (
        <div className="sticky bottom-0 bg-white py-3">
          <Button className="w-full" busy={charge.isPending} onClick={() => charge.mutate(picked)}>
            Phát hành cho {picked.length} em, {money(picked.reduce((sum, task) => sum + task.amount, 0))}
          </Button>
        </div>
      )}
    </section>
  )
}

/** Why the course of a student was not charged when they enrolled. */
function Unclear({ task }: { task: ChargeTask }) {
  if (task.reserved > 0 && task.sessions > 0)
    return (
      <p>
        Em học lại, đã trừ {task.reserved} buổi bảo lưu mà vẫn còn {task.sessions} buổi. Nếu em phải bắt đầu từ buổi
        muộn hơn, hãy cho em nghỉ lớp này rồi ghi danh lại với ngày đúng.
      </p>
    )
  if (task.reserved > 0) return <p>Trừ {task.reserved} buổi bảo lưu, không thu thêm.</p>
  if (task.sessions === 0)
    return (
      <p>
        Lớp đã học đủ số buổi của khóa trước khi em vào. Nếu em vẫn phải đóng, ghi nhận rồi bấm Điều chỉnh ở học phí của
        em.
      </p>
    )
}

function Changed({ charge }: { charge: ChangedCharge }) {
  const { before, after } = charge
  const decide = useTuitionChange((id, apply: boolean) =>
    recalculateCharge(id, charge.charge_id, { amount: after.amount, apply }),
  )
  return (
    <Card>
      <StudentLine student={charge}>{`${charge.class_name}, ${showMonth(charge.month)}`}</StudentLine>
      <dl className="space-y-1">
        <dt className="text-sm text-slate-600">Đã phát hành</dt>
        <dd>
          {money(before.amount)} ({explain(before)})
        </dd>
        <dt className="text-sm text-slate-600">Tính lại</dt>
        <dd>
          {money(after.amount)} ({explain(after)})
        </dd>
      </dl>
      <ErrorNote error={decide.error} />
      <div className="grid grid-cols-2 gap-3">
        <Button busy={decide.isPending} onClick={() => decide.mutate(true)}>
          {after.amount < before.amount ? 'Giảm' : 'Tăng'} {money(Math.abs(after.amount - before.amount))}
        </Button>
        <Button look="plain" disabled={decide.isPending} onClick={() => decide.mutate(false)}>
          Giữ nguyên
        </Button>
      </div>
    </Card>
  )
}
