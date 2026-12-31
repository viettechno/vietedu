import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { onSubmit } from '../../src/lib/forms'
import { Button, Card, ErrorNote, Loading, LoadError, Notice, Page, Select, TextLink } from '../../src/ui'
import { getOrganization, openAccess, setSuspension, type Organization, type Scope } from '../client'
import { kindNames, scopeNames } from '../messages'
import { useCan } from '../session'
import { AccessCards, ReasonField, Section } from '../ui'
import { showMoment } from '../time'
import { PlanSection } from './PlanSection'

export function OrganizationPage() {
  const { organizationId: id = '' } = useParams()
  const can = useCan()
  // What the open form is for: 'suspend', 'reopen', or something of PlanSection. Someone else may do the same meanwhile, and then the form must close, not turn around.
  const [wanted, setWanted] = useState<string | null>(null)
  const organization = useQuery({
    queryKey: ['organization', id],
    queryFn: ({ signal }) => getOrganization(id, signal),
  })

  if (organization.isPending) return <Loading />
  if (!organization.data) return <LoadError error={organization.error} retry={() => void organization.refetch()} />

  const suspending = wanted === (organization.data.suspended_at ? 'reopen' : 'suspend')
  const planning = wanted !== null && wanted !== 'suspend' && wanted !== 'reopen' ? wanted : null
  const { name, kind, created_at, suspended_at, accesses } = organization.data

  return (
    <Page title={name}>
      <p className="text-slate-600">
        {kindNames[kind]}, tạo lúc {showMoment(created_at)}
      </p>
      {suspended_at && (
        <p className="rounded-lg bg-red-50 p-3 font-medium text-red-800">
          Đang tạm khóa từ {showMoment(suspended_at)}.
        </p>
      )}
      <AccessCards accesses={accesses} />
      {can('subscription.manage') && <PlanSection id={id} open={planning} setOpen={setWanted} />}
      {/* One form at a time: all of them ask for a reason. */}
      {can('support.view_learning', 'support.view_finance') && !suspending && !planning && <OpenAccess id={id} />}
      {can('organization.suspend') && (
        <Suspension organization={organization.data} open={suspending} setWanted={setWanted} />
      )}
      {can('audit.view') && <TextLink to={`/nhat-ky?noi=${id}`}>Nhật ký của nơi này</TextLink>}
    </Page>
  )
}

function OpenAccess({ id }: { id: string }) {
  const can = useCan()
  const client = useQueryClient()
  const navigate = useNavigate()
  const open = useMutation({
    mutationFn: (body: { scope: Scope; reason: string }) => openAccess(id, body),
    onSuccess: (access) => {
      void client.invalidateQueries({ queryKey: ['me'] })
      void client.invalidateQueries({ queryKey: ['organization', id] })
      void navigate(`/xem/${access.id}`)
    },
  })

  return (
    <Section title="Xem dữ liệu để hỗ trợ">
      <p>Chỉ xem được, trong 60 phút. Lý do và từng màn hình bạn mở đều được ghi vào nhật ký, không ai xóa được.</p>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => open.mutate({ scope: value('scope') as Scope, reason: value('reason') }))}
      >
        <Select label="Cần xem" id="scope" name="scope">
          {can('support.view_learning') && <option value="LEARNING">{scopeNames.LEARNING}</option>}
          {can('support.view_finance') && <option value="FINANCE">{scopeNames.FINANCE}</option>}
        </Select>
        <ReasonField
          hint="Ví dụ: cô chủ báo buổi thứ Ba điểm danh sai. Đừng ghi tên hay số điện thoại của học sinh."
          error={open.error}
        />
        <ErrorNote error={open.error} fields={['reason']} />
        <Button type="submit" busy={open.isPending}>
          Bắt đầu xem
        </Button>
      </form>
    </Section>
  )
}

function Suspension({
  organization,
  open,
  setWanted,
}: {
  organization: Organization
  open: boolean
  setWanted: (wanted: 'suspend' | 'reopen' | null) => void
}) {
  const client = useQueryClient()
  const suspended = organization.suspended_at !== null
  const change = useMutation({
    mutationFn: (reason: string) => setSuspension(organization.id, { suspended: !suspended, reason }),
    onSuccess: (changed) => {
      client.setQueryData(['organization', organization.id], changed)
      void client.invalidateQueries({ queryKey: ['organizations'] })
      setWanted(null)
    },
    // Someone else may have done it already.
    onError: () => void client.invalidateQueries({ queryKey: ['organization', organization.id] }),
  })
  const action = suspended ? 'Mở lại' : 'Tạm khóa'

  return (
    <Section title={suspended ? 'Mở lại nơi này' : 'Tạm khóa nơi này'}>
      <p>
        {suspended
          ? 'Mở lại thì nhân viên và phụ huynh dùng được ngay. Dữ liệu vẫn còn nguyên.'
          : 'Nhân viên và phụ huynh của nơi này sẽ không vào được cho tới khi mở lại. Dữ liệu vẫn còn nguyên.'}
      </p>
      {change.isSuccess && !suspended && !open && <Notice>Đã mở lại.</Notice>}
      {!open && <ErrorNote error={change.error} />}
      {open ? (
        <Card>
          <form className="space-y-4" onSubmit={onSubmit((value) => change.mutate(value('reason')))}>
            <ReasonField hint="Được ghi vào nhật ký nội bộ." error={change.error} />
            <ErrorNote error={change.error} fields={['reason']} />
            <div className="flex flex-wrap gap-3">
              <Button type="submit" look={suspended ? 'primary' : 'danger'} busy={change.isPending}>
                {action}
              </Button>
              <Button look="plain" onClick={() => setWanted(null)}>
                Hủy
              </Button>
            </div>
          </form>
        </Card>
      ) : (
        <Button
          look={suspended ? 'plain' : 'danger'}
          onClick={() => {
            change.reset()
            setWanted(suspended ? 'reopen' : 'suspend')
          }}
        >
          {action}…
        </Button>
      )}
    </Section>
  )
}
