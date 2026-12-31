package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

type fakeSender struct {
	sent    []Packet
	sendErr error
	closed  bool
}

func (f *fakeSender) SendPackets(packets []Packet) error {
	f.sent = append(f.sent, packets...)
	return f.sendErr
}

func (f *fakeSender) Close() error {
	f.closed = true
	return nil
}

func sampleColorfulDevices() []HIDDeviceInfo {
	return []HIDDeviceInfo{
		{
			Path:                   `\\?\hid#vid_2f4c&pid_1000&mi_01#test`,
			VendorID:               TargetVID,
			ProductID:              TargetPID,
			VersionNumber:          0x1101,
			Product:                "X570-USBHID-LED",
			UsagePage:              0xFF00,
			Usage:                  0x0001,
			InputReportByteLength:  65,
			OutputReportByteLength: 65,
		},
		{
			Path:                   `\\?\hid#vid_2f4c&pid_1000&mi_02#test`,
			VendorID:               TargetVID,
			ProductID:              TargetPID,
			VersionNumber:          0x1101,
			Product:                "COLORFUL",
			UsagePage:              TargetUsagePage,
			Usage:                  TargetUsage,
			InputReportByteLength:  65,
			OutputReportByteLength: ReportLength,
		},
	}
}

func TestCLIStaticDryRun(t *testing.T) {
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			return sampleColorfulDevices(), nil
		},
	}
	var out, errBuf bytes.Buffer
	code := runWithBackend([]string{"static", "--color", "FFFFFF", "--brightness", "39", "--dry-run"}, &out, &errBuf, backend)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errBuf.String())
	}

	got := out.String()
	wantPkt0 := "00 01 00 88 00" + strings.Repeat(" 63", 60)
	wantPkt9 := "00 01 00 88 09" + strings.Repeat(" 63", 60)
	wantLatch := "00 01 00 88 FF" + strings.Repeat(" 00", 60)

	for name, needle := range map[string]string{
		"summary":   "scaled=#636363 (99,99,99) leds=200/200",
		"target":    "VID=2F4C PID=1000 MI_02 UsagePage=0xFF01 Usage=0x0001 Out=65",
		"transport": "WriteFile Output Report (65 bytes, 11 packet(s))",
		"packet0":   wantPkt0,
		"packet9":   wantPkt9,
		"latch":     wantLatch,
	} {
		if !strings.Contains(got, needle) {
			t.Errorf("dry-run output missing %s (%q)\nfull output:\n%s", name, needle, got)
		}
	}
	if strings.Contains(got, "00 01 00 AA") {
		t.Error("dry-run output must not contain 0xAA packet for 2F4C:1000")
	}
}

func TestCLIStaticDryRunWithLEDsAndSave(t *testing.T) {
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			return nil, nil
		},
	}
	var out, errBuf bytes.Buffer
	code := runWithBackend([]string{"static", "--color", "#123456", "--brightness", "100", "--leds", "100", "--save", "--dry-run"}, &out, &errBuf, backend)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errBuf.String())
	}

	got := out.String()
	wantPkt4 := "00 01 00 88 04" + strings.Repeat(" 12 34 56", 20)
	wantPkt5 := "00 01 00 88 05" + strings.Repeat(" 00", 60)
	wantSave := "00 05 01 33 55 77 AA CC FF" + strings.Repeat(" 00", 56)

	for name, needle := range map[string]string{
		"notFound": "not detected locally: Colorful LED controller not found",
		"count":    "12 packet(s)",
		"packet4":  wantPkt4,
		"packet5":  wantPkt5,
		"sleep":    "[sleep 100ms before write]",
		"save":     wantSave,
	} {
		if !strings.Contains(got, needle) {
			t.Errorf("output missing %s\nfull output:\n%s", name, got)
		}
	}
}

func TestCLIDryRunReportsEnumerationError(t *testing.T) {
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			return nil, errors.New("setupapi boom")
		},
	}
	var out, errBuf bytes.Buffer
	code := runWithBackend([]string{"off", "--dry-run"}, &out, &errBuf, backend)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "setupapi boom") {
		t.Errorf("expected dry-run to surface enumeration error, got:\n%s", out.String())
	}
}

func TestCLIOffDryRun(t *testing.T) {
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			return sampleColorfulDevices(), nil
		},
	}
	var out, errBuf bytes.Buffer
	code := runWithBackend([]string{"off", "--dry-run"}, &out, &errBuf, backend)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errBuf.String())
	}

	got := out.String()
	wantOff := "00 01 00 00" + strings.Repeat(" 00", 61)
	if !strings.Contains(got, "1 packet(s)") || !strings.Contains(got, wantOff) {
		t.Fatalf("unexpected off dry-run output:\n%s", got)
	}
}

func TestCLIStaticAndOffLiveDispatch(t *testing.T) {
	sender := &fakeSender{}
	var opened HIDDeviceInfo
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			if vid != TargetVID || pid != TargetPID {
				t.Errorf("enumerate called with (%04X, %04X), want (%04X, %04X)", vid, pid, TargetVID, TargetPID)
			}
			return sampleColorfulDevices(), nil
		},
		open: func(info HIDDeviceInfo) (packetSender, error) {
			opened = info
			return sender, nil
		},
	}

	var out, errBuf bytes.Buffer
	code := runWithBackend([]string{"static", "--color", "FFFFFF", "--brightness", "39", "--save"}, &out, &errBuf, backend)
	if code != 0 {
		t.Fatalf("static exit code = %d, stderr = %q", code, errBuf.String())
	}
	if opened.InterfaceTag() != "MI_02" {
		t.Errorf("opened %q, want MI_02", opened.InterfaceTag())
	}
	if len(sender.sent) != 12 {
		t.Errorf("sent %d packets, want 12", len(sender.sent))
	}
	if !sender.closed {
		t.Error("expected sender.Close() to be called")
	}
	if !strings.Contains(out.String(), "ok: static color=#FFFFFF brightness=39% scaled=#636363 (99,99,99) leds=200/200 save=true (12 packets sent to MI_02 UsagePage=0xFF01)") {
		t.Errorf("unexpected stdout: %q", out.String())
	}

	// Verify open and send failure exit codes.
	failOpen := hidBackend{
		enumerate: backend.enumerate,
		open: func(HIDDeviceInfo) (packetSender, error) {
			return nil, errors.New("access denied")
		},
	}
	out.Reset()
	errBuf.Reset()
	if code := runWithBackend([]string{"off"}, &out, &errBuf, failOpen); code != 1 {
		t.Errorf("open error exit code = %d, want 1", code)
	}

	failWrite := hidBackend{
		enumerate: backend.enumerate,
		open: func(HIDDeviceInfo) (packetSender, error) {
			return &fakeSender{sendErr: errors.New("write failed")}, nil
		},
	}
	out.Reset()
	errBuf.Reset()
	if code := runWithBackend([]string{"off"}, &out, &errBuf, failWrite); code != 1 {
		t.Errorf("write error exit code = %d, want 1", code)
	}
}

func TestCLIList(t *testing.T) {
	var gotVID, gotPID uint16
	backend := hidBackend{
		enumerate: func(vid, pid uint16) ([]HIDDeviceInfo, error) {
			gotVID, gotPID = vid, pid
			return sampleColorfulDevices(), nil
		},
	}

	var out, errBuf bytes.Buffer
	if code := runWithBackend([]string{"list"}, &out, &errBuf, backend); code != 0 {
		t.Fatalf("list exit code = %d, stderr = %q", code, errBuf.String())
	}
	if gotVID != TargetVID || gotPID != 0 {
		t.Errorf("default list filter = (%04X, %04X), want (%04X, 0000)", gotVID, gotPID, TargetVID)
	}
	if !strings.Contains(out.String(), "MI_02 UsagePage=0xFF01 Usage=0x0001 In=65 Out=65 Feat=0 [TARGET]") {
		t.Errorf("expected [TARGET] marker on MI_02, got:\n%s", out.String())
	}

	out.Reset()
	if code := runWithBackend([]string{"list", "--all"}, &out, &errBuf, backend); code != 0 {
		t.Fatalf("list --all exit code = %d, stderr = %q", code, errBuf.String())
	}
	if gotVID != 0 || gotPID != 0 {
		t.Errorf("list --all filter = (%04X, %04X), want (0000, 0000)", gotVID, gotPID)
	}
}

func TestParseHexUint16(t *testing.T) {
	cases := []struct {
		in      string
		want    uint16
		wantErr bool
	}{
		{in: "0", want: 0},
		{in: "2F4C", want: 0x2F4C},
		{in: "0x1000", want: 0x1000},
		{in: "0XFFFF", want: 0xFFFF},
		{in: "", wantErr: true},
		{in: "0x", wantErr: true},
		{in: "10000", wantErr: true},
		{in: "NOTHEX", wantErr: true},
	}
	for _, tc := range cases {
		got, err := parseHexUint16(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseHexUint16(%q) = %04X, want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("parseHexUint16(%q) = (%04X, %v), want (%04X, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestCLIErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"unknown"},
		{"static"},
		{"static", "--color", "ZZZZZZ", "--dry-run"},
		{"static", "--color", "FFFFFF", "extra-arg", "--dry-run"},
		{"off", "extra-arg", "--dry-run"},
		{"list", "--vid", "NOTHEX"},
		{"list", "--vid", "0x"},
		{"list", "--pid", ""},
	}

	for _, args := range cases {
		var out, errBuf bytes.Buffer
		if code := run(args, &out, &errBuf); code != 2 {
			t.Errorf("run(%v) = %d, want 2 (stderr=%q)", args, code, errBuf.String())
		}
	}

	var out, errBuf bytes.Buffer
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 {
		t.Errorf("run(--help) = %d, want 0", code)
	}
}
