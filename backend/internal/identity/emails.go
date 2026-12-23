package identity

import (
	"fmt"

	"github.com/viettechno/vietedu/backend/internal/notify"
)

// None of these emails repeats a name from the account: anyone can register
// someone else's address, and would choose the text we send there.

// The product's name is not final; the web app shows the same one.
const product = "VietEdu"

var roleNames = map[Role]string{
	Admin: "Quản trị", Accountant: "Kế toán", Receptionist: "Lễ tân", Teacher: "Giáo viên", Academic: "Quản lý học thuật",
}

func verificationEmail(user User, link string) notify.Email {
	return notify.Email{To: user.Email, Subject: "Xác minh email " + product, Text: fmt.Sprintf(`Chào bạn,

Bấm link dưới đây để xác minh email của bạn trên %s. Link dùng một lần, trong 3 ngày.

%s

Nếu bạn không tạo tài khoản này, hãy bỏ qua email.
`, product, link)}
}

func resetEmail(user User, link string) notify.Email {
	return notify.Email{To: user.Email, Subject: "Đặt lại mật khẩu " + product, Text: fmt.Sprintf(`Chào bạn,

Bấm link dưới đây để đặt mật khẩu mới. Link dùng một lần, trong 1 giờ. Mọi thiết bị đang đăng nhập sẽ bị đăng xuất.

%s

Nếu bạn không yêu cầu, hãy bỏ qua email. Mật khẩu cũ vẫn dùng được.
`, link)}
}

func invitationEmail(to, organization string, role Role, link string) notify.Email {
	return notify.Email{To: to, Subject: "Lời mời tham gia " + organization, Text: fmt.Sprintf(`Chào bạn,

%s mời bạn tham gia trên %s với vai trò %s. Bấm link dưới đây để nhận lời mời. Link dùng một lần, trong 7 ngày.

%s

Nếu bạn không quen nơi gửi lời mời này, hãy bỏ qua email.
`, organization, product, roleNames[role], link)}
}
