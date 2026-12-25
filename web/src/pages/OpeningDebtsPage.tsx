import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import {
  ApiError,
  addOpeningDebts,
  listOpeningDebts,
  listStudents,
  type OpeningDebt,
  type StudentSummary,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { today } from '../lib/students'
import { dueText, money, readMoney, useTuition, useTuitionChange } from '../lib/tuition'
import { useSettled } from '../lib/useSettled'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Notice, Page, TextLink } from '../ui'
import { ConsentBadge } from '../ui/students'
import { MoneyField, StudentLine } from '../ui/tuition'

// As many as are easy to check at a glance; the server takes more.
const most = 50

/** What students owed before the center came here. */
export function OpeningDebtsPage() {
  const { organization_id: id } = useOrganization()
  const query = useTuition(['opening-debts'], listOpeningDebts)
  const debts = query.data?.debts
  return (
    <Page title="Nhập nợ cũ">
      <p>
        Dành cho học phí các em còn nợ từ trước khi dùng phần mềm. Mỗi em nhập một lần, gộp mọi khoản cũ. Nợ này sẽ nằm
        trong công nợ, được nhắc phí và thu tiền như các khoản khác.
      </p>
      {query.isPending && <Loading />}
      {!debts && query.error && <LoadError error={query.error} retry={() => void query.refetch()} />}
      {debts && <OpeningForm debts={debts} />}
      {debts && debts.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Đã nhập ({debts.length})</h2>
          <p>Nhập nhầm thì bấm tên em rồi bấm Điều chỉnh ở khoản nợ cũ.</p>
          <ul className="space-y-3">
            {debts.map((debt) => (
              <li key={debt.charge_id}>
                <Card>
                  <StudentLine student={debt} />
                  <p>
                    {money(debt.cost)}
                    {debt.note && `, ${debt.note}`}. {dueText(debt.due_on)}.
                  </p>
                  {debt.owed < debt.cost && (
                    <p>{debt.owed > 0 ? `Còn phải đóng ${money(debt.owed)}.` : 'Đã đóng đủ.'}</p>
                  )}
                </Card>
              </li>
            ))}
          </ul>
        </section>
      )}
      <TextLink to={`/noi-day/${id}/hoc-phi`}>Về học phí</TextLink>
    </Page>
  )
}

function OpeningForm({ debts }: { debts: OpeningDebt[] }) {
  const [added, setAdded] = useState<StudentSummary[]>([])
  const save = useTuitionChange(
    (id, body: Parameters<typeof addOpeningDebts>[1]) => addOpeningDebts(id, body),
    () => setAdded([]),
  )
  const has = new Set(debts.map((debt) => debt.student_id))
  // A colleague may have entered someone in the meantime.
  const rows = added.filter((student) => !has.has(student.id))
  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        save.mutate({
          due_on: value('due_on'),
          debts: rows.map(({ id }) => ({
            student_id: id,
            amount: readMoney(value(`amount-${id}`)),
            note: value(`note-${id}`).trim(),
          })),
        }),
      )}
    >
      {/* What is changed while it is being saved would be lost. */}
      <fieldset disabled={save.isPending} className="space-y-4">
        {rows.length < most ? (
          <StudentSearch
            taken={(id) => has.has(id) || rows.some((row) => row.id === id)}
            add={(student) => {
              save.reset()
              setAdded([...rows, student])
            }}
          />
        ) : (
          <p>Lưu {most} em này trước rồi nhập tiếp.</p>
        )}
        {save.isSuccess && rows.length === 0 && <Notice>Đã nhập nợ cũ.</Notice>}
        {rows.length === 0 && <ErrorNote error={save.error} />}
        {rows.length > 0 && (
          <>
            <ul className="space-y-3">
              {rows.map((student) => (
                <li key={student.id}>
                  <Card>
                    <p className="font-semibold break-words">
                      {student.full_name} <span className="text-sm font-normal text-slate-600">{student.code}</span>
                    </p>
                    {save.error instanceof ApiError && save.error.field === student.id && (
                      <ErrorNote error={save.error} />
                    )}
                    <MoneyField label={`Số tiền ${student.full_name} còn nợ`} name={`amount-${student.id}`} required />
                    <Field
                      label="Nợ của khoản nào (không bắt buộc)"
                      name={`note-${student.id}`}
                      autoComplete="off"
                      maxLength={100}
                      hint="Phụ huynh thấy dòng này. Ví dụ: học phí tháng 11."
                    />
                    <Button
                      look="plain"
                      aria-label={`Bỏ ${student.full_name}`}
                      onClick={() => {
                        save.reset()
                        setAdded(rows.filter((row) => row.id !== student.id))
                      }}
                    >
                      Bỏ em này
                    </Button>
                  </Card>
                </li>
              ))}
            </ul>
            <Field
              label="Hạn đóng"
              name="due_on"
              type="date"
              required
              defaultValue={today()}
              hint="Dùng cho mọi em ở trên. Ngày đã qua thì khoản nợ được tính là quá hạn."
              error={save.error}
            />
            <ErrorNote error={save.error} fields={['due_on', ...rows.map((row) => row.id)]} />
            <Button type="submit" className="w-full" busy={save.isPending}>
              Lưu nợ cũ của {rows.length} em
            </Button>
          </>
        )}
      </fieldset>
    </form>
  )
}

function StudentSearch({ taken, add }: { taken: (id: string) => boolean; add: (student: StudentSummary) => void }) {
  const { organization_id: id } = useOrganization()
  const [text, setText] = useState('')
  const [archived, setArchived] = useState(false)
  const q = useSettled(text.trim())
  const view = archived ? 'archived' : 'active'
  const students = useQuery({
    queryKey: ['students', id, view, q, 'first'],
    queryFn: ({ signal }) => listStudents(id, { q, view }, 1, signal),
    enabled: q !== '',
    placeholderData: keepPreviousData,
  })
  const page = q ? students.data : undefined
  return (
    <div className="space-y-3">
      <input
        type="search"
        aria-label="Tìm học sinh"
        placeholder="Tên, mã hoặc số điện thoại phụ huynh"
        maxLength={100}
        value={text}
        onChange={(event) => setText(event.target.value)}
        // Enter searches, which happens anyway; it must not submit the form.
        onKeyDown={(event) => event.key === 'Enter' && event.preventDefault()}
        className="block min-h-11 w-full rounded-lg border border-slate-400 bg-white px-3 text-base"
      />
      <label className="flex min-h-11 cursor-pointer items-center gap-3">
        <input
          type="checkbox"
          className="size-5 shrink-0 accent-brand"
          checked={archived}
          onChange={(event) => setArchived(event.target.checked)}
        />
        Tìm trong các em đã ngừng học
      </label>
      {q && students.isPending && <Loading />}
      {q && students.error && <LoadError error={students.error} retry={() => void students.refetch()} />}
      {page?.students.length === 0 && <p>Không tìm thấy em nào.</p>}
      <ul className="divide-y divide-slate-200">
        {page?.students.map((student) => {
          const refused = student.consent === 'DECLINED' || student.consent === 'WITHDRAWN'
          return (
            <li key={student.id} className="flex items-center justify-between gap-3 py-2">
              <div className="min-w-0">
                <p className="font-medium break-words">{student.full_name}</p>
                <p className="text-sm text-slate-600">{student.code}</p>
                {refused && <ConsentBadge status={student.consent} />}
              </div>
              {!refused && (
                <Button
                  look="plain"
                  className="shrink-0"
                  aria-label={`Thêm ${student.full_name}, ${student.code}`}
                  disabled={taken(student.id)}
                  onClick={() => {
                    add(student)
                    setText('')
                  }}
                >
                  {taken(student.id) ? 'Đã có' : 'Thêm'}
                </Button>
              )}
            </li>
          )
        })}
      </ul>
      {page && page.total > page.students.length && <p>Còn nhiều em khác. Gõ thêm để tìm đúng em.</p>}
    </div>
  )
}
