import { useState } from 'react'
import { useParams } from 'react-router-dom'
import { getTuitionMonth, issueTuitionMonth, type MonthLine, type TuitionMonth } from '../api/client'
import { addDays } from '../lib/dates'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { today } from '../lib/students'
import { addMonths, explain, money, showMonth, useTuition, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, Field, LinkButton, Loading, LoadError, More, Notice, Page, TextLink } from '../ui'
import { StudentLine } from '../ui/tuition'

const waitingReasons: Record<Exclude<MonthLine['state'], 'READY'>, string> = {
  WAITING: 'Thu cuối tháng, chờ hết kỳ mới phát hành.',
  REFUSED: 'Phụ huynh không cho dùng dữ liệu của em nên không thu khoản mới.',
}

export function TuitionMonthPage() {
  const { organization_id: id } = useOrganization()
  const { month = '' } = useParams()
  const query = useTuition(['month', month], (org, signal) => getTuitionMonth(org, month, signal))
  const now = today().slice(0, 7)
  const url = `/noi-day/${id}/hoc-phi`
  const back = <TextLink to={url}>Về học phí</TextLink>

  if (query.isPending) return <Loading />
  if (!query.data) {
    return (
      <Page title="Không mở được">
        <LoadError error={query.error} retry={() => void query.refetch()} />
        {back}
      </Page>
    )
  }
  return (
    <Page title={`Học phí ${showMonth(month)}`}>
      <nav aria-label="Đổi tháng" className="grid grid-cols-2 gap-3">
        {month > addMonths(now, -12) ? (
          <LinkButton look="plain" to={`${url}/thang/${addMonths(month, -1)}`}>
            Tháng trước
          </LinkButton>
        ) : (
          <span />
        )}
        {month <= now && (
          <LinkButton look="plain" to={`${url}/thang/${addMonths(month, 1)}`}>
            Tháng sau
          </LinkButton>
        )}
      </nav>
      <Month key={month} data={query.data} />
      {back}
    </Page>
  )
}

function Month({ data }: { data: TuitionMonth }) {
  const { organization_id: id } = useOrganization()
  const [excluded, setExcluded] = useState<string[]>([])
  const issue = useTuitionChange(
    (id, due_on: string) => issueTuitionMonth(id, data.month, { revision: data.revision, due_on, excluded }),
    () => setExcluded([]),
  )
  const ready = data.lines.filter((line) => line.state === 'READY')
  const waiting = data.lines.filter((line) => line.state !== 'READY')
  const chosen = ready.filter((line) => !excluded.includes(line.enrollment_id))
  return (
    <>
      {issue.isSuccess && <Notice>Đã phát hành.</Notice>}
      {data.issued_count > 0 && (
        <p>
          Đã phát hành {data.issued_count} khoản, tổng {money(data.issued_amount)}.
        </p>
      )}
      {data.lines.length === 0 && (
        <p>{data.issued_count > 0 ? 'Không còn khoản nào cần phát hành.' : 'Tháng này không có ai đóng theo tháng.'}</p>
      )}
      {data.classes.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Nên xem lại trước khi phát hành</h2>
          <ul className="space-y-3">
            {data.classes.map((of) => (
              <li key={of.class_id} className="rounded-xl bg-amber-50 p-4 text-amber-950">
                <p className="font-semibold break-words">{of.class_name}</p>
                {of.unmarked > 0 && <p>Còn {of.unmarked} buổi chưa điểm danh xong.</p>}
                {of.no_policy > 0 && (
                  <p>
                    {of.no_policy} em chưa có cách tính học phí.{' '}
                    <TextLink to={`/noi-day/${id}/lop/${of.class_id}/hoc-phi`}>Chọn</TextLink>
                  </p>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
      {waiting.length > 0 && (
        <More title={`Chưa phát hành được (${waiting.length})`}>
          <ul className="space-y-3">
            {waiting.map((line) => (
              <li key={line.enrollment_id}>
                <Card>
                  <StudentLine student={line}>{line.class_name}</StudentLine>
                  <p>{waitingReasons[line.state as keyof typeof waitingReasons]}</p>
                </Card>
              </li>
            ))}
          </ul>
        </More>
      )}
      {ready.length > 0 && (
        <form className="space-y-3" onSubmit={onSubmit((value) => issue.mutate(value('due_on')))}>
          <h2 className="text-lg font-semibold">Sẽ phát hành ({chosen.length})</h2>
          <p>Bỏ chọn em nào thì em đó để lại lần sau.</p>
          <ul className="divide-y divide-slate-200 rounded-xl border border-slate-300">
            {ready.map((line) => (
              <li key={line.enrollment_id}>
                <label className="flex min-h-11 cursor-pointer items-start gap-3 p-4">
                  <input
                    type="checkbox"
                    className="mt-1 size-5 shrink-0 accent-brand"
                    checked={!excluded.includes(line.enrollment_id)}
                    onChange={(event) =>
                      setExcluded(
                        event.target.checked
                          ? excluded.filter((id) => id !== line.enrollment_id)
                          : [...excluded, line.enrollment_id],
                      )
                    }
                  />
                  <span className="min-w-0 flex-1 break-words">
                    <span className="flex flex-wrap justify-between gap-x-3 font-semibold">
                      <span>{line.full_name}</span>
                      <span>{money(line.calculation.amount)}</span>
                    </span>
                    <span className="block text-sm text-slate-600">
                      {line.class_name}: {explain(line.calculation)}
                    </span>
                  </span>
                </label>
              </li>
            ))}
          </ul>
          <Field
            label="Hạn đóng"
            name="due_on"
            type="date"
            required
            min={today()}
            defaultValue={addDays(today(), 7)}
            error={issue.error}
          />
          <ErrorNote error={issue.error} fields={['due_on']} />
          <div className="sticky bottom-0 bg-white py-3">
            <Button type="submit" className="w-full" busy={issue.isPending} disabled={chosen.length === 0}>
              Phát hành {chosen.length} khoản, {money(chosen.reduce((sum, line) => sum + line.calculation.amount, 0))}
            </Button>
          </div>
        </form>
      )}
    </>
  )
}
