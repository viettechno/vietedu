import type { Student } from '../api/client'
import { today } from '../lib/students'
import { Field } from '.'

export function StudentFields({ student, error }: { student?: Student; error: Error | null }) {
  return (
    <>
      <Field
        label="Họ và tên học sinh"
        name="full_name"
        autoComplete="off"
        required
        maxLength={100}
        defaultValue={student?.full_name}
        error={error}
      />
      <Field
        label="Ngày sinh (không bắt buộc)"
        name="birth_date"
        type="date"
        min="1900-01-01"
        max={today()}
        hint="Giúp phân biệt học sinh trùng tên."
        defaultValue={student?.birth_date}
        error={error}
      />
      <Field
        label="Địa chỉ (không bắt buộc)"
        name="address"
        autoComplete="off"
        maxLength={300}
        hint="Chỉ ghi khi cần để liên hệ."
        defaultValue={student?.address}
        error={error}
      />
      <Field
        label={student ? 'Mã học sinh' : 'Mã học sinh (không bắt buộc)'}
        name="code"
        autoComplete="off"
        maxLength={30}
        required={student !== undefined}
        hint={student ? undefined : 'Để trống thì hệ thống tự đặt mã.'}
        defaultValue={student?.code}
        error={error}
      />
    </>
  )
}
