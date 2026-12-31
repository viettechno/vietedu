import { Outlet, useParams } from 'react-router-dom'
import { useMe } from '../api/session'
import { useOrganization } from '../lib/organization'
import { kindNames, roleNames } from '../lib/roles'
import { productName } from '../product'
import { LinkButton, Page, TextLink } from '../ui'
import { DroppedNotice } from '../ui/makeups'
import { PlanReminder } from '../ui/subscription'

export function OrganizationLayout() {
  const { organizationId } = useParams()
  const { data: me } = useMe()
  const membership = me?.memberships.find((m) => m.organization_id === organizationId)

  if (!membership || membership.suspended) {
    return (
      <Page title={membership ? membership.organization_name : 'Không mở được'}>
        <p>
          {membership
            ? `Nơi này đang bị tạm khóa. Hãy liên hệ ${productName}.`
            : 'Không tìm thấy nơi này, hoặc bạn không còn làm việc ở đây.'}
        </p>
        <TextLink to="/">Về trang chủ</TextLink>
      </Page>
    )
  }
  return <Outlet context={membership} />
}

export function OrganizationPage() {
  const organization = useOrganization()
  const can = (permission: (typeof organization.permissions)[number]) => organization.permissions.includes(permission)
  return (
    <Page title={organization.organization_name}>
      <p className="text-slate-600">
        {kindNames[organization.organization_kind]} · Vai trò của bạn: {roleNames[organization.role]}
      </p>
      <PlanReminder />
      <DroppedNotice />
      <div className="space-y-3">
        {can('class.view_own') && (
          <>
            <LinkButton to="lich" className="w-full">
              Lịch học và điểm danh
            </LinkButton>
            <LinkButton to="lop" look="plain" className="w-full">
              Lớp học
            </LinkButton>
          </>
        )}
        {(can('attendance.view') || can('attendance.mark_own')) && (
          <LinkButton to="hoc-bu" look="plain" className="w-full">
            Học sinh còn nợ buổi bù
          </LinkButton>
        )}
        {can('student.view_own') && (
          <LinkButton to="hoc-sinh" look="plain" className="w-full">
            Học sinh
          </LinkButton>
        )}
        {can('payment.record') && (
          <LinkButton to="thu-tien" look="plain" className="w-full">
            Thu tiền và nhắc phí
          </LinkButton>
        )}
        {can('tuition.manage') && (
          <LinkButton to="hoc-phi" look="plain" className="w-full">
            Học phí và công nợ
          </LinkButton>
        )}
        {organization.organization_kind === 'CENTER' && can('staff.manage') && (
          <LinkButton to="nhan-vien" look="plain" className="w-full">
            Nhân viên
          </LinkButton>
        )}
        {can('subscription.view') && (
          <LinkButton to="goi-dich-vu" look="plain" className="w-full">
            Gói dịch vụ
          </LinkButton>
        )}
        {can('organization.manage') && (
          <LinkButton to="cai-dat" look="plain" className="w-full">
            Cài đặt
          </LinkButton>
        )}
      </div>
      <TextLink to="/">Đổi nơi làm việc</TextLink>
    </Page>
  )
}
