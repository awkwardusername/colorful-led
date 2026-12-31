package main

import (
	"fmt"
	"strings"
	"time"
)

// Colorful CVN B650M GAMING FROZEN V14 (iGameMBoard_JW_X570, USB\VID_2F4C&PID_1000)
// USB HID protocol constants verified against iGameMBoard.dll & iGameAPI.LED.dll.
const (
	TargetVID       uint16 = 0x2F4C
	TargetPID       uint16 = 0x1000
	TargetUsagePage uint16 = 0xFF01 // MI_02 ("COLORFUL"); do NOT use MI_01 (0xFF00)
	TargetUsage     uint16 = 0x0001

	ReportID        byte = 0x00
	ReportLength         = 65 // 1-byte Report ID (0x00) + 64-byte payload
	PayloadOffset        = 5  // 5-byte Direct LED header before RGB triples
	LEDsPerPacket        = 20 // 20 LEDs * 3 bytes (R,G,B) = 60 bytes (offsets 5..64)
	DataPacketCount      = 10 // chunks 0x00..0x09 cover 200 addressable LED slots
	TotalLEDs            = LEDsPerPacket * DataPacketCount

	CmdOff        byte = 0x00
	CmdDirectData byte = 0x88
	LatchIndex    byte = 0xFF

	SaveFlashDelay = 100 * time.Millisecond
)

var directDataLabels = [DataPacketCount]string{
	"direct-data[0] (LEDs 0..19)",
	"direct-data[1] (LEDs 20..39)",
	"direct-data[2] (LEDs 40..59)",
	"direct-data[3] (LEDs 60..79)",
	"direct-data[4] (LEDs 80..99)",
	"direct-data[5] (LEDs 100..119)",
	"direct-data[6] (LEDs 120..139)",
	"direct-data[7] (LEDs 140..159)",
	"direct-data[8] (LEDs 160..179)",
	"direct-data[9] (LEDs 180..199)",
}

// HIDDeviceInfo holds metadata and HID report capabilities for an enumerated HID interface.
type HIDDeviceInfo struct {
	Path                    string
	VendorID                uint16
	ProductID               uint16
	VersionNumber           uint16
	Manufacturer            string
	Product                 string
	UsagePage               uint16
	Usage                   uint16
	InputReportByteLength   uint16
	OutputReportByteLength  uint16
	FeatureReportByteLength uint16
}

// InterfaceTag extracts the USB interface tag (e.g. "MI_02") from a Windows HID device path if present.
func (d HIDDeviceInfo) InterfaceTag() string {
	mi, ok := parsePathHexTagString(d.Path, "MI_", 2)
	if !ok {
		return ""
	}
	buf := [5]byte{'M', 'I', '_', hexDigits[(mi>>4)&0x0F], hexDigits[mi&0x0F]}
	return string(buf[:])
}

// IsTarget reports whether d is the expected JW_X570 LED control HID interface
// for the given Vendor ID and Product ID.
func (d HIDDeviceInfo) IsTarget(vid, pid uint16) bool {
	return d.VendorID == vid &&
		d.ProductID == pid &&
		d.UsagePage == TargetUsagePage &&
		d.Usage == TargetUsage &&
		d.OutputReportByteLength == ReportLength
}

// pathVIDPID extracts USB VID_XXXX and PID_YYYY values embedded in a Windows HID path, if present.
func pathVIDPID(path string) (vid uint16, hasVID bool, pid uint16, hasPID bool) {
	vid, hasVID = parsePathHexTagString(path, "VID_", 4)
	pid, hasPID = parsePathHexTagString(path, "PID_", 4)
	return vid, hasVID, pid, hasPID
}

// pathVIDPIDUTF16 extracts USB VID_XXXX and PID_YYYY values from a UTF-16 Windows HID path without allocating.
func pathVIDPIDUTF16(path []uint16) (vid uint16, hasVID bool, pid uint16, hasPID bool) {
	at := func(i int) uint16 { return path[i] }
	vid, hasVID = parsePathHexTag(len(path), at, "VID_", 4)
	pid, hasPID = parsePathHexTag(len(path), at, "PID_", 4)
	return vid, hasVID, pid, hasPID
}

func parsePathHexTagString(path, upperPrefix string, digits int) (uint16, bool) {
	return parsePathHexTag(len(path), func(i int) uint16 { return uint16(path[i]) }, upperPrefix, digits)
}

func isPathTagDelim(c uint16) bool {
	return c == '#' || c == '&' || c == '\\' || c == '/' || c == '_' || c == '.'
}

func parsePathHexTag(n int, at func(int) uint16, upperPrefix string, digits int) (uint16, bool) {
	pLen := len(upperPrefix)
	total := pLen + digits
	for i := 0; i+total <= n; i++ {
		if i > 0 && !isPathTagDelim(at(i-1)) {
			continue
		}
		end := i + total
		if end < n && !isPathTagDelim(at(end)) {
			continue
		}

		matched := true
		for j := 0; j < pLen; j++ {
			c := at(i + j)
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			if c != uint16(upperPrefix[j]) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}

		var val uint16
		valid := true
		for j := i + pLen; j < end; j++ {
			c := at(j)
			var nibble uint16
			switch {
			case c >= '0' && c <= '9':
				nibble = c - '0'
			case c >= 'a' && c <= 'f':
				nibble = c - 'a' + 10
			case c >= 'A' && c <= 'F':
				nibble = c - 'A' + 10
			default:
				valid = false
			}
			if !valid {
				break
			}
			val = (val << 4) | nibble
		}
		if valid {
			return val, true
		}
	}
	return 0, false
}

// Packet represents a single 65-byte HID Output Report to send via WriteFile.
type Packet struct {
	Label       string
	DelayBefore time.Duration
	Data        [ReportLength]byte
}

// EncodeStaticFrame builds the 11-packet latched Direct LED frame (CMD 0x88)
// used by iGameMBoard_JW_X570 for hardware-held static color:
//   - Packets 0..9: 00 01 00 88 <idx:00..09> <20 × [R, G, B]>
//   - Packet 10:    00 01 00 88 FF <60 × 0x00> (end-of-frame latch)
//
// brightnessPct is clamped to [0, 100] and applied host-side.
// ledCount is clamped to [0, 200]; LED indices [0, ledCount) receive the scaled color
// and indices [ledCount, 200) are zeroed.
func EncodeStaticFrame(color RGB, brightnessPct, ledCount int) []Packet {
	scaled := ScaleColor(color, brightnessPct)
	count := ClampInt(ledCount, 0, TotalLEDs)

	var fullPayload [LEDsPerPacket * 3]byte
	if count > 0 && (scaled.R != 0 || scaled.G != 0 || scaled.B != 0) {
		for i := 0; i < len(fullPayload); i += 3 {
			fullPayload[i] = scaled.R
			fullPayload[i+1] = scaled.G
			fullPayload[i+2] = scaled.B
		}
	}

	packets := make([]Packet, DataPacketCount+1)
	for chunk := range DataPacketCount {
		pkt := &packets[chunk]
		pkt.Label = directDataLabels[chunk]
		pkt.Data[0] = ReportID
		pkt.Data[1] = 0x01
		pkt.Data[2] = 0x00
		pkt.Data[3] = CmdDirectData
		pkt.Data[4] = byte(chunk)

		lit := min(max(count-chunk*LEDsPerPacket, 0), LEDsPerPacket)
		if lit > 0 {
			copy(pkt.Data[PayloadOffset:], fullPayload[:lit*3])
		}
	}

	latch := &packets[DataPacketCount]
	latch.Label = "direct-latch (0x88 0xFF)"
	latch.Data[0] = ReportID
	latch.Data[1] = 0x01
	latch.Data[2] = 0x00
	latch.Data[3] = CmdDirectData
	latch.Data[4] = LatchIndex

	return packets
}

// EncodeOff builds the single 65-byte hardware OFF Output Report (CMD 0x00):
//
//	00 01 00 00 <61 × 0x00>
func EncodeOff() []Packet {
	return []Packet{{
		Label: "hardware-off (0x00)",
		Data:  [ReportLength]byte{ReportID, 0x01, 0x00, CmdOff},
	}}
}

// EncodeSaveToFlash builds the optional EEPROM persistence Output Report
// preceded by a 100ms delay (X570::SaveLightingEffect):
//
//	00 05 01 33 55 77 AA CC FF <56 × 0x00>
func EncodeSaveToFlash() Packet {
	return Packet{
		Label:       "save-to-flash (EEPROM)",
		DelayBefore: SaveFlashDelay,
		Data:        [ReportLength]byte{ReportID, 0x05, 0x01, 0x33, 0x55, 0x77, 0xAA, 0xCC, 0xFF},
	}
}

// FormatPacketHex formats a byte slice as space-separated uppercase hex bytes.
func FormatPacketHex(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(b)*3 - 1)
	for i, v := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteByte(hexDigits[v>>4])
		sb.WriteByte(hexDigits[v&0x0F])
	}
	return sb.String()
}

// SelectTargetDevice selects the exact JW_X570 LED HID interface (VID 2F4C, PID 1000,
// UsagePage 0xFF01, Usage 0x0001, OutputReportByteLength 65).
func SelectTargetDevice(devices []HIDDeviceInfo, vid, pid uint16) (HIDDeviceInfo, error) {
	var vidPidMatches int
	for _, d := range devices {
		if d.VendorID != vid || d.ProductID != pid {
			continue
		}
		vidPidMatches++
		if d.IsTarget(vid, pid) {
			return d, nil
		}
	}
	if vidPidMatches > 0 {
		return HIDDeviceInfo{}, fmt.Errorf(
			"found %d HID interface(s) for VID_%04X&PID_%04X, but none with UsagePage=0x%04X Usage=0x%04X Out=%d (run 'colorful-led list' to inspect)",
			vidPidMatches, vid, pid, TargetUsagePage, TargetUsage, ReportLength,
		)
	}
	return HIDDeviceInfo{}, fmt.Errorf(
		"Colorful LED controller not found (VID_%04X&PID_%04X UsagePage=0x%04X Usage=0x%04X Out=%d)",
		vid, pid, TargetUsagePage, TargetUsage, ReportLength,
	)
}
