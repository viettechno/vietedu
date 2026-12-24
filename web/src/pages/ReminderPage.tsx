import { useState } from 'react'
import { useParams } from 'react-router-dom'
import { ApiError, draftReminder, openReminder, type Reminder } from '../api/client'
import { useOrganization } from '../lib/organization'
import { money, useTuition, useTuitionChange } from '../lib/tuition'
import { Button, ErrorNote, LinkButton, Loading, LoadError, Notice, Page, TextLink } from '../ui'

export function ReminderPage() {
  const { organization_id: id } = useOrganization()
  const { statementId = '' } = useParams()
  // Not kept after leaving: an old code must not be there to send while a new one loads.
  const draft = useTuition(['reminder', statementId], (org, signal) => draftReminder(org, statementId, signal), {
    gcTime: 0,
  })
  const opened = useTuitionChange((org, amount: number) => openReminder(org, statementId, { amount }))
  const back = <TextLink to={`/noi-day/${id}/thu-tien`}>Thu tiền và nhắc phí</TextLink>

  if (draft.isPending) return <Loading />
  // Never an old code next to an error: a parent would pay the wrong amount.
  if (draft.isError) {
    const settled = draft.error instanceof ApiError && draft.error.code === 'tuition_changed'
    return (
      <Page title={settled ? 'Không còn gì để nhắc' : 'Không mở được'}>
        {settled ? (
          <p>Phiếu này đã đóng đủ, hoặc đã được gộp vào phiếu mới hơn của em.</p>
        ) : (
          <LoadError error={draft.error} retry={() => void draft.refetch()} />
        )}
        {back}
      </Page>
    )
  }
  return (
    <Page title={`Nhắc phí ${draft.data.statement.full_name}`}>
      {/* A new form when the message changes, so that nobody sends an amount that is no longer owed. */}
      <ErrorNote error={opened.error} />
      <Compose
        key={`${draft.data.text} ${draft.data.qr_content}`}
        draft={draft.data}
        // Once is enough, whichever buttons they use to send it.
        log={() => {
          const amount = draft.data.statement.owed
          if (opened.isError || opened.variables !== amount) opened.mutate(amount)
        }}
      />
      {back}
    </Page>
  )
}

function imageOf({ qr_png, statement }: Reminder) {
  const bytes = Uint8Array.from(atob(qr_png), (char) => char.charCodeAt(0))
  return new File([bytes], `hoc-phi-${statement.ref_code}.png`, { type: 'image/png' })
}

function Compose({ draft, log }: { draft: Reminder; log: () => void }) {
  const { organization_id: id, permissions } = useOrganization()
  const { statement, account } = draft
  const [text, setText] = useState(draft.text)
  const [copied, setCopied] = useState<'yes' | 'no' | null>(null)
  const copy = () => {
    void (navigator.clipboard?.writeText(text) ?? Promise.reject(new Error('no clipboard'))).then(
      () => setCopied('yes'),
      () => setCopied('no'),
    )
    log()
  }
  const files = account ? [imageOf(draft)] : []
  const canShare = typeof navigator.share === 'function' && (!account || navigator.canShare?.({ files }))
  const image = `data:image/png;base64,${draft.qr_png}`

  return (
    <div className="space-y-4">
      {statement.pending > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Đã ghi {money(statement.pending)} của em, đang chờ xác nhận. Xem lại trước khi nhắc.
        </p>
      )}
      {statement.credit > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Em có số dư {money(statement.credit)} chưa trừ vào số tiền này.
        </p>
      )}
      {account ? (
        <figure className="space-y-1 text-center">
          <img
            src={image}
            alt={`Mã VietQR chuyển ${money(statement.owed)}, nội dung ${statement.ref_code}`}
            className="mx-auto w-64 max-w-full"
          />
          <figcaption className="break-words">
            <span className="block text-xl font-bold">{money(statement.owed)}</span>
            {account.bank_name} {account.account_number}, {account.account_holder}
          </figcaption>
        </figure>
      ) : (
        <div className="space-y-3 rounded-lg bg-amber-50 p-3 text-amber-950">
          <p>
            Chưa có tài khoản nhận học phí nên tin chưa có mã QR.
            {!permissions.includes('organization.manage') && ' Nhờ chủ trung tâm thêm trong phần Cài đặt.'}
          </p>
          {permissions.includes('organization.manage') && (
            <LinkButton to={`/noi-day/${id}/cai-dat/tai-khoan`} look="plain">
              Thêm tài khoản
            </LinkButton>
          )}
        </div>
      )}
      <div className="space-y-1">
        <label htmlFor="text" className="block font-medium">
          Tin nhắn
        </label>
        <textarea
          id="text"
          rows={14}
          className="block w-full rounded-lg border border-slate-400 bg-white p-3 text-base"
          value={text}
          onChange={(event) => {
            setText(event.target.value)
            setCopied(null)
          }}
        />
      </div>
      <div className="space-y-3">
        {canShare && (
          <Button
            className="w-full"
            onClick={() => {
              copy()
              void navigator.share({ text, files }).catch(() => undefined)
            }}
          >
            Chia sẻ qua Zalo
          </Button>
        )}
        <Button look={canShare ? 'plain' : 'primary'} className="w-full" onClick={copy}>
          Sao chép tin nhắn
        </Button>
        {account && (
          <a
            href={image}
            download={files[0].name}
            onClick={log}
            className="inline-flex min-h-11 w-full items-center justify-center rounded-lg border border-slate-300 px-4 font-medium"
          >
            Tải ảnh QR
          </a>
        )}
      </div>
      {copied === 'yes' && <Notice>Đã sao chép tin nhắn. Nếu Zalo chỉ nhận ảnh QR thì dán tin vào sau ảnh.</Notice>}
      {copied === 'no' && <p role="alert">Không sao chép được. Hãy bấm giữ vào tin nhắn để chọn và sao chép.</p>}
    </div>
  )
}
