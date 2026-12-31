import { useInfiniteQuery } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { showDate } from '../../src/lib/students'
import { Button, ErrorNote, Loading, LoadError, Page, TextLink } from '../../src/ui'
import { listAudit, type AuditEntry } from '../client'
import { scopeNames } from '../messages'
import { showMoment } from '../time'

const screens: Record<string, string> = {
  classes: 'danh sách lớp',
  class: 'một lớp',
  session: 'điểm danh một buổi',
  students: 'danh sách học phí',
  student: 'học phí của một học sinh',
}

/** What happened, after the name of who did it. */
function describe({
  action,
  subject_name: subject,
  object_name: object,
  organization_name: place,
  details,
}: AuditEntry): string {
  const text = (key: string) => String(details[key] ?? '')
  const part = scopeNames[text('scope') as keyof typeof scopeNames]?.toLowerCase()
  switch (action) {
    case 'staff.login':
      return 'đăng nhập'
    case 'staff.login_failed':
      if (details.password_right) return `có người nhập đúng mật khẩu của ${subject} nhưng mã 6 số bị từ chối`
      return subject ? `có người đăng nhập sai vào tài khoản ${subject}` : 'có người đăng nhập bằng email không có'
    case 'staff.setup':
      return 'đặt mật khẩu và mã hai lớp'
    case 'staff.create':
      return `thêm nhân viên ${subject}`
    case 'staff.create_admin':
      return `cho ${subject} làm quản trị hệ thống, bằng lệnh trên máy chủ`
    case 'staff.setup_link':
      return `tạo link đặt lại đăng nhập cho ${subject}`
    case 'staff.disable':
      return `khóa tài khoản ${subject}`
    case 'staff.enable':
      return `mở khóa tài khoản ${subject}`
    case 'group.create':
      return `tạo nhóm ${subject}`
    case 'group.add_member':
      return `thêm ${object} vào nhóm ${subject}`
    case 'group.remove_member':
      return `bỏ ${object} khỏi nhóm ${subject}`
    case 'group.add_role':
      return `thêm vai trò ${object} cho nhóm ${subject}`
    case 'group.remove_role':
      return `bỏ vai trò ${object} của nhóm ${subject}`
    case 'organization.suspend':
      return `tạm khóa ${place}`
    case 'organization.reopen':
      return `mở lại ${place}`
    case 'subscription.start':
      return `bật gói ${text('plan')} cho ${place}, từ ${showDate(text('first_day'))} đến hết ${showDate(text('last_day'))}`
    case 'subscription.stop':
      return `dừng gói ${text('plan')} của ${place}`
    case 'support.open':
      return `bắt đầu xem ${part} của ${place}`
    case 'support.close':
      return `đóng lượt xem ${part} của ${place}`
    case 'support.view':
      return `mở ${screens[text('screen')] ?? 'một màn hình'} của ${place}`
    default:
      return action
  }
}

export function AuditPage() {
  const [query] = useSearchParams()
  const organization = query.get('noi') ?? ''
  const log = useInfiniteQuery({
    queryKey: ['audit', organization],
    queryFn: ({ pageParam, signal }) => listAudit(organization, pageParam, signal),
    initialPageParam: '',
    getNextPageParam: (page) => page.next || undefined,
  })

  if (log.isPending) return <Loading />
  if (!log.data) return <LoadError error={log.error} retry={() => void log.refetch()} />

  const entries = log.data.pages.flatMap((page) => page.entries)

  return (
    <Page title="Nhật ký nội bộ">
      <p>
        {organization
          ? `Chỉ các dòng của ${entries[0]?.organization_name || 'nơi này'}.`
          : 'Mới nhất trước. Không ai sửa hay xóa được nhật ký.'}
      </p>
      {organization && <TextLink to="/nhat-ky">Xem tất cả</TextLink>}
      {entries.length === 0 && <p>Chưa có dòng nào.</p>}
      <ol className="divide-y divide-slate-200">
        {entries.map((entry) => (
          <li key={entry.id} className="py-3">
            <p className="break-words">
              <span className="font-semibold">{entry.staff_name || 'Hệ thống'}</span>: {describe(entry)}
            </p>
            {typeof entry.details.reason === 'string' && (
              <p className="break-words text-slate-700">Lý do: {entry.details.reason}</p>
            )}
            <p className="text-sm text-slate-600">{showMoment(entry.at)}</p>
          </li>
        ))}
      </ol>
      <ErrorNote error={log.error} />
      {log.hasNextPage && (
        <Button look="plain" busy={log.isFetchingNextPage} onClick={() => void log.fetchNextPage()}>
          Xem cũ hơn
        </Button>
      )}
    </Page>
  )
}
