import { useMutation } from '@tanstack/react-query'
import { exportUrl, updateOrganization } from '../api/client'
import { useStoreMembership } from '../api/session'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { Button, ErrorNote, Field, LinkButton, Notice, Page, TextLink } from '../ui'

export function SettingsPage() {
  const organization = useOrganization()
  const id = organization.organization_id
  const store = useStoreMembership()
  const rename = useMutation({ mutationFn: (name: string) => updateOrganization(id, { name }), onSuccess: store })
  const convert = useMutation({ mutationFn: () => updateOrganization(id, { kind: 'CENTER' }), onSuccess: store })

  return (
    <Page title="Cài đặt">
      <form className="space-y-4" onSubmit={onSubmit((value) => rename.mutate(value('name')))}>
        <Field
          label="Tên"
          name="name"
          required
          maxLength={100}
          defaultValue={organization.organization_name}
          error={rename.error}
        />
        <ErrorNote error={rename.error} fields={['name']} />
        {rename.isSuccess && <Notice>Đã lưu tên mới.</Notice>}
        <Button type="submit" className="w-full" busy={rename.isPending}>
          Lưu
        </Button>
      </form>
      <section className="space-y-3 border-t border-slate-200 pt-5">
        <h2 className="text-lg font-semibold">Tài khoản nhận học phí</h2>
        <p>Dùng để tạo mã QR trong tin nhắc phí.</p>
        <LinkButton to="tai-khoan" look="plain" className="w-full">
          Xem và đổi tài khoản
        </LinkButton>
      </section>
      <section className="space-y-3 border-t border-slate-200 pt-5">
        <h2 className="text-lg font-semibold">Xuất dữ liệu</h2>
        <p>
          Tải toàn bộ dữ liệu ra Excel, cả khi gói dịch vụ đã hết hạn. File có liên hệ của phụ huynh nên hãy giữ kín.
        </p>
        <Download href={exportUrl(id, 'learning')}>Tải học sinh, lớp và điểm danh</Download>
        <Download href={exportUrl(id, 'finance')}>Tải học phí và tiền đã nhận</Download>
      </section>
      {organization.organization_kind === 'INDIVIDUAL' && (
        <section className="space-y-3 border-t border-slate-200 pt-5">
          <h2 className="text-lg font-semibold">Chuyển thành trung tâm</h2>
          <p>Bạn sẽ mời được nhân viên. Dữ liệu giữ nguyên, nhưng không chuyển ngược lại được.</p>
          <ErrorNote error={convert.error} />
          <Button look="plain" className="w-full" busy={convert.isPending} onClick={() => convert.mutate()}>
            Chuyển thành trung tâm
          </Button>
        </section>
      )}
      {convert.isSuccess && <Notice>Đã chuyển thành trung tâm.</Notice>}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function Download({ href, children }: { href: string; children: string }) {
  return (
    <a
      href={href}
      download
      className="flex min-h-11 items-center justify-center rounded-lg border border-slate-300 px-4 font-medium text-slate-800 hover:bg-slate-50"
    >
      {children}
    </a>
  )
}
