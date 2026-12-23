import { useQuery } from '@tanstack/react-query'
import { getReadiness } from './api/client'

export function HomePage() {
  const readiness = useQuery({ queryKey: ['readiness'], queryFn: ({ signal }) => getReadiness(signal) })

  if (readiness.isPending) return <p role="status">Đang kết nối máy chủ…</p>

  if (readiness.isError) {
    return (
      <div role="alert" className="space-y-3">
        <p>Chưa kết nối được máy chủ.</p>
        <button
          type="button"
          className="min-h-11 rounded-lg bg-brand px-4 font-medium text-white"
          onClick={() => void readiness.refetch()}
        >
          Thử lại
        </button>
      </div>
    )
  }

  return <p role="status">Đã kết nối máy chủ.</p>
}
