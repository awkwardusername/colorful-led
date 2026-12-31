//go:build windows

package main

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	digcfPresent         = 0x00000002
	digcfDeviceInterface = 0x00000010

	errorInsufficientBuffer = syscall.Errno(122)
	errorNoMoreItems        = syscall.Errno(259)

	hidpStatusSuccess = 0x00110000

	invalidHandleValue        = ^uintptr(0)
	loadLibrarySearchSystem32 = 0x00000800
)

var (
	modKernel32        = syscall.NewLazyDLL("kernel32.dll")
	procLoadLibraryExW = modKernel32.NewProc("LoadLibraryExW")
)

type winHIDAPI struct {
	setupDiGetClassDevsW             *syscall.Proc
	setupDiEnumDeviceInterfaces      *syscall.Proc
	setupDiGetDeviceInterfaceDetailW *syscall.Proc
	setupDiDestroyDeviceInfoList     *syscall.Proc

	hidDGetHidGuid            *syscall.Proc
	hidDGetAttributes         *syscall.Proc
	hidDGetPreparsedData      *syscall.Proc
	hidDFreePreparsedData     *syscall.Proc
	hidPGetCaps               *syscall.Proc
	hidDGetProductString      *syscall.Proc
	hidDGetManufacturerString *syscall.Proc
}

var getWinHIDAPI = sync.OnceValues(loadWinHIDAPI)

func loadSystemDLL(name string) (*syscall.DLL, error) {
	if err := procLoadLibraryExW.Find(); err != nil {
		return nil, fmt.Errorf("kernel32.dll LoadLibraryExW unavailable: %w", err)
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, _, callErr := procLoadLibraryExW.Call(
		uintptr(unsafe.Pointer(namePtr)),
		0,
		loadLibrarySearchSystem32,
	)
	if h == 0 {
		return nil, fmt.Errorf("LoadLibraryExW(%s) failed: %w", name, callErr)
	}
	return &syscall.DLL{Name: name, Handle: syscall.Handle(h)}, nil
}

func loadWinHIDAPI() (*winHIDAPI, error) {
	setupAPI, err := loadSystemDLL("setupapi.dll")
	if err != nil {
		return nil, err
	}
	hidDLL, err := loadSystemDLL("hid.dll")
	if err != nil {
		return nil, err
	}

	var api winHIDAPI
	var firstErr error
	bind := func(dll *syscall.DLL, name string, dst **syscall.Proc) {
		if firstErr != nil {
			return
		}
		p, err := dll.FindProc(name)
		if err != nil {
			firstErr = err
			return
		}
		*dst = p
	}

	bind(setupAPI, "SetupDiGetClassDevsW", &api.setupDiGetClassDevsW)
	bind(setupAPI, "SetupDiEnumDeviceInterfaces", &api.setupDiEnumDeviceInterfaces)
	bind(setupAPI, "SetupDiGetDeviceInterfaceDetailW", &api.setupDiGetDeviceInterfaceDetailW)
	bind(setupAPI, "SetupDiDestroyDeviceInfoList", &api.setupDiDestroyDeviceInfoList)

	bind(hidDLL, "HidD_GetHidGuid", &api.hidDGetHidGuid)
	bind(hidDLL, "HidD_GetAttributes", &api.hidDGetAttributes)
	bind(hidDLL, "HidD_GetPreparsedData", &api.hidDGetPreparsedData)
	bind(hidDLL, "HidD_FreePreparsedData", &api.hidDFreePreparsedData)
	bind(hidDLL, "HidP_GetCaps", &api.hidPGetCaps)
	bind(hidDLL, "HidD_GetProductString", &api.hidDGetProductString)
	bind(hidDLL, "HidD_GetManufacturerString", &api.hidDGetManufacturerString)

	if firstErr != nil {
		return nil, firstErr
	}
	return &api, nil
}

// guid mirrors Win32 GUID (16 bytes).
type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// spDeviceInterfaceData mirrors Win32 SP_DEVICE_INTERFACE_DATA.
// On windows/amd64 this is 32 bytes (4 + 16 + 4 + 8).
type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid guid
	flags              uint32
	reserved           uintptr
}

// hiddAttributes mirrors Win32 HIDD_ATTRIBUTES (12 bytes).
type hiddAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

// hidpCaps mirrors Win32 HIDP_CAPS (64 bytes, all uint16 fields).
type hidpCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

// detailDataCBSize returns the Win32 sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_W):
// 8 bytes on 64-bit Windows (8-byte struct packing), 6 bytes on 32-bit Windows (1-byte packing).
func detailDataCBSize() uint32 {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		return 8
	}
	return 6
}

// EnumerateHIDDevices enumerates present Windows HID device interfaces.
// If vid != 0, only devices matching VendorID == vid are returned.
// If pid != 0, only devices matching ProductID == pid are returned.
func EnumerateHIDDevices(vid, pid uint16) ([]HIDDeviceInfo, error) {
	api, err := getWinHIDAPI()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Windows HID APIs: %w", err)
	}

	var hidGUID guid
	api.hidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	hDevInfo, _, callErr := api.setupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGUID)),
		0,
		0,
		uintptr(digcfPresent|digcfDeviceInterface),
	)
	if hDevInfo == invalidHandleValue || hDevInfo == 0 {
		return nil, fmt.Errorf("SetupDiGetClassDevsW failed: %w", callErr)
	}
	defer api.setupDiDestroyDeviceInfoList.Call(hDevInfo)

	var (
		devices   []HIDDeviceInfo
		ifaceData spDeviceInterfaceData
		reqSize   uint32
		stackBuf  [260]uint16
		scratch   = stackBuf[:]
	)
	ifaceDataSize := uint32(unsafe.Sizeof(ifaceData))
	for idx := uint32(0); ; idx++ {
		ifaceData = spDeviceInterfaceData{cbSize: ifaceDataSize}

		ok, _, enumErr := api.setupDiEnumDeviceInterfaces.Call(
			hDevInfo,
			0,
			uintptr(unsafe.Pointer(&hidGUID)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifaceData)),
		)
		if ok == 0 {
			if errors.Is(enumErr, errorNoMoreItems) {
				break
			}
			return devices, fmt.Errorf("SetupDiEnumDeviceInterfaces(%d) failed: %w", idx, enumErr)
		}

		var pathU16 []uint16
		pathU16, scratch, err = getDeviceInterfacePathUTF16(api, hDevInfo, &ifaceData, &reqSize, scratch)
		if err != nil || len(pathU16) == 0 {
			continue
		}

		// Fast path: skip USB HID interfaces whose embedded VID/PID clearly cannot match
		// before converting the UTF-16 path or opening a Win32 handle.
		// Non-USB HID paths without explicit VID_/PID_ tags fall through to HidD_GetAttributes.
		if vid != 0 || pid != 0 {
			pVID, hasVID, pPID, hasPID := pathVIDPIDUTF16(pathU16)
			if (vid != 0 && hasVID && pVID != vid) || (pid != 0 && hasPID && pPID != pid) {
				continue
			}
		}

		path := syscall.UTF16ToString(pathU16)
		info, matched, err := queryHIDDeviceInfo(api, path, vid, pid)
		if err != nil || !matched {
			continue
		}
		devices = append(devices, info)
	}

	return devices, nil
}

func getDeviceInterfacePathUTF16(api *winHIDAPI, hDevInfo uintptr, ifaceData *spDeviceInterfaceData, reqSize *uint32, scratch []uint16) ([]uint16, []uint16, error) {
	cbSize := detailDataCBSize()
	if len(scratch) < int((cbSize+1)/2) {
		scratch = make([]uint16, 260)
	}

	// SP_DEVICE_INTERFACE_DETAIL_DATA_W layout: uint32 cbSize (little-endian) followed by UTF-16LE DevicePath.
	scratch[0] = uint16(cbSize)
	scratch[1] = uint16(cbSize >> 16)

	*reqSize = 0
	ok, _, err := api.setupDiGetDeviceInterfaceDetailW.Call(
		hDevInfo,
		uintptr(unsafe.Pointer(ifaceData)),
		uintptr(unsafe.Pointer(&scratch[0])),
		uintptr(len(scratch)*2),
		uintptr(unsafe.Pointer(reqSize)),
		0,
	)
	if ok == 0 {
		if !errors.Is(err, errorInsufficientBuffer) {
			return nil, scratch, fmt.Errorf("SetupDiGetDeviceInterfaceDetailW failed: %w", err)
		}
		if *reqSize < cbSize {
			return nil, scratch, fmt.Errorf("SetupDiGetDeviceInterfaceDetailW returned invalid size %d", *reqSize)
		}
		u16Need := int((*reqSize + 1) / 2)
		if cap(scratch) < u16Need {
			scratch = make([]uint16, u16Need)
		} else {
			scratch = scratch[:u16Need]
		}
		scratch[0] = uint16(cbSize)
		scratch[1] = uint16(cbSize >> 16)

		ok, _, err = api.setupDiGetDeviceInterfaceDetailW.Call(
			hDevInfo,
			uintptr(unsafe.Pointer(ifaceData)),
			uintptr(unsafe.Pointer(&scratch[0])),
			uintptr(*reqSize),
			uintptr(unsafe.Pointer(reqSize)),
			0,
		)
		if ok == 0 {
			return nil, scratch, fmt.Errorf("SetupDiGetDeviceInterfaceDetailW failed: %w", err)
		}
	}

	limit := len(scratch)
	if *reqSize >= 4 {
		limit = min(limit, int(*reqSize/2))
	}
	if limit <= 2 {
		return nil, scratch, nil
	}
	pathU16 := scratch[2:limit]
	for i, c := range pathU16 {
		if c == 0 {
			pathU16 = pathU16[:i]
			break
		}
	}
	return pathU16, scratch, nil
}

func openHIDHandle(path string, desiredAccess uint32) (syscall.Handle, error) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, fmt.Errorf("invalid device path: %w", err)
	}
	h, err := syscall.CreateFile(
		pathPtr,
		desiredAccess,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		return syscall.InvalidHandle, fmt.Errorf("CreateFileW(%s) failed: %w", path, err)
	}
	return h, nil
}

func queryHIDDeviceInfo(api *winHIDAPI, path string, filterVID, filterPID uint16) (HIDDeviceInfo, bool, error) {
	// Access=0 allows querying HID attributes, preparsed caps, and descriptor strings
	// without requiring read/write access or conflicting with exclusive opens.
	h, err := openHIDHandle(path, 0)
	if err != nil {
		return HIDDeviceInfo{}, false, err
	}
	defer syscall.CloseHandle(h)

	var attr hiddAttributes
	attr.size = uint32(unsafe.Sizeof(attr))
	r1, _, attrErr := api.hidDGetAttributes.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&attr)),
	)
	if byte(r1) == 0 {
		return HIDDeviceInfo{}, false, fmt.Errorf("HidD_GetAttributes failed: %w", attrErr)
	}
	if filterVID != 0 && attr.vendorID != filterVID {
		return HIDDeviceInfo{}, false, nil
	}
	if filterPID != 0 && attr.productID != filterPID {
		return HIDDeviceInfo{}, false, nil
	}

	info := HIDDeviceInfo{
		Path:          path,
		VendorID:      attr.vendorID,
		ProductID:     attr.productID,
		VersionNumber: attr.versionNumber,
		Manufacturer:  getHIDString(api.hidDGetManufacturerString, h),
		Product:       getHIDString(api.hidDGetProductString, h),
	}

	var preparsed uintptr
	r1, _, _ = api.hidDGetPreparsedData.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&preparsed)),
	)
	if byte(r1) != 0 && preparsed != 0 {
		defer api.hidDFreePreparsedData.Call(preparsed)
		var caps hidpCaps
		status, _, _ := api.hidPGetCaps.Call(
			preparsed,
			uintptr(unsafe.Pointer(&caps)),
		)
		if uint32(status) == hidpStatusSuccess {
			info.UsagePage = caps.UsagePage
			info.Usage = caps.Usage
			info.InputReportByteLength = caps.InputReportByteLength
			info.OutputReportByteLength = caps.OutputReportByteLength
			info.FeatureReportByteLength = caps.FeatureReportByteLength
		}
	}

	return info, true, nil
}

func getHIDString(proc *syscall.Proc, h syscall.Handle) string {
	var buf [256]uint16
	r1, _, _ := proc.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)*2),
	)
	if byte(r1) == 0 {
		return ""
	}
	buf[len(buf)-1] = 0
	return syscall.UTF16ToString(buf[:])
}

// HIDDevice represents an open writable handle to a HID interface.
type HIDDevice struct {
	Handle syscall.Handle
	Info   HIDDeviceInfo
}

// OpenHIDDevice opens a HID interface for Output Report transfer via WriteFile.
func OpenHIDDevice(info HIDDeviceInfo) (*HIDDevice, error) {
	h, err := openHIDHandle(info.Path, syscall.GENERIC_READ|syscall.GENERIC_WRITE)
	if err != nil {
		// Fall back to write-only if another client holds read access without share-read.
		h2, err2 := openHIDHandle(info.Path, syscall.GENERIC_WRITE)
		if err2 != nil {
			return nil, fmt.Errorf("cannot open HID device (is another RGB service holding it exclusively?): %w", err2)
		}
		h = h2
	}
	return &HIDDevice{Handle: h, Info: info}, nil
}

// Close releases the underlying Win32 handle.
func (d *HIDDevice) Close() error {
	if d == nil || d.Handle == syscall.InvalidHandle || d.Handle == 0 {
		return nil
	}
	err := syscall.CloseHandle(d.Handle)
	d.Handle = syscall.InvalidHandle
	return err
}

// WriteOutputReport sends a single HID Output Report via Win32 WriteFile.
// report[0] must be the HID Report ID (0x00).
func (d *HIDDevice) WriteOutputReport(report []byte) (int, error) {
	if d == nil || d.Handle == syscall.InvalidHandle || d.Handle == 0 {
		return 0, errors.New("HID device is not open")
	}
	if len(report) == 0 {
		return 0, errors.New("empty HID output report")
	}
	var written uint32
	if err := syscall.WriteFile(d.Handle, report, &written, nil); err != nil {
		return int(written), fmt.Errorf("WriteFile failed: %w", err)
	}
	if int(written) != len(report) {
		return int(written), fmt.Errorf("short WriteFile: wrote %d of %d bytes", written, len(report))
	}
	return int(written), nil
}

// SendPackets transmits a sequence of 65-byte Output Reports via WriteFile,
// honoring any DelayBefore (such as the 100ms delay before Save-to-Flash).
func (d *HIDDevice) SendPackets(packets []Packet) error {
	for i := range packets {
		pkt := &packets[i]
		if pkt.DelayBefore > 0 {
			time.Sleep(pkt.DelayBefore)
		}
		if _, err := d.WriteOutputReport(pkt.Data[:]); err != nil {
			return fmt.Errorf("packet %d (%s): %w", i, pkt.Label, err)
		}
	}
	return nil
}
