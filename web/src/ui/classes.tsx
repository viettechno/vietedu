import type { Dispatch, SetStateAction } from 'react'
import { ApiError, type Class, type ClassOptions, type SessionTime, type Slot, type TeacherInput } from '../api/client'
import { errorMessage } from '../api/messages'
import { nextSlot, teacherRoleNames } from '../lib/classes'
import { weekdayNames } from '../lib/dates'
import { Button, Field, Select } from '.'

const durations = [45, 60, 75, 90, 105, 120, 150, 180, 240]

function Durations({ current }: { current: number }) {
  return (durations.includes(current) ? durations : [...durations, current].sort((a, b) => a - b)).map((minutes) => (
    <option key={minutes} value={minutes}>
      {minutes} phút
    </option>
  ))
}

/** Name, subject and course of a class. */
export function ClassFields({
  opened,
  options,
  error,
}: {
  opened?: Class
  options: ClassOptions
  error: Error | null
}) {
  return (
    <>
      <Field
        label="Tên lớp"
        name="name"
        autoComplete="off"
        required
        maxLength={100}
        hint="Ví dụ: Toán 6A."
        defaultValue={opened?.name}
        error={error}
      />
      <Field
        label="Môn"
        name="subject"
        list="subjects"
        autoComplete="off"
        required
        maxLength={100}
        hint="Ví dụ: Toán."
        defaultValue={opened?.subject}
        error={error}
      />
      <datalist id="subjects">
        {options.subjects.map(({ name }) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <Field
        label="Khóa (không bắt buộc)"
        name="course"
        list="courses"
        autoComplete="off"
        maxLength={100}
        hint="Ví dụ: Toán 6 nâng cao. Các lớp cùng chương trình thì ghi cùng một khóa."
        defaultValue={opened && opened.course !== opened.subject ? opened.course : ''}
        error={error}
      />
      <datalist id="courses">
        {[...new Set(options.subjects.flatMap(({ courses }) => courses))].map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
    </>
  )
}

export function ApprovalField({ checked = false }: { checked?: boolean }) {
  return (
    <label className="flex min-h-11 cursor-pointer items-center gap-3">
      <input type="checkbox" name="needs_approval" defaultChecked={checked} className="size-5 shrink-0 accent-brand" />
      Học sinh mới phải chờ duyệt mới vào lớp
    </label>
  )
}

interface Editor<T> {
  value: T[]
  onChange: Dispatch<SetStateAction<T[]>>
}

const replaceAt = <T,>(list: T[], at: number, part: Partial<T>) =>
  list.map((item, index) => (index === at ? { ...item, ...part } : item))

/** A row without a person has an empty membership_id, and is left out when saving. */
export function TeachersEditor({
  value,
  onChange,
  people,
}: Editor<TeacherInput> & { people: { membership_id: string; display_name: string }[] }) {
  return (
    <fieldset className="space-y-3">
      <legend className="mb-1 font-medium">Người dạy</legend>
      {value.map((teacher, index) => (
        <div key={index} className="space-y-3 rounded-xl border border-slate-300 p-4">
          <Select
            label={`Người thứ ${index + 1}`}
            id={`teacher-${index}`}
            value={teacher.membership_id}
            onChange={(event) => onChange(replaceAt(value, index, { membership_id: event.target.value }))}
          >
            <option value="">Chưa xếp</option>
            {people
              .filter(
                ({ membership_id: id }) => id === teacher.membership_id || !value.some((v) => v.membership_id === id),
              )
              .map((person) => (
                <option key={person.membership_id} value={person.membership_id}>
                  {person.display_name}
                </option>
              ))}
          </Select>
          <Select
            label={`Vai trò của người thứ ${index + 1}`}
            id={`teacher-role-${index}`}
            value={teacher.role}
            onChange={(event) =>
              onChange(replaceAt(value, index, { role: event.target.value as TeacherInput['role'] }))
            }
          >
            {Object.entries(teacherRoleNames).map(([role, name]) => (
              <option key={role} value={role}>
                {name}
              </option>
            ))}
          </Select>
          <Button look="plain" onClick={() => onChange(value.filter((_, other) => other !== index))}>
            Bỏ người thứ {index + 1}
          </Button>
        </div>
      ))}
      {value.length < Math.min(people.length, 10) && (
        <Button
          look="plain"
          className="w-full"
          onClick={() =>
            onChange([...value, { membership_id: '', role: value.length === 0 ? 'MAIN' : 'ASSISTANT' } as TeacherInput])
          }
        >
          Thêm người dạy
        </Button>
      )}
    </fieldset>
  )
}

export function SlotsEditor({ value, onChange, error }: Editor<Slot> & { error: Error | null }) {
  const complaint = error instanceof ApiError && error.field === 'slots' ? errorMessage(error) : undefined
  return (
    <fieldset className="space-y-3">
      <legend className="mb-1 font-medium">Các buổi trong tuần</legend>
      {value.map((slot, index) => (
        <div key={index} className="space-y-3 rounded-xl border border-slate-300 p-4">
          <Select
            label={`Buổi ${index + 1}`}
            id={`weekday-${index}`}
            value={slot.weekday}
            onChange={(event) => onChange(replaceAt(value, index, { weekday: Number(event.target.value) }))}
          >
            {weekdayNames.map((name, day) => (
              <option key={name} value={day + 1}>
                {name}
              </option>
            ))}
          </Select>
          <div className="grid grid-cols-2 gap-3">
            <Field
              label={`Giờ bắt đầu buổi ${index + 1}`}
              name={`start-${index}`}
              type="time"
              required
              value={slot.start_time}
              onChange={(event) => onChange(replaceAt(value, index, { start_time: event.target.value }))}
            />
            <Select
              label={`Thời lượng buổi ${index + 1}`}
              id={`duration-${index}`}
              value={slot.duration_minutes}
              onChange={(event) => onChange(replaceAt(value, index, { duration_minutes: Number(event.target.value) }))}
            >
              <Durations current={slot.duration_minutes} />
            </Select>
          </div>
          <Button look="plain" onClick={() => onChange(value.filter((_, other) => other !== index))}>
            Bỏ buổi {index + 1}
          </Button>
        </div>
      ))}
      {complaint && (
        <p role="alert" className="text-red-700">
          {complaint}
        </p>
      )}
      {value.length < 14 && (
        <Button look="plain" className="w-full" onClick={() => onChange([...value, nextSlot(value)])}>
          Thêm buổi trong tuần
        </Button>
      )}
    </fieldset>
  )
}

/** Read them back with readSessionTime. */
export function SessionTimeFields({ time, error }: { time: SessionTime; error: Error | null }) {
  return (
    <>
      <Field label="Ngày" name="date" type="date" required defaultValue={time.date} error={error} />
      <Field label="Giờ bắt đầu" name="start_time" type="time" required defaultValue={time.start_time} error={error} />
      <Select label="Thời lượng" id="duration_minutes" name="duration_minutes" defaultValue={time.duration_minutes}>
        <Durations current={time.duration_minutes} />
      </Select>
    </>
  )
}
