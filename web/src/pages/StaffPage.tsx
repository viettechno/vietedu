import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import {
  inviteStaff,
  listStaff,
  revokeInvitation,
  updateStaff,
  type CreatedInvitation,
  type Invitation,
  type StaffMember,
  type StaffRole,
} from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { roleHints, roleNames } from '../lib/roles'
import { Button, ErrorNote, Field, Loading, LoadError, Notice, Page, Select, TextLink } from '../ui'

const moment = new Intl.DateTimeFormat('vi-VN', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'Asia/Ho_Chi_Minh',
})
const card = 'space-y-3 rounded-xl border border-slate-300 p-4'

export function StaffPage() {
  const { organization_id: id, organization_kind: kind } = useOrganization()
  if (kind === 'CENTER') return <Staff id={id} />
  return (
    <Page title="Nhân viên">
      <p>Chỉ trung tâm mới có nhân viên. Bạn có thể chuyển thành trung tâm trong phần cài đặt.</p>
      <TextLink to={`/noi-day/${id}/cai-dat`}>Mở cài đặt</TextLink>
    </Page>
  )
}

function Staff({ id }: { id: string }) {
  const staff = useQuery({ queryKey: ['staff', id], queryFn: ({ signal }) => listStaff(id, signal) })

  if (staff.isPending) return <Loading />
  if (!staff.data) return <LoadError error={staff.error} retry={() => void staff.refetch()} />

  const { members, invitations, assignable_roles: roles } = staff.data
  const active = members.filter((m) => m.status === 'ACTIVE')
  const revoked = members.filter((m) => m.status === 'REVOKED')

  return (
    <Page title="Nhân viên">
      <InviteForm organizationId={id} roles={roles} />
      {invitations.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Lời mời đang chờ</h2>
          <ul className="space-y-3">
            {invitations.map((invitation) => (
              <InvitationCard
                key={invitation.id}
                organizationId={id}
                invitation={invitation}
                editable={invitation.expired || (roles as string[]).includes(invitation.role)}
              />
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Đang làm việc ({active.length})</h2>
        <ul className="space-y-3">
          {active.map((member) => (
            <MemberCard key={member.id} organizationId={id} member={member} roles={roles} />
          ))}
        </ul>
      </section>
      {revoked.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Đã ngừng</h2>
          <ul className="space-y-3">
            {revoked.map((member) => (
              <MemberCard key={member.id} organizationId={id} member={member} roles={roles} />
            ))}
          </ul>
        </section>
      )}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function useRefreshStaff(organizationId: string) {
  const client = useQueryClient()
  return () => client.invalidateQueries({ queryKey: ['staff', organizationId] })
}

function InviteForm({ organizationId, roles }: { organizationId: string; roles: StaffRole[] }) {
  const [role, setRole] = useState<StaffRole>(roles.includes('TEACHER') ? 'TEACHER' : roles[0])
  const refresh = useRefreshStaff(organizationId)
  const invite = useMutation({
    mutationFn: (email: string) => inviteStaff(organizationId, { email, role }),
    // Not awaited: the link is shown only once and must not wait for the list.
    onSuccess: () => void refresh(),
  })

  if (invite.data) return <CreatedCard created={invite.data} done={() => invite.reset()} />

  return (
    <form className={card} onSubmit={onSubmit((value) => invite.mutate(value('email')))}>
      <h2 className="text-lg font-semibold">Mời nhân viên</h2>
      <Field label="Email" name="email" type="email" autoComplete="off" required error={invite.error} />
      <Select
        label="Vai trò"
        id="invite-role"
        value={role}
        onChange={(event) => setRole(event.target.value as StaffRole)}
      >
        {roles.map((option) => (
          <option key={option} value={option}>
            {roleNames[option]}
          </option>
        ))}
      </Select>
      <p className="text-sm text-slate-600">{roleHints[role]}</p>
      <ErrorNote error={invite.error} fields={['email']} />
      <Button type="submit" className="w-full" busy={invite.isPending}>
        Tạo lời mời
      </Button>
    </form>
  )
}

function CreatedCard({ created, done }: { created: CreatedInvitation; done: () => void }) {
  const [copied, setCopied] = useState(false)
  const { email, role, expires_at } = created.invitation
  const canShare = typeof navigator.share === 'function'

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(created.link)
      setCopied(true)
    } catch {
      // No permission, or plain HTTP: the link is selected on focus, to copy by hand.
      document.getElementById('invite-link')?.focus()
    }
  }

  return (
    <section className={card}>
      <h2 className="text-lg font-semibold">Gửi link này cho {roleNames[role].toLowerCase()}</h2>
      <p>
        Chỉ <strong className="wrap-anywhere">{email}</strong> dùng được link, đến {moment.format(new Date(expires_at))}
        .{created.email_queued ? ' Hệ thống cũng đang gửi link qua email.' : ' Hãy tự gửi, ví dụ qua Zalo.'} Link chỉ
        hiện một lần.
      </p>
      <input
        id="invite-link"
        readOnly
        aria-label="Link lời mời"
        value={created.link}
        onFocus={(event) => event.target.select()}
        className="block min-h-11 w-full rounded-lg border border-slate-400 bg-slate-100 px-3"
      />
      <Button className="w-full" onClick={() => void copy()}>
        {copied ? 'Đã sao chép' : 'Sao chép link'}
      </Button>
      {canShare && (
        <Button
          look="plain"
          className="w-full"
          // Rejects when the person closes the share sheet, which is fine.
          onClick={() => void navigator.share({ url: created.link }).catch(() => undefined)}
        >
          Chia sẻ
        </Button>
      )}
      <Button look="plain" className="w-full" onClick={done}>
        Mời người khác
      </Button>
    </section>
  )
}

function InvitationCard({
  organizationId,
  invitation,
  editable,
}: {
  organizationId: string
  invitation: Invitation
  editable: boolean
}) {
  const refresh = useRefreshStaff(organizationId)
  const revoke = useMutation({ mutationFn: () => revokeInvitation(organizationId, invitation.id), onSuccess: refresh })
  return (
    <li className={card}>
      <div>
        <p className="font-semibold wrap-anywhere">{invitation.email}</p>
        <p className="text-sm text-slate-600">
          {roleNames[invitation.role]} ·{' '}
          {invitation.expired ? 'Đã hết hạn, hãy mời lại' : `Hết hạn ${moment.format(new Date(invitation.expires_at))}`}
        </p>
      </div>
      <ErrorNote error={revoke.error} />
      {editable && (
        <Button look="danger" busy={revoke.isPending} onClick={() => revoke.mutate()}>
          Hủy lời mời
        </Button>
      )}
    </li>
  )
}

function MemberCard({
  organizationId,
  member,
  roles,
}: {
  organizationId: string
  member: StaffMember
  roles: StaffRole[]
}) {
  const [confirming, setConfirming] = useState(false)
  const refresh = useRefreshStaff(organizationId)
  const update = useMutation({
    mutationFn: (change: Parameters<typeof updateStaff>[2]) => updateStaff(organizationId, member.id, change),
    onSuccess: async () => {
      setConfirming(false)
      await refresh()
    },
  })
  const working = member.status === 'ACTIVE'

  return (
    <li className={card}>
      <div>
        <p className="font-semibold break-words">
          {member.display_name}
          {member.is_self && ' (bạn)'}
        </p>
        <p className="text-sm wrap-anywhere text-slate-600">{member.email}</p>
        {!(member.editable && working) && <p className="text-sm text-slate-600">{roleNames[member.role]}</p>}
      </div>
      <ErrorNote error={update.error} />
      {member.editable && working && !confirming && (
        <>
          <Select
            label="Vai trò"
            id={`role-${member.id}`}
            value={member.role}
            disabled={update.isPending}
            onChange={(event) => update.mutate({ role: event.target.value as StaffRole })}
          >
            {!(roles as string[]).includes(member.role) && (
              <option value={member.role}>{roleNames[member.role]}</option>
            )}
            {roles.map((role) => (
              <option key={role} value={role}>
                {roleNames[role]}
              </option>
            ))}
          </Select>
          <Button look="danger" onClick={() => setConfirming(true)}>
            Ngừng làm việc
          </Button>
        </>
      )}
      {confirming && (
        <Notice>
          <p>{member.display_name} sẽ mất quyền vào đây ngay lập tức. Bạn có thể cho làm lại sau.</p>
          <div className="mt-3 flex flex-wrap gap-3">
            <Button look="danger" busy={update.isPending} onClick={() => update.mutate({ status: 'REVOKED' })}>
              Ngừng
            </Button>
            <Button look="plain" onClick={() => setConfirming(false)}>
              Giữ lại
            </Button>
          </div>
        </Notice>
      )}
      {member.editable && !working && (
        <Button look="plain" busy={update.isPending} onClick={() => update.mutate({ status: 'ACTIVE' })}>
          Cho làm lại
        </Button>
      )}
    </li>
  )
}
