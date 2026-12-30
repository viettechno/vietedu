import { useState } from 'react'
import {
  ApiError,
  addOpeningSessions,
  reverseOpeningSessions,
  type ClassTuition,
  type EnrollmentTuition,
  type OpeningSessions,
  type TuitionPolicy,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { describeOpening, money, readMoney, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, Field, Page, SaveButtons } from '../ui'
import { MoneyField } from '../ui/tuition'

type Entry = Parameters<typeof addOpeningSessions>[2]['students'][number]

/** Enters what the students of a class had left of packages bought before the center used VietClass. */
export function CarriedOver({
  tuition,
  policies,
  close,
}: {
  tuition: ClassTuition
  policies: TuitionPolicy[]
  close: () => void
}) {
  const [empty, setEmpty] = useState(false)
  const save = useTuitionChange(
    (id, students: Entry[]) => addOpeningSessions(id, tuition.class_id, { students }),
    close,
  )
  const rows = tuition.enrollments.filter((one) => one.can_carry)
  const ids = rows.map((one) => one.enrollment_id)
  const priceOf = (one: EnrollmentTuition) =>
    policies.find((policy) => policy.id === (one.policy_id ?? tuition.policy_id))?.current.amount
  return (
    <Page title="Nhập gói mang sang">
      <p>
        Dành cho em đã mua gói buổi trước khi trung tâm dùng phần mềm và chưa học hết. Các buổi này được trừ trước,
        không tạo phiếu thu và không tính là tiền mới nhận.
      </p>
      <p>
        Ghi số buổi còn lại <strong>trước buổi đầu tiên điểm danh trên phần mềm</strong>. Em nào không có thì để trống.
        Nếu em còn thiếu tiền gói cũ, hãy nhập phần thiếu ở mục nợ cũ.
      </p>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => {
          const students = rows
            .filter((one) => value(`sessions-${one.enrollment_id}`) !== '')
            .map((one) => ({
              enrollment_id: one.enrollment_id,
              sessions: Number(value(`sessions-${one.enrollment_id}`)),
              unit_price: readMoney(value(`price-${one.enrollment_id}`)),
              packages: one.packages,
              unpaid_package: one.unpaid_package,
            }))
          setEmpty(students.length === 0)
          if (students.length > 0) save.mutate(students)
        })}
      >
        {/* What is changed while it is being saved would be lost. */}
        <fieldset disabled={save.isPending} className="space-y-4">
          {rows.length === 0 && <p>Mọi em trong lớp đã có gói mang sang.</p>}
          <ul className="space-y-3">
            {rows.map((one) => (
              <li key={one.enrollment_id}>
                <Card>
                  <p className="font-semibold break-words">
                    {one.full_name} <span className="text-sm font-normal text-slate-600">{one.code}</span>
                  </p>
                  {save.error instanceof ApiError && save.error.field === one.enrollment_id && (
                    <ErrorNote error={save.error} />
                  )}
                  {one.attended > 0 && (
                    <p className="text-sm">
                      Đã học {one.attended} buổi từ khi dùng phần mềm, sẽ trừ vào số buổi bạn nhập.
                    </p>
                  )}
                  {one.unpaid_package > 0 && (
                    <p className="text-sm">
                      Gói {money(one.unpaid_package)} chưa đóng sẽ được hủy khi bạn nhập số buổi cho em.
                    </p>
                  )}
                  <Field
                    label={`Số buổi ${one.full_name} còn lại`}
                    name={`sessions-${one.enrollment_id}`}
                    type="number"
                    inputMode="numeric"
                    min={1}
                    max={200}
                  />
                  <MoneyField
                    label="Giá đã đóng cho một buổi"
                    name={`price-${one.enrollment_id}`}
                    defaultAmount={priceOf(one)}
                    hint="Dùng khi hoàn tiền các buổi chưa học."
                  />
                </Card>
              </li>
            ))}
          </ul>
        </fieldset>
        {empty && (
          <p role="alert" className="rounded-lg bg-amber-50 p-3 text-amber-950">
            Chưa có em nào được nhập số buổi.
          </p>
        )}
        <ErrorNote error={save.error} fields={ids} />
        {rows.length > 0 ? (
          <SaveButtons busy={save.isPending} close={close} />
        ) : (
          <Button look="plain" onClick={close}>
            Quay lại
          </Button>
        )}
      </form>
    </Page>
  )
}

export function UndoCarriedOver({ enrollment, opening }: { enrollment: EnrollmentTuition; opening: OpeningSessions }) {
  const [asked, setAsked] = useState(false)
  const undo = useTuitionChange(
    (id, packageId: string) => reverseOpeningSessions(id, enrollment.enrollment_id, packageId),
    () => setAsked(false),
  )
  return (
    <>
      <p className="text-sm break-words">{describeOpening(opening)}.</p>
      {asked ? (
        <div className="space-y-3">
          <p>
            Chỉ hủy khi nhập nhầm.
            {opening.left < opening.sessions &&
              ` ${opening.sessions - opening.left} buổi em đã học sẽ trừ vào gói khác, hoặc thành học vượt gói.`}{' '}
            Bạn nhập lại được ngay sau đó.
          </p>
          <ErrorNote error={undo.error} />
          <div className="grid grid-cols-2 gap-3">
            <Button look="danger" busy={undo.isPending} onClick={() => undo.mutate(opening.id)}>
              Hủy gói này
            </Button>
            <Button
              look="plain"
              onClick={() => {
                setAsked(false)
                undo.reset()
              }}
            >
              Để nguyên
            </Button>
          </div>
        </div>
      ) : (
        <Button
          look="plain"
          aria-label={`Hủy gói mang sang của ${enrollment.full_name}`}
          onClick={() => setAsked(true)}
        >
          Hủy gói mang sang
        </Button>
      )}
    </>
  )
}
