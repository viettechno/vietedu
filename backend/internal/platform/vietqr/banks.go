package vietqr

import "slices"

// Bank is a bank that can receive transfers by VietQR.
type Bank struct {
	BIN  string `json:"bin"`
	Name string `json:"name"`
}

// The codes of the State Bank's list of 31/12/2023, and NAPAS's own ones for
// banks that it does not name. The banks most used come first.
var banks = []Bank{
	{"970415", "VietinBank"},
	{"970436", "Vietcombank"},
	{"970418", "BIDV"},
	{"970405", "Agribank"},
	{"970407", "Techcombank"},
	{"970422", "MB Bank"},
	{"970416", "ACB"},
	{"970432", "VPBank"},
	{"970423", "TPBank"},
	{"970403", "Sacombank"},
	{"970425", "ABBANK"},
	{"970409", "Bac A Bank"},
	{"970438", "BaoViet Bank"},
	{"970454", "BVBank (Bản Việt)"},
	{"546034", "Cake"},
	{"422589", "CIMB"},
	{"970446", "Co-opBank"},
	{"970431", "Eximbank"},
	{"970408", "GPBank"},
	{"970437", "HDBank"},
	{"970442", "Hong Leong Bank"},
	{"458761", "HSBC"},
	{"970434", "Indovina Bank"},
	{"668888", "KBank"},
	{"970452", "KienlongBank"},
	{"970449", "LPBank"},
	{"970414", "MBV (OceanBank cũ)"},
	{"970426", "MSB"},
	{"970428", "Nam A Bank"},
	{"970419", "NCB"},
	{"970448", "OCB"},
	{"970430", "PGBank"},
	{"970439", "Public Bank"},
	{"970412", "PVcomBank"},
	{"970400", "Saigonbank"},
	{"970429", "SCB"},
	{"970440", "SeABank"},
	{"970443", "SHB"},
	{"970424", "Shinhan Bank"},
	{"970410", "Standard Chartered"},
	{"963388", "Timo"},
	{"546035", "Ubank"},
	{"970458", "UOB"},
	{"970444", "VCBNeo (CBBank cũ)"},
	{"970441", "VIB"},
	{"970427", "VietABank"},
	{"970433", "VietBank"},
	{"970406", "Vikki Bank (DongA Bank cũ)"},
	{"970421", "VRB"},
	{"970457", "Woori Bank"},
}

// Banks lists the banks to choose from.
func Banks() []Bank { return slices.Clone(banks) }

// BankName returns the name of the bank with this BIN, or "" if there is none.
func BankName(bin string) string {
	at := slices.IndexFunc(banks, func(b Bank) bool { return b.BIN == bin })
	if at < 0 {
		return ""
	}

	return banks[at].Name
}
