import { Link, Navigate, NavLink, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { Loading, LoadError } from '../src/ui'
import './messages'
import { AuditPage } from './pages/AuditPage'
import { GroupsPage } from './pages/GroupsPage'
import { OrganizationPage } from './pages/OrganizationPage'
import { OrganizationsPage } from './pages/OrganizationsPage'
import { LoginPage, SetupPage } from './pages/SignInPages'
import { StaffPage } from './pages/StaffPage'
import { SubscriptionsPage } from './pages/SubscriptionsPage'
import {
  SupportClassPage,
  SupportHomePage,
  SupportLayout,
  SupportSessionPage,
  SupportStudentPage,
} from './pages/SupportPages'
import { useCan, useLogout, useMe } from './session'

export function App() {
  return (
    <div className="mx-auto flex min-h-dvh max-w-3xl flex-col bg-white">
      <Header />
      <main className="flex-1 px-4 py-6 pb-[max(1.5rem,env(safe-area-inset-bottom))]">
        <Routes>
          <Route path="/dang-nhap" element={<LoginPage />} />
          <Route path="/thiet-lap" element={<SetupPage />} />
          <Route element={<SignedIn />}>
            <Route path="/" element={<OrganizationsPage />} />
            <Route path="/trung-tam/:organizationId" element={<OrganizationPage />} />
            <Route path="/xem/:accessId" element={<SupportLayout />}>
              <Route index element={<SupportHomePage />} />
              <Route path="lop/:classId" element={<SupportClassPage />} />
              <Route path="buoi/:sessionId" element={<SupportSessionPage />} />
              <Route path="hoc-sinh/:studentId" element={<SupportStudentPage />} />
            </Route>
            <Route path="/goi" element={<SubscriptionsPage />} />
            <Route path="/nhan-vien" element={<StaffPage />} />
            <Route path="/nhom" element={<GroupsPage />} />
            <Route path="/nhat-ky" element={<AuditPage />} />
          </Route>
          <Route path="*" element={<p>Không tìm thấy trang này.</p>} />
        </Routes>
      </main>
    </div>
  )
}

const tab =
  'inline-flex min-h-11 items-center border-b-4 border-transparent px-3 font-medium whitespace-nowrap hover:bg-slate-700 aria-[current=page]:border-white'

function Header() {
  const me = useMe()
  const can = useCan()
  const logout = useLogout()
  const navigate = useNavigate()
  return (
    <header className="bg-slate-800 pt-[env(safe-area-inset-top)] text-white">
      <div className="flex items-center justify-between px-4">
        <Link to="/" className="inline-flex min-h-14 items-center text-lg font-semibold">
          Viettechno Edu nội bộ
        </Link>
        {me.data && (
          <button
            type="button"
            className="min-h-11 rounded-lg px-3 font-medium hover:bg-slate-700 disabled:opacity-60"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSuccess: () => void navigate('/', { replace: true }) })}
          >
            {logout.isError ? 'Thử đăng xuất lại' : 'Đăng xuất'}
          </button>
        )}
      </div>
      {me.data && (
        <nav aria-label="Các mục" className="flex overflow-x-auto px-1">
          <NavLink to="/" end className={tab}>
            Trung tâm
          </NavLink>
          {can('subscription.manage') && (
            <NavLink to="/goi" className={tab}>
              Gói dịch vụ
            </NavLink>
          )}
          {can('staff.manage', 'group.manage') && (
            <>
              <NavLink to="/nhan-vien" className={tab}>
                Nhân viên
              </NavLink>
              <NavLink to="/nhom" className={tab}>
                Nhóm
              </NavLink>
            </>
          )}
          {can('audit.view') && (
            <NavLink to="/nhat-ky" className={tab}>
              Nhật ký
            </NavLink>
          )}
        </nav>
      )}
    </header>
  )
}

/** Lets only signed-in people through, and brings the others back after they sign in. */
function SignedIn() {
  const me = useMe()
  const location = useLocation()
  if (me.data) return <Outlet />
  if (me.isPending) return <Loading />
  if (me.isError && me.data === undefined) return <LoadError error={me.error} retry={() => void me.refetch()} />
  return <Navigate to="/dang-nhap" replace state={{ from: location.pathname }} />
}
