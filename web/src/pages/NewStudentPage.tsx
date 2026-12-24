import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { ApiError, createStudent } from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { guardianFields, readGuardian, studentFields } from '../lib/students'
import { Button, ErrorNote, Page, TextLink } from '../ui'
import { StudentFields } from '../ui/StudentFields'
import { GuardianFields } from '../ui/students'

export function NewStudentPage() {
  const { organization_id: id } = useOrganization()
  const navigate = useNavigate()
  const client = useQueryClient()
  const create = useMutation({
    mutationFn: (body: Parameters<typeof createStudent>[1]) => createStudent(id, body),
    onSuccess: (student) => {
      client.setQueryData(['student', id, student.id], student)
      void client.invalidateQueries({ queryKey: ['students', id] })
      void navigate(`../hoc-sinh/${student.id}`, { replace: true })
    },
  })
  const mayRepeat = create.error instanceof ApiError && create.error.code === 'possible_duplicate'

  return (
    <Page title="Thêm học sinh">
      <form
        className="space-y-4"
        // The warning was about what was typed then.
        onChange={() => mayRepeat && create.reset()}
        onSubmit={onSubmit((value) =>
          create.mutate({
            full_name: value('full_name'),
            code: value('code'),
            birth_date: value('birth_date'),
            address: value('address'),
            guardian: readGuardian(value),
            allow_duplicate: mayRepeat,
          }),
        )}
      >
        <StudentFields error={create.error} />
        <h2 className="border-t border-slate-200 pt-4 text-lg font-semibold">Liên hệ phụ huynh</h2>
        <GuardianFields error={create.error} />
        <ErrorNote error={create.error} fields={[...studentFields, ...guardianFields]} />
        <Button type="submit" className="w-full" busy={create.isPending}>
          {mayRepeat ? 'Vẫn thêm hồ sơ mới' : 'Thêm học sinh'}
        </Button>
      </form>
      <TextLink to={`/noi-day/${id}/hoc-sinh`}>Quay lại danh sách</TextLink>
    </Page>
  )
}
