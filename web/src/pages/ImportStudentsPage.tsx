import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import {
  ApiError,
  importStudents,
  importTemplateUrl,
  previewImport,
  readImportFile,
  type ImportColumn,
  type ImportPreview,
  type ImportResult,
  type ImportRow,
} from '../api/client'
import { codeMessage } from '../api/messages'
import { useOrganization } from '../lib/organization'
import { columnNames, showDate } from '../lib/students'
import { Button, ErrorNote, LinkButton, More, Notice, Page, TextLink } from '../ui'

export function ImportStudentsPage() {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const read = useMutation({
    mutationFn: async (file: File) => {
      const content = await readImportFile(file)
      return { name: file.name, content, preview: await previewImport(id, content) }
    },
  })
  const save = useMutation({
    mutationFn: ({ content, add }: { content: Blob; add: number[] }) => importStudents(id, content, add),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['students', id] }),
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
        preview={read.data.preview}
        busy={save.isPending}
        error={save.error}
        save={(add) => save.mutate({ content: read.data.content, add })}
        restart={restart}
      />
    )
  }

  const missing =
    read.error instanceof ApiError && read.error.code === 'missing_columns' && read.error.field
      ? columnNames[read.error.field as ImportColumn]
      : undefined
  return (
    <Page title="Nhập từ Excel">
      <ol className="list-decimal space-y-4 pl-5">
        <li>
          <p>Tải file mẫu, hoặc dùng file của bạn nếu có các cột giống mẫu.</p>
          <a
            href={importTemplateUrl}
            download="mau-nhap-hoc-sinh.xlsx"
            className="inline-flex min-h-11 items-center font-medium text-brand underline"
          >
            Tải file mẫu
          </a>
        </li>
        <li>
          Điền tên học sinh, tên và số điện thoại hoặc email của phụ huynh, và phụ huynh đã đồng ý cho dùng dữ liệu hay
          chưa. Em nào đã có đồng ý thì điền thêm hình thức, ngày và nơi giữ bằng chứng.
        </li>
        <li>Chọn file để xem trước. Chưa có gì được lưu ở bước này.</li>
      </ol>
      <label className="flex min-h-11 cursor-pointer items-center justify-center rounded-lg bg-brand px-4 font-medium text-white focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-teal-600 hover:bg-brand-dark">
        {read.isPending ? 'Đang đọc file…' : 'Chọn file Excel'}
        <input
          type="file"
          accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
          className="sr-only"
          disabled={read.isPending}
          onChange={(event) => {
            const file = event.target.files?.[0]
            // So that choosing the same file again, once corrected, counts as a change.
            event.target.value = ''
            if (file) read.mutate(file)
          }}
        />
      </label>
      <ErrorNote error={read.error} />
      {missing && <p>Cột còn thiếu: {missing}. Hãy đặt tên cột giống file mẫu.</p>}
      <TextLink to={`/noi-day/${id}/hoc-sinh`}>Quay lại danh sách</TextLink>
    </Page>
  )
}

function Preview({
  name,
  preview,
  busy,
  error,
  save,
  restart,
}: {
  name: string
  preview: ImportPreview
  busy: boolean
  error: Error | null
  save: (addDuplicates: number[]) => void
  restart: () => void
}) {
  const [added, setAdded] = useState<number[]>([])
  const { rows } = preview
  const ready = rows.filter((row) => row.status === 'READY')
  const duplicates = rows.filter((row) => row.status === 'DUPLICATE')
  const wrong = rows.filter((row) => row.status === 'ERROR')
  const count = ready.length + added.length
  const withoutConsent = rows.filter(
    (row) => !row.consent && (row.status === 'READY' || added.includes(row.row)),
  ).length

  return (
    <Page title="Xem trước">
      <p className="wrap-anywhere">
        {name}: {rows.length} dòng. Chưa có gì được lưu.
      </p>
      {preview.already_imported && <Notice>Đúng file này đã được nhập trước đó, nên không nhập lại được.</Notice>}

      {wrong.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold text-red-800">{wrong.length} dòng có lỗi, sẽ bị bỏ qua</h2>
          <p>Bạn có thể nhập các dòng đúng trước, rồi sửa file và nhập lại. Em đã có hồ sơ sẽ không bị thêm lần nữa.</p>
          <ul className="space-y-3">
            {wrong.map((row) => (
              <li key={row.row} className="space-y-1 rounded-xl border border-red-300 p-4">
                <RowTitle row={row} />
                <ul className="text-sm text-red-800">
                  {row.errors.map((e) => (
                    <li key={e.column}>
                      {columnNames[e.column]}: {codeMessage(e.code)}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        </section>
      )}

      {duplicates.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">{duplicates.length} dòng có thể trùng</h2>
          <p>Các dòng này được bỏ qua. Nếu là học sinh khác, hãy đánh dấu để thêm.</p>
          <ul className="space-y-3">
            {duplicates.map((row) => (
              <li key={row.row} className="space-y-1 rounded-xl border border-amber-300 p-4">
                <RowTitle row={row} />
                <p className="text-sm break-words">{sameAs(row)}</p>
                {!row.duplicate_of?.certain && (
                  <label className="flex min-h-11 cursor-pointer items-center gap-3">
                    <input
                      type="checkbox"
                      className="size-5 accent-brand"
                      checked={added.includes(row.row)}
                      onChange={(event) =>
                        setAdded(event.target.checked ? [...added, row.row] : added.filter((n) => n !== row.row))
                      }
                    />
                    Vẫn thêm dòng {row.row}
                  </label>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      {ready.length > 0 && (
        <More title={`${ready.length} dòng sẵn sàng`}>
          <ul className="divide-y divide-slate-200">
            {ready.map((row) => (
              <li key={row.row} className="py-3">
                <RowTitle row={row} />
              </li>
            ))}
          </ul>
        </More>
      )}

      {withoutConsent > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          {withoutConsent} em chưa có đồng ý của phụ huynh. Vẫn nhập được, và các em sẽ nằm trong danh sách cần xin đồng
          ý.
        </p>
      )}
      <ErrorNote error={error} />
      <Button
        className="w-full"
        busy={busy}
        disabled={count === 0 || preview.already_imported}
        onClick={() => save(added)}
      >
        {count === 0 ? 'Không có học sinh để nhập' : `Nhập ${count} học sinh`}
      </Button>
      <Button look="plain" className="w-full" disabled={busy} onClick={restart}>
        Chọn file khác
      </Button>
    </Page>
  )
}

function RowTitle({ row }: { row: ImportRow }) {
  return (
    <div className="break-words">
      <p>
        <span className="font-semibold">{row.full_name || 'Chưa có tên'}</span>{' '}
        <span className="text-sm text-slate-600">dòng {row.row}</span>
      </p>
      <p className="text-sm text-slate-600">
        {[row.birth_date && `Sinh ${showDate(row.birth_date)}`, row.guardian_name, row.phone || row.email]
          .filter(Boolean)
          .join(' · ')}
      </p>
    </div>
  )
}

function sameAs({ duplicate_of: other }: ImportRow) {
  if (!other) return null
  if (other.row) return `Giống dòng ${other.row} trong file: ${other.full_name}.`
  return `Giống hồ sơ ${other.full_name}, mã ${other.code}${other.archived ? ', đã ngừng học' : ''}.${
    other.certain ? ' Trùng cả mã nên không thêm được.' : ''
  }`
}

function Done({ result, restart }: { result: ImportResult; restart: () => void }) {
  const { organization_id: id } = useOrganization()
  return (
    <Page title={`Đã nhập ${result.added} học sinh`}>
      {result.duplicates_skipped > 0 && <p>Bỏ qua {result.duplicates_skipped} dòng có thể trùng.</p>}
      {result.errors_skipped > 0 && (
        <p>Bỏ qua {result.errors_skipped} dòng có lỗi. Sửa các dòng đó trong file rồi nhập lại.</p>
      )}
      <LinkButton to={`/noi-day/${id}/hoc-sinh`} replace className="w-full">
        Xem danh sách
      </LinkButton>
      <Button look="plain" className="w-full" onClick={restart}>
        Nhập file khác
      </Button>
    </Page>
  )
}
