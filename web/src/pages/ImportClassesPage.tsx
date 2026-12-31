import { useMutation } from '@tanstack/react-query'
import {
  ApiError,
  classImportTemplateUrl,
  importClasses,
  previewClassImport,
  readImportFile,
  type ClassImportColumn,
  type ClassImportRow,
  type ImportResult,
} from '../api/client'
import { codeMessage } from '../api/messages'
import { classColumnNames, showSlot, useRefreshClasses } from '../lib/classes'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import { Button, ErrorNote, LinkButton, Page, TextLink } from '../ui'
import { FilePicker } from '../ui/FilePicker'

export function ImportClassesPage() {
  const { organization_id: id, organization_kind: kind } = useOrganization()
  const refresh = useRefreshClasses()
  const read = useMutation({
    mutationFn: async (file: File) => {
      const content = await readImportFile(file)
      return { name: file.name, content, rows: await previewClassImport(id, content) }
    },
  })
  const save = useMutation({
    mutationFn: (content: Blob) => importClasses(id, content),
    onSuccess: () => refresh(),
  })
  const restart = () => {
    read.reset()
    save.reset()
  }

  if (save.data) return <Done result={save.data} restart={restart} />
  if (read.data) {
    return (
      <Preview
        name={read.data.name}
        rows={read.data.rows}
        busy={save.isPending}
        error={save.error}
        save={() => save.mutate(read.data.content)}
        restart={restart}
      />
    )
  }

  const column =
    read.error instanceof ApiError && read.error.field
      ? classColumnNames[read.error.field as ClassImportColumn]
      : undefined
  return (
    <Page title="Nhập lớp từ Excel">
      <ol className="list-decimal space-y-4 pl-5">
        <li>
          <p>Tải file mẫu, hoặc dùng file của bạn nếu có các cột giống mẫu.</p>
          <a
            href={classImportTemplateUrl}
            download="mau-nhap-lop.xlsx"
            className="inline-flex min-h-11 items-center font-medium text-brand underline"
          >
            Tải file mẫu
          </a>
        </li>
        <li>
          <p>Mỗi lớp ghi một dòng, cần có tên lớp và môn. Lịch học ghi như sau:</p>
          <p className="mt-1 rounded-lg bg-slate-100 p-3">T2, T4 18:00-19:30; T7 8:00-9:30</p>
        </li>
        {kind === 'CENTER' && <li>Mời giáo viên vào danh sách nhân viên trước, để lớp có người dạy ngay khi nhập.</li>}
        <li>Chọn file để xem trước. Chưa có gì được lưu ở bước này.</li>
      </ol>
      <FilePicker busy={read.isPending} pick={(file) => read.mutate(file)} />
      <ErrorNote error={read.error} />
      {column && <p>Cột cần sửa: {column}. Hãy đặt tên cột giống file mẫu.</p>}
      <TextLink to={`/noi-day/${id}/lop`}>Quay lại danh sách</TextLink>
    </Page>
  )
}

function Preview({
  name,
  rows,
  busy,
  error,
  save,
  restart,
}: {
  name: string
  rows: ClassImportRow[]
  busy: boolean
  error: Error | null
  save: () => void
  restart: () => void
}) {
  const ready = rows.filter((row) => row.status === 'READY')
  const existing = rows.filter((row) => row.status === 'DUPLICATE')
  const wrong = rows.filter((row) => row.status === 'ERROR')
  const unknown = [...new Set(ready.flatMap((row) => row.unknown_teachers))]

  return (
    <Page title="Xem trước">
      <p className="wrap-anywhere">
        {name}: {rows.length} dòng. Chưa có gì được lưu.
      </p>

      {wrong.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold text-red-800">{wrong.length} dòng có lỗi, sẽ bị bỏ qua</h2>
          <p>Bạn có thể nhập các dòng đúng trước, rồi sửa file và nhập lại. Lớp đã có sẽ không bị tạo lần nữa.</p>
          <ul className="space-y-3">
            {wrong.map((row) => (
              <li key={row.row} className="space-y-1 rounded-xl border border-red-300 p-4">
                <RowTitle row={row} />
                <ul className="space-y-1 text-sm wrap-anywhere text-red-800">
                  {row.errors.map(({ column, code }) => (
                    <li key={column}>
                      {classColumnNames[column]}
                      {written(row, column) && ` “${written(row, column)}”`}: {codeMessage(code)}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        </section>
      )}

      {existing.length > 0 && (
        <section className="space-y-2">
          <h2 className="text-lg font-semibold">{existing.length} lớp đã có, sẽ bị bỏ qua</h2>
          <p className="break-words">{existing.map((row) => row.name).join(', ')}</p>
        </section>
      )}

      {ready.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">{ready.length} lớp sẽ được tạo</h2>
          <p>Kiểm tra thứ và giờ học giúp mình trước khi nhập.</p>
          <ul className="space-y-3">
            {ready.map((row) => (
              <li key={row.row} className="space-y-1 rounded-xl border border-slate-300 p-4">
                <RowTitle row={row} />
                <ReadyRow row={row} />
              </li>
            ))}
          </ul>
        </section>
      )}

      {unknown.length > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 break-words text-amber-950">
          Chưa rõ là nhân viên nào: {unknown.join(', ')}. Bạn có thể mời họ hoặc sửa tên trong file rồi chọn lại file,
          hoặc cứ nhập rồi xếp người dạy ở từng lớp sau.
        </p>
      )}
      <ErrorNote error={error} />
      <Button className="w-full" busy={busy} disabled={ready.length === 0} onClick={save}>
        {ready.length === 0 ? 'Không có lớp để nhập' : `Nhập ${ready.length} lớp`}
      </Button>
      <Button look="plain" className="w-full" disabled={busy} onClick={restart}>
        Chọn file khác
      </Button>
    </Page>
  )
}

/** What the file says in a refused cell, where the title of the row does not show it. */
function written(row: ClassImportRow, column: ClassImportColumn) {
  if (column === 'schedule') return row.schedule
  if (column === 'from' || column === 'to') return showDate(row[column])
  return ''
}

function RowTitle({ row }: { row: ClassImportRow }) {
  return (
    <div className="break-words">
      <p>
        <span className="font-semibold">{row.name || 'Chưa có tên'}</span>{' '}
        <span className="text-sm text-slate-600">dòng {row.row}</span>
      </p>
      <p className="text-sm text-slate-600">
        {[row.subject, row.course !== row.subject && row.course].filter(Boolean).join(' · ')}
      </p>
    </div>
  )
}

function ReadyRow({ row }: { row: ClassImportRow }) {
  return (
    <div className="text-sm break-words text-slate-600">
      <p>
        {row.teachers.length > 0
          ? row.teachers
              .map(({ display_name: name, role }) => (role === 'ASSISTANT' ? `${name} (trợ giảng)` : name))
              .join(', ')
          : 'Chưa xếp người dạy'}
      </p>
      {row.unknown_teachers.length > 0 && (
        <p className="text-amber-900">Chưa rõ là nhân viên nào: {row.unknown_teachers.join(', ')}</p>
      )}
      {row.slots.map((slot, index) => (
        <p key={index}>{showSlot(slot)}</p>
      ))}
      {row.slots.length > 0 ? (
        <p>
          Từ {showDate(row.from)}
          {row.to && ` đến ${showDate(row.to)}`}
        </p>
      ) : (
        <p className="text-amber-900">Chưa có lịch học</p>
      )}
    </div>
  )
}

function Done({ result, restart }: { result: ImportResult; restart: () => void }) {
  const { organization_id: id } = useOrganization()
  return (
    <Page title={`Đã tạo ${result.added} lớp`}>
      {result.duplicates_skipped > 0 && <p>Bỏ qua {result.duplicates_skipped} lớp đã có.</p>}
      {result.errors_skipped > 0 && (
        <p>Bỏ qua {result.errors_skipped} dòng có lỗi. Sửa các dòng đó trong file rồi nhập lại.</p>
      )}
      <p>Việc tiếp theo: mở từng lớp, chọn cách tính học phí trước rồi mới thêm học sinh.</p>
      <LinkButton to={`/noi-day/${id}/lop`} replace className="w-full">
        Xem danh sách lớp
      </LinkButton>
      <Button look="plain" className="w-full" onClick={restart}>
        Nhập file khác
      </Button>
    </Page>
  )
}
