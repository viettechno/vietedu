import { Route, Routes } from 'react-router-dom'
import { HomePage } from './HomePage'

export function App() {
  return (
    <div className="mx-auto flex min-h-dvh max-w-screen-sm flex-col">
      <header className="bg-brand px-4 pt-[max(0.75rem,env(safe-area-inset-top))] pb-3 text-lg font-semibold text-white">
        VietEdu
      </header>
      <main className="flex-1 p-4">
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="*" element={<p>Không tìm thấy trang này.</p>} />
        </Routes>
      </main>
    </div>
  )
}
