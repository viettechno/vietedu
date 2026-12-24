import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { onSubmit } from '../../src/lib/forms'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Notice, Page } from '../../src/ui'
import { ShareLink } from '../../src/ui/ShareLink'
import {
  createSetupLink,
  createStaff,
  listGroups,
  listStaff,
  setDisabled,
  type Group,
  type SetupLink,
  type StaffMember,
} from '../client'
import { staffStatusNames } from '../messages'
import { useCan } from '../session'
import { Section } from '../ui'
import { showMoment } from '../time'

export function StaffPage() {
  const can = useCan()
  const staff = useQuery({ queryKey: ['staff'], queryFn: ({ signal }) => listStaff(signal) })
  const groups = useQuery({ queryKey: ['groups'], queryFn: ({ signal }) => listGroups(signal) })

  if (staff.isPending || groups.isPending) return <Loading />
  if (!staff.data) return <LoadError error={staff.error} retry={() => void staff.refetch()} />
  if (!groups.data) return <LoadError error={groups.error} retry={() => void groups.refetch()} />

  return (
    <Page title="Nhân viên nội bộ">
      {can('staff.manage') && <AddStaff groups={groups.data.groups} />}
      <Section title={`Tất cả (${staff.data.length})`}>
        <ul className="space-y-3">
          {staff.data.map((member) => (
            <li key={member.id}>
              <MemberCard member={member} groups={groups.data.groups} />
            </li>
          ))}
        </ul>
      </Section>
    </Page>
  )
}

function useRefresh() {
  const client = useQueryClient()
  return () =>
    Promise.all([client.invalidateQueries({ queryKey: ['staff'] }), client.invalidateQueries({ queryKey: ['groups'] })])
}

function AddStaff({ groups }: { groups: Group[] }) {
  const can = useCan()
  const [chosen, setChosen] = useState<string[]>([])
  const refresh = useRefresh()
  const add = useMutation({
    mutationFn: createStaff,
    // Not awaited: the link is shown only once and must not wait for the list.
    onSuccess: () => void refresh(),
  })
  const offered = can('group.manage') ? groups.filter((group) => group.editable) : []

  if (add.data)
    return (
      <LinkCard
        name={add.data.display_name}
        link={add.data}
        done={() => {
          add.reset()
          setChosen([])
        }}
      />
    )

  return (
    <Card>
      <h2 className="text-lg font-semibold">Thêm nhân viên</h2>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          add.mutate({ email: value('email'), display_name: value('display_name'), group_ids: chosen }),
        )}
      >
        <Field label="Họ và tên" name="display_name" autoComplete="off" required maxLength={100} error={add.error} />
        <Field label="Email" name="email" type="email" autoComplete="off" required error={add.error} />
        {offered.length > 0 && (
          <fieldset>
            <legend className="font-medium">Nhóm</legend>
            {offered.map((group) => (
              <label key={group.id} className="flex min-h-11 items-center gap-3">
                <input
                  type="checkbox"
                  className="size-5 accent-brand"
                  checked={chosen.includes(group.id)}
                  onChange={(event) =>
                    setChosen(
                      event.target.checked ? [...chosen, group.id] : chosen.filter((other) => other !== group.id),
                    )
                  }
                />
                {group.name}
              </label>
            ))}
          </fieldset>
        )}
        <ErrorNote error={add.error} fields={['email', 'display_name']} />
        <Button type="submit" className="w-full" busy={add.isPending}>
          Thêm và tạo link thiết lập
        </Button>
      </form>
    </Card>
  )
}

function LinkCard({ name, link, done }: { name: string; link: SetupLink; done: () => void }) {
  return (
    <Card>
      <h2 className="text-lg font-semibold break-words">Gửi link này cho {name}</h2>
      <p>
        Người mở link đặt được mật khẩu và mã hai lớp, nên chỉ gửi riêng cho đúng người. Dùng một lần, đến{' '}
        {showMoment(link.expires_at)}. Link chỉ hiện một lần.
      </p>
      <ShareLink label="Link thiết lập" link={link.link} />
      <Button look="plain" className="w-full" onClick={done}>
        Xong
      </Button>
    </Card>
  )
}

function MemberCard({ member, groups }: { member: StaffMember; groups: Group[] }) {
  const [asking, setAsking] = useState<'lock' | 'link' | null>(null)
  const refresh = useRefresh()
  const lock = useMutation({
    mutationFn: (disabled: boolean) => setDisabled(member.id, disabled),
    onSuccess: async () => {
      setAsking(null)
      await refresh()
    },
  })
  const link = useMutation({ mutationFn: () => createSetupLink(member.id), onSuccess: () => setAsking(null) })
  const disabled = member.status === 'DISABLED'
  const names = groups.filter((group) => member.group_ids.includes(group.id)).map((group) => group.name)

  if (link.data) return <LinkCard name={member.display_name} link={link.data} done={() => link.reset()} />

  return (
    <Card>
      <div>
        <p className="font-semibold break-words">
          {member.display_name}
          {member.is_self && ' (bạn)'}
        </p>
        <p className="text-sm wrap-anywhere text-slate-600">{member.email}</p>
        <p className={`text-sm ${disabled ? 'font-medium text-red-700' : 'text-slate-600'}`}>
          {staffStatusNames[member.status]}
        </p>
        <p className="text-sm break-words text-slate-600">
          {names.length > 0 ? `Nhóm: ${names.join(', ')}` : 'Chưa thuộc nhóm nào nên chưa có quyền gì'}
        </p>
      </div>
      <ErrorNote error={lock.error ?? link.error} />
      {member.editable && !asking && (
        <div className="flex flex-wrap gap-3">
          {disabled ? (
            <Button look="plain" busy={lock.isPending} onClick={() => lock.mutate(false)}>
              Mở khóa
            </Button>
          ) : (
            <>
              <Button look="plain" onClick={() => setAsking('link')}>
                {member.status === 'INVITED' ? 'Tạo link mới' : 'Đặt lại đăng nhập'}
              </Button>
              <Button look="danger" onClick={() => setAsking('lock')}>
                Khóa
              </Button>
            </>
          )}
        </div>
      )}
      {asking && (
        <Notice>
          <p>
            {asking === 'lock'
              ? `${member.display_name} sẽ bị đăng xuất và mất mọi quyền ngay lập tức.`
              : `${member.display_name} sẽ đặt lại mật khẩu và mã hai lớp bằng link mới. Hãy chắc rằng chính người này đang nhờ bạn. Link cũ hết dùng được.`}
          </p>
          <div className="mt-3 flex flex-wrap gap-3">
            {asking === 'lock' ? (
              <Button look="danger" busy={lock.isPending} onClick={() => lock.mutate(true)}>
                Khóa tài khoản
              </Button>
            ) : (
              <Button busy={link.isPending} onClick={() => link.mutate()}>
                Tạo link
              </Button>
            )}
            <Button look="plain" onClick={() => setAsking(null)}>
              Thôi
            </Button>
          </div>
        </Notice>
      )}
    </Card>
  )
}
