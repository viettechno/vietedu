import { Link, Navigate, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { useLogout, useMe } from './api/session'
import { AcceptGuardianInvitationPage } from './pages/AcceptGuardianInvitationPage'
import { AcceptInvitationPage } from './pages/AcceptInvitationPage'
import { AttendancePage } from './pages/AttendancePage'
import { CalendarPage } from './pages/CalendarPage'
import { ChildCalendarPage, ChildLayout, ChildTuitionPage } from './pages/ChildPages'
import { ClassesPage } from './pages/ClassesPage'
import { ClassTuitionPage } from './pages/ClassTuitionPage'
import { ClassPage } from './pages/ClassPage'
import { CollectPage } from './pages/CollectPage'
import { DebtsPage } from './pages/DebtsPage'
import { ForgotPasswordPage, ResetPasswordPage, VerifyEmailPage } from './pages/EmailLinkPages'
import { EnrollPage } from './pages/EnrollPage'
import { EraseStudentPage } from './pages/EraseStudentPage'
import { HolidayPage } from './pages/HolidayPage'
import { HomePage } from './pages/HomePage'
import { NewClassPage } from './pages/NewClassPage'
import { NewOrganizationPage } from './pages/NewOrganizationPage'
import { OrganizationLayout, OrganizationPage } from './pages/OrganizationPage'
import { OpeningDebtsPage } from './pages/OpeningDebtsPage'
import { OwedMakeupsPage } from './pages/OwedMakeupsPage'
import { PaymentAccountPage } from './pages/PaymentAccountPage'
import { PoliciesPage } from './pages/PoliciesPage'
import { ReminderPage } from './pages/ReminderPage'
import { SubscriptionPage } from './pages/SubscriptionPage'
import { SettingsPage } from './pages/SettingsPage'
import { ImportClassesPage } from './pages/ImportClassesPage'
import { ImportStudentsPage } from './pages/ImportStudentsPage'
import { LoginPage, RegisterPage } from './pages/SignInPages'
import { StaffPage } from './pages/StaffPage'
import { NewStudentPage } from './pages/NewStudentPage'
import { StudentPage } from './pages/StudentPage'
import { StudentPaymentsPage } from './pages/StudentPaymentsPage'
import { StudentsPage } from './pages/StudentsPage'
import { StudentTuitionPage } from './pages/StudentTuitionPage'
import { TuitionMonthPage } from './pages/TuitionMonthPage'
import { TuitionPage } from './pages/TuitionPage'
import { productName } from './product'
import { Loading, LoadError } from './ui'

export function App() {
  return (
    <div className="mx-auto flex min-h-dvh max-w-screen-sm flex-col bg-white">
      <Header />
      <main className="flex-1 px-4 py-6 pb-[max(1.5rem,env(safe-area-inset-bottom))]">
        <Routes>
          <Route path="/dang-nhap" element={<LoginPage />} />
          <Route path="/dang-ky" element={<RegisterPage />} />
          <Route path="/quen-mat-khau" element={<ForgotPasswordPage />} />
          <Route path="/dat-lai-mat-khau" element={<ResetPasswordPage />} />
          <Route path="/xac-minh-email" element={<VerifyEmailPage />} />
          <Route path="/loi-moi" element={<AcceptInvitationPage />} />
          <Route path="/loi-moi-phu-huynh" element={<AcceptGuardianInvitationPage />} />
          <Route element={<SignedIn />}>
            <Route path="/" element={<HomePage />} />
            <Route path="/tao-moi" element={<NewOrganizationPage />} />
            <Route path="/con/:organizationId/:studentId" element={<ChildLayout />}>
              <Route index element={<ChildCalendarPage />} />
              <Route path="hoc-phi" element={<ChildTuitionPage />} />
            </Route>
            <Route path="/noi-day/:organizationId" element={<OrganizationLayout />}>
              <Route index element={<OrganizationPage />} />
              <Route path="nhan-vien" element={<StaffPage />} />
              <Route path="hoc-sinh" element={<StudentsPage />} />
              <Route path="hoc-sinh/them" element={<NewStudentPage />} />
              <Route path="hoc-sinh/nhap-excel" element={<ImportStudentsPage />} />
              <Route path="hoc-sinh/:studentId" element={<StudentPage />} />
              <Route path="lop" element={<ClassesPage />} />
              <Route path="lop/them" element={<NewClassPage />} />
              <Route path="lop/nhap-excel" element={<ImportClassesPage />} />
              <Route path="lop/:classId" element={<ClassPage />} />
              <Route path="lop/:classId/ghi-danh" element={<EnrollPage />} />
              <Route path="lich" element={<CalendarPage />} />
              <Route path="lich/nghi" element={<HolidayPage />} />
              <Route path="hoc-bu" element={<OwedMakeupsPage />} />
              <Route path="lich/:sessionId/diem-danh" element={<AttendancePage />} />
              <Route path="hoc-phi" element={<TuitionPage />} />
              <Route path="hoc-phi/cach-tinh" element={<PoliciesPage />} />
              <Route path="hoc-phi/no-cu" element={<OpeningDebtsPage />} />
              <Route path="hoc-phi/cong-no" element={<DebtsPage />} />
              <Route path="hoc-phi/thang/:month" element={<TuitionMonthPage />} />
              <Route path="lop/:classId/hoc-phi" element={<ClassTuitionPage />} />
              <Route path="hoc-sinh/:studentId/xoa" element={<EraseStudentPage />} />
              <Route path="hoc-sinh/:studentId/hoc-phi" element={<StudentTuitionPage />} />
              <Route path="hoc-sinh/:studentId/thu-tien" element={<StudentPaymentsPage />} />
              <Route path="thu-tien" element={<CollectPage />} />
              <Route path="thu-tien/:statementId" element={<ReminderPage />} />
              <Route path="goi-dich-vu" element={<SubscriptionPage />} />
              <Route path="cai-dat" element={<SettingsPage />} />
              <Route path="cai-dat/tai-khoan" element={<PaymentAccountPage />} />
            </Route>
          </Route>
          <Route path="*" element={<p>Không tìm thấy trang này.</p>} />
        </Routes>
      </main>
    </div>
  )
}

function Header() {
  const me = useMe()
  const logout = useLogout()
  const navigate = useNavigate()
  return (
    <header className="flex items-center justify-between bg-brand px-4 pt-[env(safe-area-inset-top)] text-white">
      <Link to="/" className="inline-flex min-h-14 items-center text-lg font-semibold">
        {productName}
      </Link>
      {me.data && (
        <button
          type="button"
          className="min-h-11 rounded-lg px-3 font-medium hover:bg-brand-dark disabled:opacity-60"
          disabled={logout.isPending}
          // Home, so that the next person on this phone does not land on this one's page.
          onClick={() => logout.mutate(undefined, { onSuccess: () => void navigate('/', { replace: true }) })}
        >
          {logout.isError ? 'Thử đăng xuất lại' : 'Đăng xuất'}
        </button>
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
