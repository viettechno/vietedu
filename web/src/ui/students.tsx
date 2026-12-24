import type { ConsentStatus, Guardian } from '../api/client'
import { consentNames, relationNames } from '../lib/students'
import { Field, Select } from '.'

const consentLooks: Record<ConsentStatus, string> = {
  PENDING: 'bg-amber-100 text-amber-950',
  GRANTED: 'bg-teal-100 text-teal-900',
  DECLINED: 'bg-red-100 text-red-900',
  WITHDRAWN: 'bg-red-100 text-red-900',
}

export function ConsentBadge({ status }: { status: ConsentStatus }) {
  return (
    <span className={`inline-block rounded-full px-2.5 py-0.5 text-sm font-medium ${consentLooks[status]}`}>
      {consentNames[status]}
    </span>
  )
}

/** Read them back with readGuardian. */
export function GuardianFields({ guardian, error }: { guardian?: Guardian; error: Error | null }) {
  return (
    <>
      <Field
        label="Tên phụ huynh"
        name="guardian_name"
        autoComplete="off"
        required
        maxLength={100}
        defaultValue={guardian?.full_name}
        error={error}
      />
      <Select
        label="Quan hệ với học sinh"
        id="relation"
        name="relation"
        required
        defaultValue={guardian?.relation ?? ''}
      >
        <option value="" disabled>
          Chọn
        </option>
        {Object.entries(relationNames).map(([value, name]) => (
          <option key={value} value={value}>
            {name}
          </option>
        ))}
      </Select>
      <Field
        label="Số điện thoại"
        name="phone"
        type="tel"
        autoComplete="off"
        hint="Cần số điện thoại hoặc email."
        defaultValue={guardian?.phone}
        error={error}
      />
      <Field label="Email" name="email" type="email" autoComplete="off" defaultValue={guardian?.email} error={error} />
    </>
  )
}
