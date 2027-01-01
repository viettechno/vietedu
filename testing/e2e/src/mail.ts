import { expect } from '@playwright/test'
import { mailpitURL } from './settings'

const read = async (path: string): Promise<unknown> => (await fetch(mailpitURL + path)).json()

/** Waits for the email, and returns the link in it. */
export async function linkMailedTo(email: string, subject: string) {
  let link: string | undefined
  await expect
    .poll(async () => {
      const found = (await read(`/api/v1/search?query=to:${email}`)) as { messages: { ID: string; Subject: string }[] }
      const message = found.messages.find((one) => one.Subject.includes(subject))
      if (!message) return false
      const { Text: text } = (await read(`/api/v1/message/${message.ID}`)) as { Text: string }
      link = /https?:\S+#\S+/.exec(text)?.[0]
      return link !== undefined
    })
    .toBe(true)
  return link!
}
