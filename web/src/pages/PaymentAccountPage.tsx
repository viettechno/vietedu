import { useState } from 'react'
import { getPaymentAccount, setPaymentAccount, type PaymentAccountSetting } from '../api/client'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { useTuition, useTuitionChange } from '../lib/tuition'
import { Button, Card, ErrorNote, Field, Loading, LoadError, Page, SaveButtons, Select, TextLink } from '../ui'

export function PaymentAccountPage() {
  const { organization_id: id, permissions } = useOrganization()
  const [editing, setEditing] = useState(false)
  const query = useTuition(['account'], getPaymentAccount)
  const canManage = permissions.includes('organization.manage')
  const account = query.data?.account
  return (
    <Page title="Tài khoản nhận học phí">
      {query.isPending && <Loading />}
      {query.isError && !query.data && <LoadError error={query.error} retry={() => void query.refetch()} />}
      {query.data && editing && <Edit setting={query.data} close={() => setEditing(false)} />}
      {query.data && !editing && (
        <>
          {account ? (
            <Card>
              <p className="font-semibold">{account.bank_name}</p>
              <p className="text-xl font-bold wrap-anywhere">{account.account_number}</p>
              <p className="break-words">{account.account_holder}</p>
            </Card>
          ) : (
            <p>Chưa có tài khoản nào. Thêm tài khoản để tin nhắc phí có mã QR.</p>
          )}
          {canManage && (
            <Button className="w-full" look={account ? 'plain' : 'primary'} onClick={() => setEditing(true)}>
              {account ? 'Đổi tài khoản' : 'Thêm tài khoản'}
            </Button>
          )}
        </>
      )}
      <TextLink to={`/noi-day/${id}${canManage ? '/cai-dat' : ''}`}>Quay lại</TextLink>
    </Page>
  )
}

function Edit({ setting: { account, banks }, close }: { setting: PaymentAccountSetting; close: () => void }) {
  const save = useTuitionChange(
    (id, input: Parameters<typeof setPaymentAccount>[1]) => setPaymentAccount(id, input),
    close,
  )
  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        save.mutate({
          bank_bin: value('bank_bin'),
          account_number: value('account_number'),
          account_holder: value('account_holder'),
        }),
      )}
    >
      <p>
        Tiền của phụ huynh vào thẳng tài khoản này. Kiểm tra kỹ, rồi quét thử một mã QR trước khi gửi cho phụ huynh.
      </p>
      {account && <p>Mã QR đã gửi trước đây vẫn chuyển vào tài khoản cũ.</p>}
      <Select label="Ngân hàng" id="bank_bin" name="bank_bin" required defaultValue={account?.bank_bin ?? ''}>
        <option value="" disabled>
          Chọn ngân hàng
        </option>
        {banks.map((bank) => (
          <option key={bank.bin} value={bank.bin}>
            {bank.name}
          </option>
        ))}
      </Select>
      <Field
        label="Số tài khoản"
        name="account_number"
        autoComplete="off"
        required
        defaultValue={account?.account_number}
        error={save.error}
      />
      <Field
        label="Tên chủ tài khoản"
        name="account_holder"
        autoComplete="off"
        required
        maxLength={100}
        defaultValue={account?.account_holder}
        hint="Ghi như app ngân hàng hiện, ví dụ NGUYEN THI HOA."
        error={save.error}
      />
      <ErrorNote error={save.error} fields={['account_number', 'account_holder']} />
      <SaveButtons busy={save.isPending} close={close} />
    </form>
  )
}
