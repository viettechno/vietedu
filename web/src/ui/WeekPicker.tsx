import { addDays, mondayOf } from '../lib/dates'
import { showDate, today } from '../lib/students'
import { Button } from '.'

export function WeekPicker({ monday, go }: { monday: string; go: (monday: string) => void }) {
  const current = mondayOf(today())
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <Button look="plain" aria-label="Tuần trước" onClick={() => go(addDays(monday, -7))}>
          ‹
        </Button>
        <p className="text-center font-medium" aria-live="polite">
          {showDate(monday).slice(0, 5)} đến {showDate(addDays(monday, 6))}
        </p>
        <Button look="plain" aria-label="Tuần sau" onClick={() => go(addDays(monday, 7))}>
          ›
        </Button>
      </div>
      {monday !== current && (
        <Button look="plain" className="w-full" onClick={() => go(current)}>
          Về tuần này
        </Button>
      )}
    </>
  )
}
