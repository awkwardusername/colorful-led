//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestWin32StructSizes(t *testing.T) {
	if got := unsafe.Sizeof(guid{}); got != 16 {
		t.Errorf("sizeof(guid) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(hiddAttributes{}); got != 12 {
		t.Errorf("sizeof(hiddAttributes) = %d, want 12", got)
	}
	if got := unsafe.Sizeof(hidpCaps{}); got != 64 {
		t.Errorf("sizeof(hidpCaps) = %d, want 64", got)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if got := unsafe.Sizeof(spDeviceInterfaceData{}); got != 32 {
			t.Errorf("sizeof(spDeviceInterfaceData) on amd64 = %d, want 32", got)
		}
		if got := detailDataCBSize(); got != 8 {
			t.Errorf("detailDataCBSize() on amd64 = %d, want 8", got)
		}
	}
}

func TestWinHIDAPILoadsFromSystem32(t *testing.T) {
	api, err := getWinHIDAPI()
	if err != nil {
		t.Fatalf("getWinHIDAPI() failed: %v", err)
	}
	if api.setupDiGetClassDevsW == nil || api.hidDGetHidGuid == nil {
		t.Fatal("expected resolved Win32 HID procs")
	}
}

func TestWriteOutputReportClosedDevice(t *testing.T) {
	var nilDev *HIDDevice
	if _, err := nilDev.WriteOutputReport([]byte{0}); err == nil {
		t.Error("expected error for nil HIDDevice")
	}
	closed := &HIDDevice{}
	if _, err := closed.WriteOutputReport([]byte{0}); err == nil {
		t.Error("expected error for unopened HIDDevice")
	}
}

func BenchmarkEnumerateTargetVIDPID(b *testing.B) {
	for b.Loop() {
		_, err := EnumerateHIDDevices(TargetVID, TargetPID)
		if err != nil {
			b.Fatal(err)
		}
	}
}
