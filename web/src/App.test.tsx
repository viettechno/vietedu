import { onlineManager, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { ApiError } from './api/client'
import { createQueryClient, shouldRetry } from './lib/queryClient'

afterEach(() => onlineManager.setOnline(true))

function open(path: string) {
  const client = createQueryClient()
  client.setDefaultOptions({ queries: { ...client.getDefaultOptions().queries, retry: false } })
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

test('recovers when the server comes back', async () => {
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(Response.json({ status: 'unavailable' }, { status: 503 }))
    .mockResolvedValueOnce(Response.json({ status: 'ok' }))
  vi.stubGlobal('fetch', fetch)

  open('/')
  fireEvent.click(await screen.findByRole('button', { name: 'Thử lại' }))

  expect(await screen.findByText('Đã kết nối máy chủ.')).toBeInTheDocument()
})

test('says so while offline', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
  onlineManager.setOnline(false)

  open('/')

  expect(await screen.findByRole('button', { name: 'Thử lại' })).toBeInTheDocument()
})

test('unknown address', () => {
  open('/khong-co')
  expect(screen.getByText('Không tìm thấy trang này.')).toBeInTheDocument()
})

test('retries failures but not refusals', () => {
  expect(shouldRetry(0, new TypeError('offline'))).toBe(true)
  expect(shouldRetry(0, new ApiError(503))).toBe(true)
  expect(shouldRetry(2, new ApiError(503))).toBe(false)
  expect(shouldRetry(0, new ApiError(403))).toBe(false)
})
