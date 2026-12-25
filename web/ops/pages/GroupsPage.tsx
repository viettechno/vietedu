import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { onSubmit } from '../../src/lib/forms'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Page, Select } from '../../src/ui'
import {
  changeGroup,
  createGroup,
  listGroups,
  listStaff,
  type Group,
  type GroupList,
  type StaffMember,
  type StaffRole,
} from '../client'
import { permissionNames } from '../messages'
import { useCan } from '../session'

/** Permissions come from roles, roles belong to groups, and people are in groups. */
export function GroupsPage() {
  const can = useCan()
  const groups = useQuery({ queryKey: ['groups'], queryFn: ({ signal }) => listGroups(signal) })
  const staff = useQuery({ queryKey: ['staff'], queryFn: ({ signal }) => listStaff(signal) })

  if (staff.isPending || groups.isPending) return <Loading />
  if (!groups.data) return <LoadError error={groups.error} retry={() => void groups.refetch()} />
  if (!staff.data) return <LoadError error={staff.error} retry={() => void staff.refetch()} />

  return (
    <Page title="Nhóm và quyền">
      <p>
        Mỗi nhóm có một hay nhiều vai trò, và người trong nhóm có mọi quyền của các vai trò đó. Bạn chỉ sửa được nhóm mà
        bạn có đủ quyền của nó.
      </p>
      <ul className="space-y-4">
        {groups.data.groups.map((group) => (
          <li key={group.id}>
            <GroupCard group={group} roles={groups.data.roles} staff={staff.data} />
          </li>
        ))}
      </ul>
      {can('group.manage') && <NewGroup />}
    </Page>
  )
}

function useStoreGroups() {
  const client = useQueryClient()
  return (list: GroupList) => {
    client.setQueryData(['groups'], list)
    void client.invalidateQueries({ queryKey: ['staff'] })
    void client.invalidateQueries({ queryKey: ['me'] })
  }
}

function GroupCard({ group, roles, staff }: { group: Group; roles: StaffRole[]; staff: StaffMember[] }) {
  const change = useMutation({ mutationFn: changeGroup, onSuccess: useStoreGroups() })
  const own = roles.filter((role) => group.role_ids.includes(role.id))
  const members = staff.filter((member) => group.member_ids.includes(member.id))
  const permissions = [...new Set(own.flatMap((role) => role.permissions))]
  const act = (kind: 'members' | 'roles', id: string, add: boolean) => change.mutate({ group: group.id, kind, id, add })

  return (
    <Card>
      <div>
        <h2 className="text-lg font-semibold break-words">{group.name}</h2>
        {group.description && <p className="break-words text-slate-600">{group.description}</p>}
        <p className="text-sm text-slate-600">
          {permissions.length > 0
            ? `Được: ${permissions.map((one) => permissionNames[one].toLowerCase()).join(', ')}.`
            : 'Chưa có quyền nào.'}
        </p>
      </div>
      <ErrorNote error={change.error} />
      <Entries
        title="Vai trò"
        entries={own.map(({ id, name }) => ({ id, name }))}
        options={roles
          .filter((role) => role.assignable && !group.role_ids.includes(role.id))
          .map(({ id, name }) => ({ id, name }))}
        editable={group.editable}
        busy={change.isPending}
        id={`${group.id}-role`}
        act={(id, add) => act('roles', id, add)}
      />
      <Entries
        title="Người trong nhóm"
        entries={members.map((member) => ({
          id: member.id,
          name: member.display_name + (member.status === 'DISABLED' ? ' (đã khóa)' : ''),
        }))}
        options={staff
          .filter((member) => member.status !== 'DISABLED' && !group.member_ids.includes(member.id))
          .map((member) => ({ id: member.id, name: `${member.display_name} (${member.email})` }))}
        editable={group.editable}
        busy={change.isPending}
        id={`${group.id}-member`}
        act={(id, add) => act('members', id, add)}
      />
    </Card>
  )
}

interface Entry {
  id: string
  name: string
}

function Entries({
  title,
  entries,
  options,
  editable,
  busy,
  id,
  act,
}: {
  title: string
  entries: Entry[]
  options: Entry[]
  editable: boolean
  busy: boolean
  id: string
  act: (id: string, add: boolean) => void
}) {
  const [picked, setPicked] = useState('')
  const [removing, setRemoving] = useState('')
  // What was picked may have been added meanwhile.
  const chosen = options.some((option) => option.id === picked) ? picked : ''

  return (
    <div className="space-y-2 border-t border-slate-200 pt-3">
      <h3 className="font-medium">{title}</h3>
      {entries.length === 0 && <p className="text-slate-600">Chưa có.</p>}
      <ul>
        {entries.map((entry) => (
          <li key={entry.id} className="flex min-h-12 items-center justify-between gap-3">
            <span className="min-w-0 break-words">{entry.name}</span>
            {editable && (
              <span className="flex shrink-0 gap-2">
                {removing === entry.id && (
                  <Button look="plain" onClick={() => setRemoving('')}>
                    Thôi
                  </Button>
                )}
                <Button
                  look={removing === entry.id ? 'danger' : 'plain'}
                  busy={busy}
                  aria-label={`${removing === entry.id ? 'Bỏ khỏi nhóm' : 'Bỏ'} ${entry.name}`}
                  onClick={() => {
                    if (removing === entry.id) act(entry.id, false)
                    setRemoving(removing === entry.id ? '' : entry.id)
                  }}
                >
                  {removing === entry.id ? 'Bỏ khỏi nhóm' : 'Bỏ'}
                </Button>
              </span>
            )}
          </li>
        ))}
      </ul>
      {editable && options.length > 0 && (
        <div className="flex items-end gap-3">
          <div className="min-w-0 flex-1">
            <Select
              label={title === 'Vai trò' ? 'Thêm vai trò' : 'Thêm người'}
              id={id}
              value={chosen}
              onChange={(event) => setPicked(event.target.value)}
            >
              <option value="">Chọn…</option>
              {options.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.name}
                </option>
              ))}
            </Select>
          </div>
          <Button busy={busy} disabled={!chosen} onClick={() => act(chosen, true)}>
            Thêm
          </Button>
        </div>
      )}
    </div>
  )
}

function NewGroup() {
  const [open, setOpen] = useState(false)
  const store = useStoreGroups()
  const create = useMutation({
    mutationFn: createGroup,
    onSuccess: (list) => {
      store(list)
      setOpen(false)
    },
  })

  if (!open)
    return (
      <Button look="plain" onClick={() => setOpen(true)}>
        Tạo nhóm mới
      </Button>
    )

  return (
    <Card>
      <h2 className="text-lg font-semibold">Nhóm mới</h2>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => create.mutate({ name: value('name'), description: value('description') }))}
      >
        <Field label="Tên nhóm" name="name" autoComplete="off" required maxLength={100} error={create.error} />
        <Field label="Mô tả" name="description" autoComplete="off" maxLength={200} error={create.error} />
        <ErrorNote error={create.error} fields={['name', 'description']} />
        <div className="flex gap-3">
          <Button type="submit" busy={create.isPending}>
            Tạo nhóm
          </Button>
          <Button look="plain" onClick={() => setOpen(false)}>
            Hủy
          </Button>
        </div>
      </form>
    </Card>
  )
}
