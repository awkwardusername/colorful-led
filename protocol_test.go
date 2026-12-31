package main

import (
	"testing"
	"time"
)

func TestEncodeStaticFrameWhite39(t *testing.T) {
	pkts := EncodeStaticFrame(RGB{255, 255, 255}, 39, TotalLEDs)
	if len(pkts) != 11 {
		t.Fatalf("len(pkts) = %d, want 11 (10 data + 1 latch)", len(pkts))
	}

	for chunk := 0; chunk < 10; chunk++ {
		p := pkts[chunk]
		if len(p.Data) != 65 {
			t.Fatalf("packet[%d] len = %d, want 65", chunk, len(p.Data))
		}
		if p.DelayBefore != 0 {
			t.Errorf("packet[%d] DelayBefore = %v, want 0", chunk, p.DelayBefore)
		}
		wantHeader := [5]byte{0x00, 0x01, 0x00, 0x88, byte(chunk)}
		for i := 0; i < 5; i++ {
			if p.Data[i] != wantHeader[i] {
				t.Fatalf("packet[%d] byte[%d] = 0x%02X, want 0x%02X", chunk, i, p.Data[i], wantHeader[i])
			}
		}
		for i := 5; i < 65; i++ {
			if p.Data[i] != 0x63 {
				t.Fatalf("packet[%d] byte[%d] = 0x%02X, want 0x63", chunk, i, p.Data[i])
			}
		}
	}

	latch := pkts[10]
	if latch.DelayBefore != 0 {
		t.Errorf("latch DelayBefore = %v, want 0", latch.DelayBefore)
	}
	wantLatchHeader := [5]byte{0x00, 0x01, 0x00, 0x88, 0xFF}
	for i := 0; i < 5; i++ {
		if latch.Data[i] != wantLatchHeader[i] {
			t.Fatalf("latch byte[%d] = 0x%02X, want 0x%02X", i, latch.Data[i], wantLatchHeader[i])
		}
	}
	for i := 5; i < 65; i++ {
		if latch.Data[i] != 0x00 {
			t.Fatalf("latch byte[%d] = 0x%02X, want 0x00", i, latch.Data[i])
		}
	}
}

func TestEncodeStaticFrameRGBByteOrder(t *testing.T) {
	pkts := EncodeStaticFrame(RGB{0x12, 0x34, 0x56}, 100, TotalLEDs)
	for chunk := 0; chunk < 10; chunk++ {
		for led := 0; led < 20; led++ {
			off := 5 + led*3
			if pkts[chunk].Data[off] != 0x12 || pkts[chunk].Data[off+1] != 0x34 || pkts[chunk].Data[off+2] != 0x56 {
				t.Fatalf("chunk %d led %d = (%02X,%02X,%02X), want (12,34,56)",
					chunk, led, pkts[chunk].Data[off], pkts[chunk].Data[off+1], pkts[chunk].Data[off+2])
			}
		}
	}
}

func TestEncodeStaticFramePartialAndClampedLEDs(t *testing.T) {
	// 25 LEDs: chunk 0 all 20 lit; chunk 1 LEDs 0..4 lit, 5..19 zero; chunks 2..9 zero.
	pkts := EncodeStaticFrame(RGB{0xAA, 0xBB, 0xCC}, 100, 25)
	if len(pkts) != 11 {
		t.Fatalf("len(pkts) = %d, want 11", len(pkts))
	}
	for led := 0; led < 20; led++ {
		off := 5 + led*3
		if pkts[0].Data[off] != 0xAA || pkts[0].Data[off+1] != 0xBB || pkts[0].Data[off+2] != 0xCC {
			t.Fatalf("chunk 0 led %d not lit", led)
		}
	}
	for led := 0; led < 5; led++ {
		off := 5 + led*3
		if pkts[1].Data[off] != 0xAA || pkts[1].Data[off+1] != 0xBB || pkts[1].Data[off+2] != 0xCC {
			t.Fatalf("chunk 1 led %d should be lit", led)
		}
	}
	for i := 5 + 5*3; i < 65; i++ {
		if pkts[1].Data[i] != 0x00 {
			t.Fatalf("chunk 1 byte[%d] = 0x%02X, want 0x00", i, pkts[1].Data[i])
		}
	}
	for chunk := 2; chunk < 10; chunk++ {
		for i := 5; i < 65; i++ {
			if pkts[chunk].Data[i] != 0x00 {
				t.Fatalf("chunk %d byte[%d] = 0x%02X, want 0x00", chunk, i, pkts[chunk].Data[i])
			}
		}
	}

	// Negative LED count clamps to 0.
	zeroPkts := EncodeStaticFrame(RGB{255, 255, 255}, 100, -10)
	for chunk := 0; chunk < 10; chunk++ {
		for i := 5; i < 65; i++ {
			if zeroPkts[chunk].Data[i] != 0x00 {
				t.Fatalf("clamped -10: chunk %d byte[%d] = 0x%02X, want 0x00", chunk, i, zeroPkts[chunk].Data[i])
			}
		}
	}

	// Oversized LED count clamps to 200; brightness > 100 clamps to 100.
	maxPkts := EncodeStaticFrame(RGB{0xFE, 0xFD, 0xFC}, 999, 999)
	for chunk := 0; chunk < 10; chunk++ {
		for led := 0; led < 20; led++ {
			off := 5 + led*3
			if maxPkts[chunk].Data[off] != 0xFE || maxPkts[chunk].Data[off+1] != 0xFD || maxPkts[chunk].Data[off+2] != 0xFC {
				t.Fatalf("clamped 999: chunk %d led %d mismatch", chunk, led)
			}
		}
	}
}

func TestEncodeOff(t *testing.T) {
	pkts := EncodeOff()
	if len(pkts) != 1 {
		t.Fatalf("len(EncodeOff()) = %d, want 1", len(pkts))
	}
	p := pkts[0]
	if p.DelayBefore != 0 {
		t.Errorf("EncodeOff DelayBefore = %v, want 0", p.DelayBefore)
	}
	wantPrefix := [4]byte{0x00, 0x01, 0x00, 0x00}
	for i := 0; i < 4; i++ {
		if p.Data[i] != wantPrefix[i] {
			t.Fatalf("off byte[%d] = 0x%02X, want 0x%02X", i, p.Data[i], wantPrefix[i])
		}
	}
	for i := 4; i < 65; i++ {
		if p.Data[i] != 0x00 {
			t.Fatalf("off byte[%d] = 0x%02X, want 0x00", i, p.Data[i])
		}
	}
}

func TestEncodeSaveToFlash(t *testing.T) {
	p := EncodeSaveToFlash()
	if p.DelayBefore != 100*time.Millisecond {
		t.Fatalf("DelayBefore = %v, want 100ms", p.DelayBefore)
	}
	wantPrefix := [9]byte{0x00, 0x05, 0x01, 0x33, 0x55, 0x77, 0xAA, 0xCC, 0xFF}
	for i := 0; i < 9; i++ {
		if p.Data[i] != wantPrefix[i] {
			t.Fatalf("save byte[%d] = 0x%02X, want 0x%02X", i, p.Data[i], wantPrefix[i])
		}
	}
	for i := 9; i < 65; i++ {
		if p.Data[i] != 0x00 {
			t.Fatalf("save byte[%d] = 0x%02X, want 0x00", i, p.Data[i])
		}
	}
}

func TestFormatPacketHex(t *testing.T) {
	if got := FormatPacketHex(nil); got != "" {
		t.Errorf("FormatPacketHex(nil) = %q, want empty", got)
	}
	if got := FormatPacketHex([]byte{0x0A}); got != "0A" {
		t.Errorf("FormatPacketHex([0x0A]) = %q, want 0A", got)
	}
	if got := FormatPacketHex([]byte{0x00, 0x05, 0xAB, 0xFF}); got != "00 05 AB FF" {
		t.Errorf("FormatPacketHex = %q, want %q", got, "00 05 AB FF")
	}
}

func TestPathTagsAndVIDPID(t *testing.T) {
	cases := []struct {
		path   string
		wantMI string
		vid    uint16
		hasVID bool
		pid    uint16
		hasPID bool
	}{
		{
			path:   `\\?\hid#vid_2f4c&pid_1000&mi_01#a&31828e74&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			wantMI: "MI_01",
			vid:    0x2F4C, hasVID: true,
			pid: 0x1000, hasPID: true,
		},
		{
			path:   `\\?\hid#VID_046D&PID_C547&MI_0a#7&1234&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`,
			wantMI: "MI_0A",
			vid:    0x046D, hasVID: true,
			pid: 0xC547, hasPID: true,
		},
		{
			path:   `\\?\hid#{00001812-0000-1000-8000-00805f9b34fb}_dev_vid&02045e_pid&0916#8&1234`,
			wantMI: "",
			hasVID: false,
			hasPID: false,
		},
		{
			path:   `\\?\hid#david_1234&rapid_5678&hdmi_02#0`,
			wantMI: "",
			hasVID: false,
			hasPID: false,
		},
		{
			path:   `\\?\hid#vid_2f4c0&pid_1000&mi_021#0`,
			wantMI: "",
			hasVID: false,
			pid:    0x1000, hasPID: true,
		},
	}

	for _, tc := range cases {
		d := HIDDeviceInfo{Path: tc.path}
		if got := d.InterfaceTag(); got != tc.wantMI {
			t.Errorf("InterfaceTag(%q) = %q, want %q", tc.path, got, tc.wantMI)
		}
		vid, hasVID, pid, hasPID := pathVIDPID(tc.path)
		if hasVID != tc.hasVID || vid != tc.vid || hasPID != tc.hasPID || pid != tc.pid {
			t.Errorf("pathVIDPID(%q) = (%04X,%v,%04X,%v), want (%04X,%v,%04X,%v)",
				tc.path, vid, hasVID, pid, hasPID, tc.vid, tc.hasVID, tc.pid, tc.hasPID)
		}
	}
}

func TestSelectTargetDevice(t *testing.T) {
	devices := []HIDDeviceInfo{
		{
			Path:                   `\\?\hid#vid_2f4c&pid_1000&mi_01#...`,
			VendorID:               0x2F4C,
			ProductID:              0x1000,
			Product:                "X570-USBHID-LED",
			UsagePage:              0xFF00,
			Usage:                  0x0001,
			OutputReportByteLength: 65,
		},
		{
			Path:                   `\\?\hid#vid_2f4c&pid_1000&mi_02#...`,
			VendorID:               0x2F4C,
			ProductID:              0x1000,
			Product:                "COLORFUL",
			UsagePage:              0xFF01,
			Usage:                  0x0001,
			OutputReportByteLength: 65,
		},
		{
			Path:                   `\\?\hid#vid_2f4c&pid_1000&mi_00#...\kbd`,
			VendorID:               0x2F4C,
			ProductID:              0x1000,
			Product:                "COLORFUL",
			UsagePage:              0x0001,
			Usage:                  0x0006,
			OutputReportByteLength: 2,
		},
	}

	got, err := SelectTargetDevice(devices, TargetVID, TargetPID)
	if err != nil {
		t.Fatalf("SelectTargetDevice unexpected error: %v", err)
	}
	if got.InterfaceTag() != "MI_02" || got.UsagePage != 0xFF01 {
		t.Fatalf("SelectTargetDevice picked %s UsagePage=0x%04X, want MI_02 UsagePage=0xFF01", got.InterfaceTag(), got.UsagePage)
	}

	// Must NOT fall back to MI_01 (UsagePage 0xFF00).
	if _, err := SelectTargetDevice([]HIDDeviceInfo{devices[0], devices[2]}, TargetVID, TargetPID); err == nil {
		t.Fatal("expected error when MI_02 (0xFF01) is absent, but got nil")
	}

	// Must reject wrong OutputReportByteLength.
	badLen := devices[1]
	badLen.OutputReportByteLength = 64
	if _, err := SelectTargetDevice([]HIDDeviceInfo{badLen}, TargetVID, TargetPID); err == nil {
		t.Fatal("expected error when OutputReportByteLength != 65, but got nil")
	}

	// Empty list error.
	if _, err := SelectTargetDevice(nil, TargetVID, TargetPID); err == nil {
		t.Fatal("expected error on empty device list")
	}
}

func BenchmarkEncodeStaticFrame(b *testing.B) {
	for b.Loop() {
		_ = EncodeStaticFrame(RGB{255, 255, 255}, 39, TotalLEDs)
	}
}

func BenchmarkFormatPacketHex(b *testing.B) {
	pkt := EncodeStaticFrame(RGB{255, 255, 255}, 39, TotalLEDs)[0]
	for b.Loop() {
		_ = FormatPacketHex(pkt.Data[:])
	}
}
