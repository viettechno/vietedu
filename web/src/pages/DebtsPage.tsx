import { useState } from 'react'
import { listDebts } from '../api/client'
import { useOrganization } from '../lib/organization'
import { dueText, money, useTuition } from '../lib/tuition'
import { Card, Loading, LoadError, Page, TextLink } from '../ui'
import { StudentLine } from '../ui/tuition'

export function DebtsPage() {
  const { organization_id: id } = useOrganization()
  const [overdue, setOverdue] = useState(false)
  const debts = useTuition(['debts', overdue], (org, signal) => listDebts(org, overdue, signal))
  return (
    <Page title="Công nợ">
      <label className="flex min-h-11 cursor-pointer items-center gap-3">
        <input
          type="checkbox"
          className="size-5 shrink-0 accent-brand"
          checked={overdue}
          onChange={(event) => setOverdue(event.target.checked)}
        />
        Chỉ xem em quá hạn
      </label>
      {debts.isPending && <Loading />}
      {debts.isError && !debts.data && <LoadError error={debts.error} retry={() => void debts.refetch()} />}
      {debts.data && (
        <>
          <Card>
            <p className="text-xl font-bold">Còn nợ {money(debts.data.owed)}</p>
            <p>Trong đó quá hạn {money(debts.data.overdue)}.</p>
            {debts.data.credit > 0 && <p>Số dư của học sinh {money(debts.data.credit)}.</p>}
          </Card>
          {debts.data.students.length === 0 && <p>{overdue ? 'Không có em nào quá hạn.' : 'Không em nào còn nợ.'}</p>}
          <ul className="space-y-3">
            {debts.data.students.map((student) => (
              <li key={student.student_id}>
                <Card>
                  <StudentLine student={student} />
                  {student.owed > 0 && (
                    <p>
                      <span className="font-semibold">Còn nợ {money(student.owed)}</span>. {dueText(student.due_on)}.
                    </p>
                  )}
                  {student.overdue > 0 && <p className="font-medium text-red-700">Quá hạn {money(student.overdue)}</p>}
                  {student.credit > 0 && <p>Số dư {money(student.credit)}</p>}
                </Card>
              </li>
            ))}
          </ul>
        </>
      )}
      <TextLink to={`/noi-day/${id}/hoc-phi`}>Về học phí</TextLink>
    </Page>
  )
}
