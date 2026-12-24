import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { inviteGuardian, revokeGuardianAccess, withdrawGuardianInvitation, type Guardian } from '../api/client'
import { moment } from '../lib/dates'
import { useOrganization } from '../lib/organization'
import { Button, ErrorNote } from '.'
import { ShareLink } from './ShareLink'

function describe({ access, invite_expires_at: expires, account_name: name }: Guardian) {
  switch (access) {
    case 'NONE':
      return 'Chưa có tài khoản xem'
    case 'INVITED':
      return `Đã tạo link mời, dùng được đến ${moment.format(new Date(expires))}`
    case 'EXPIRED':
      return 'Link mời đã hết hạn'
    case 'ACTIVE':
      return `Đang xem bằng tài khoản ${name}`
    case 'REVOKED':
      return 'Đã thu hồi quyền xem'
  }
}

/** Whether a parent can see the student with their own account, and the buttons that change it. */
export function GuardianAccount({
  studentId,
  guardian,
  canManage,
}: {
  studentId: string
  guardian: Guardian
  canManage: boolean
}) {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const [confirming, setConfirming] = useState(false)
  // Siblings can share the contact, and so the link.
  const refresh = () => client.invalidateQueries({ queryKey: ['student', id] })
  const invite = useMutation({
    mutationFn: (shown: Guardian) => inviteGuardian(id, studentId, shown.id),
    // Not awaited: the link is shown only once and must not wait for the student.
    onSettled: () => void refresh(),
  })
  const done = async () => {
    await refresh()
    invite.reset()
    withdraw.reset()
    setConfirming(false)
  }
  // When it fails, someone may have just accepted the link: show the page as it is now.
  const withdraw = useMutation({
    mutationFn: () => withdrawGuardianInvitation(id, studentId, guardian.id),
    onSuccess: done,
    onError: () => void refresh(),
  })
  const revoke = useMutation({
    mutationFn: () => revokeGuardianAccess(id, studentId, guardian.id),
    onSuccess: done,
    onError: () => void refresh(),
  })
  const invited = guardian.access === 'INVITED'
  const active = guardian.access === 'ACTIVE'
  // Until the student is read again the page shows them as before. After that the
  // link counts only while it waits: archiving the student, for one, ends it.
  const created = invited || guardian === invite.variables ? invite.data : undefined

  return (
    <div className="space-y-3 rounded-lg bg-slate-100 p-3">
      <p className="text-sm break-words">{describe(guardian)}</p>
      {canManage && created && (
        <>
          <p>
            Gửi link này cho {guardian.full_name}, ví dụ qua Zalo. Link cho xem lịch, điểm danh và học phí của{' '}
            <strong>{created.students.join(', ')}</strong>, dùng một lần và chỉ hiện một lần. Khi mở, phụ huynh nhập số
            điện thoại hoặc email đang ghi ở đây.
          </p>
          <ShareLink label="Link mời phụ huynh" link={created.link} />
        </>
      )}
      <ErrorNote error={invite.error ?? withdraw.error ?? revoke.error} />
      {canManage && !confirming && (
        <div className="flex flex-wrap gap-3">
          {!active && !created && (
            <Button look="plain" busy={invite.isPending} onClick={() => invite.mutate(guardian)}>
              {guardian.access === 'NONE' ? 'Mời xem bằng tài khoản' : 'Tạo link mời mới'}
            </Button>
          )}
          {invited && (
            <Button look="danger" busy={withdraw.isPending} onClick={() => withdraw.mutate()}>
              Hủy link mời
            </Button>
          )}
          {active && (
            <Button look="danger" onClick={() => setConfirming(true)}>
              Thu hồi quyền xem
            </Button>
          )}
        </div>
      )}
      {confirming && (
        <>
          <p>Tài khoản {guardian.account_name} sẽ không xem được em này nữa, ngay lập tức. Bạn có thể mời lại sau.</p>
          <div className="flex flex-wrap gap-3">
            <Button look="danger" busy={revoke.isPending} onClick={() => revoke.mutate()}>
              Thu hồi
            </Button>
            <Button look="plain" onClick={() => setConfirming(false)}>
              Giữ lại
            </Button>
          </div>
        </>
      )}
    </div>
  )
}
