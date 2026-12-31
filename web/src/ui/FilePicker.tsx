/** The button that chooses an Excel file to import. */
export function FilePicker({ busy, pick }: { busy: boolean; pick: (file: File) => void }) {
  return (
    <label className="flex min-h-11 cursor-pointer items-center justify-center rounded-lg bg-brand px-4 font-medium text-white focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-teal-600 hover:bg-brand-dark">
      {busy ? 'Đang đọc file…' : 'Chọn file Excel'}
      <input
        type="file"
        accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        className="sr-only"
        disabled={busy}
        onChange={(event) => {
          const file = event.target.files?.[0]
          // So that choosing the same file again, once corrected, counts as a change.
          event.target.value = ''
          if (file) pick(file)
        }}
      />
    </label>
  )
}
