import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { createOrganization, type OrganizationKind } from '../api/client'
import { useStoreMembership } from '../api/session'
import { onSubmit } from '../lib/forms'
import { kindNames } from '../lib/roles'
import { Button, ErrorNote, Field, Page } from '../ui'

const choices: { kind: OrganizationKind; hint: string; example: string }[] = [
  { kind: 'CENTER', hint: 'Có nhiều người cùng làm: giáo viên, lễ tân, kế toán.', example: 'Trung tâm Toán Hoa Mai' },
  {
    kind: 'INDIVIDUAL',
    hint: 'Một mình dạy và thu học phí. Sau này chuyển thành trung tâm được.',
    example: 'Lớp cô Lan',
  },
]

export function NewOrganizationPage() {
  const [kind, setKind] = useState<OrganizationKind>('CENTER')
  const navigate = useNavigate()
  const store = useStoreMembership()
  const create = useMutation({
    mutationFn: createOrganization,
    onSuccess: async (membership) => {
      await store(membership)
      void navigate(`/noi-day/${membership.organization_id}`, { replace: true })
    },
  })

  return (
    <Page title="Bạn dạy theo cách nào?">
      <p>Bạn là phụ huynh? Hãy mở link mời mà trung tâm gửi cho bạn để xem lịch học và học phí của con.</p>
      <form className="space-y-5" onSubmit={onSubmit((value) => create.mutate({ kind, name: value('name') }))}>
        <fieldset className="space-y-3">
          <legend className="sr-only">Loại nơi dạy</legend>
          {choices.map((choice) => (
            <label
              key={choice.kind}
              className="flex cursor-pointer gap-3 rounded-xl border border-slate-300 p-4 has-checked:border-brand has-checked:bg-teal-50"
            >
              <input
                type="radio"
                name="kind"
                className="mt-1 size-5 accent-brand"
                checked={kind === choice.kind}
                onChange={() => setKind(choice.kind)}
              />
              <span>
                <span className="block font-semibold">{kindNames[choice.kind]}</span>
                <span className="block text-slate-600">{choice.hint}</span>
              </span>
            </label>
          ))}
        </fieldset>
        <Field
          label={kind === 'CENTER' ? 'Tên trung tâm' : 'Tên lớp hoặc tên bạn'}
          name="name"
          required
          maxLength={100}
          placeholder={`Ví dụ: ${choices.find((choice) => choice.kind === kind)?.example}`}
          error={create.error}
        />
        <ErrorNote error={create.error} fields={['name']} />
        <Button type="submit" className="w-full" busy={create.isPending}>
          Tạo
        </Button>
      </form>
    </Page>
  )
}
