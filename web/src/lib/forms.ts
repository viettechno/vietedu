import type { FormEvent } from 'react'

/** Calls submit with the form's text fields instead of loading a new page. */
export const onSubmit = (submit: (values: (name: string) => string) => void) => (event: FormEvent<HTMLFormElement>) => {
  event.preventDefault()
  const data = new FormData(event.currentTarget)
  submit((name) => String(data.get(name) ?? ''))
}
