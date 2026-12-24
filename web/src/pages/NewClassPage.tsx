import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { createClass, getClassOptions, type ClassOptions, type Slot, type TeacherInput } from '../api/client'
import { chosenTeachers, classFields, nextSlot, useClassChange } from '../lib/classes'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { today } from '../lib/students'
import { Button, ErrorNote, Field, Loading, LoadError, Page, TextLink } from '../ui'
import { ApprovalField, ClassFields, SlotsEditor, TeachersEditor } from '../ui/classes'

export function NewClassPage() {
  const { organization_id: id } = useOrganization()
  const options = useQuery({
    queryKey: ['class-options', id],
    queryFn: ({ signal }) => getClassOptions(id, signal),
  })
  return (
    <Page title="Tạo lớp">
      {options.isPending && <Loading />}
      {!options.data && options.error && <LoadError error={options.error} retry={() => void options.refetch()} />}
      {options.data && <NewClassForm options={options.data} />}
      <TextLink to={`/noi-day/${id}/lop`}>Danh sách lớp</TextLink>
    </Page>
  )
}

function NewClassForm({ options }: { options: ClassOptions }) {
  const { organization_kind: kind } = useOrganization()
  const navigate = useNavigate()
  const alone = kind === 'INDIVIDUAL'
  const self = options.teachers.find((teacher) => teacher.is_self)
  const [teachers, setTeachers] = useState<TeacherInput[]>([
    { membership_id: alone && self ? self.membership_id : '', role: 'MAIN' },
  ])
  const [slots, setSlots] = useState<Slot[]>([nextSlot([])])
  const create = useClassChange(createClass, (created) => void navigate(`../lop/${created.id}`, { replace: true }))

  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        create.mutate({
          name: value('name'),
          subject: value('subject'),
          course: value('course'),
          teachers: chosenTeachers(teachers),
          // Unchecked leaves the choice to the organization.
          ...(value('needs_approval') === 'on' && { needs_approval: true }),
          ...(slots.length > 0 && { schedule: { from: value('from'), to: value('to'), slots } }),
        }),
      )}
    >
      <ClassFields options={options} error={create.error} />
      {!alone && <TeachersEditor value={teachers} onChange={setTeachers} people={options.teachers} />}
      <h2 className="border-t border-slate-200 pt-4 text-lg font-semibold">Lịch hằng tuần</h2>
      <SlotsEditor value={slots} onChange={setSlots} error={create.error} />
      {slots.length > 0 && (
        <>
          <Field
            label="Học từ ngày"
            name="from"
            type="date"
            required
            defaultValue={today()}
            hint="Lớp đã mở từ trước thì ghi ngày cũ, để có đủ các buổi của tháng."
            error={create.error}
          />
          <Field
            label="Đến ngày (không bắt buộc)"
            name="to"
            type="date"
            hint="Để trống nếu lớp học liên tục."
            error={create.error}
          />
        </>
      )}
      {!alone && <ApprovalField />}
      <ErrorNote error={create.error} fields={[...classFields, 'slots', 'from', 'to']} />
      <Button type="submit" className="w-full" busy={create.isPending}>
        Tạo lớp
      </Button>
    </form>
  )
}
