// Package vietqr writes the content of VietQR codes: the EMVCo merchant format
// with NAPAS's fields for a transfer to a bank account. Nothing is sent to an
// outside service, which would learn who pays how much.
package vietqr

import (
	"fmt"
	"strconv"
)

// Transfer is what a banking app fills in after it scans the code.
type Transfer struct {
	BankBIN string
	Account string // digits or unaccented letters
	Amount  int64  // whole đồng
	Message string // unaccented letters and digits, at most 25
}

const (
	napas           = "A000000727"
	toAccount       = "QRIBFTTA"
	vietnameseDong  = "704"
	checksumAndSize = "6304"
)

// Content returns the text of the code.
func (t Transfer) Content() string {
	text := field("00", "01") + // version
		field("01", "12") + // for one payment
		field("38", field("00", napas)+
			field("01", field("00", t.BankBIN)+field("01", t.Account))+
			field("02", toAccount)) +
		field("53", vietnameseDong) +
		field("54", strconv.FormatInt(t.Amount, 10)) +
		field("58", "VN") +
		field("62", field("08", t.Message)) +
		checksumAndSize

	return text + fmt.Sprintf("%04X", checksum(text))
}

// field is an ID, the length of the value in two digits, and the value.
func field(id, value string) string { return fmt.Sprintf("%s%02d%s", id, len(value), value) }

// checksum is CRC-16/CCITT-FALSE.
func checksum(text string) uint16 {
	crc := uint16(0xffff)

	for _, char := range []byte(text) {
		crc ^= uint16(char) << 8

		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}

	return crc
}
