import { useId, useState } from 'react'
import { Button } from '.'

/** A secret link that is shown once, to send by hand. */
export function ShareLink({ label, link }: { label: string; link: string }) {
  const id = useId()
  const [copied, setCopied] = useState(false)
  const canShare = typeof navigator.share === 'function'

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
    } catch {
      // No permission, or plain HTTP: the link is selected on focus, to copy by hand.
      document.getElementById(id)?.focus()
    }
  }

  return (
    <>
      <input
        id={id}
        readOnly
        aria-label={label}
        value={link}
        onFocus={(event) => event.target.select()}
        className="block min-h-11 w-full rounded-lg border border-slate-400 bg-slate-100 px-3"
      />
      <Button className="w-full" onClick={() => void copy()}>
        {copied ? 'Đã sao chép' : 'Sao chép link'}
      </Button>
      {canShare && (
        <Button
          look="plain"
          className="w-full"
          // Rejects when the person closes the share sheet, which is fine.
          onClick={() => void navigator.share({ url: link }).catch(() => undefined)}
        >
          Chia sẻ
        </Button>
      )}
    </>
  )
}
