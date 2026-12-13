//go:build windows

package audio

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

var (
	modOle32   = windows.NewLazySystemDLL("ole32.dll")
	modCombase = windows.NewLazySystemDLL("combase.dll")

	procCoInitializeEx     = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize     = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance   = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree      = modOle32.NewProc("CoTaskMemFree")
	procPropVariantClear   = modOle32.NewProc("PropVariantClear")

	procRoGetActivationFactory = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = modCombase.NewProc("WindowsDeleteString")
)

const (
	coinitMultithreaded = 0x0
	clsctxInprocServer  = 0x1
	clsctxAll           = 0x17
	stgmRead            = 0x0

	eRender  = 0
	eCapture = 1

	eConsole        = 0
	eMultimedia     = 1
	eCommunications = 2

	deviceStateActive = 0x00000001

	audioSessionStateInactive = 0
	audioSessionStateActive   = 1
	audioSessionStateExpired  = 2

	vtLPWSTR = 31
)

var (
	clsidMMDeviceEnumerator = windows.GUID{
		Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C,
		Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E},
	}
	iidIMMDeviceEnumerator = windows.GUID{
		Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35,
		Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6},
	}
	iidIAudioEndpointVolume = windows.GUID{
		Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546,
		Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A},
	}
	iidIAudioSessionManager2 = windows.GUID{
		Data1: 0x77AA99A0, Data2: 0x1BD6, Data3: 0x484F,
		Data4: [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F},
	}
	iidIAudioSessionControl2 = windows.GUID{
		Data1: 0xBFB7FF88, Data2: 0x7239, Data3: 0x4FC9,
		Data4: [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D},
	}
	iidISimpleAudioVolume = windows.GUID{
		Data1: 0x87CE5498, Data2: 0x68D6, Data3: 0x44E5,
		Data4: [8]byte{0x92, 0x15, 0x6D, 0xA4, 0x7E, 0xF8, 0x83, 0xD8},
	}
	iidIAudioMeterInformation = windows.GUID{
		Data1: 0xC02216F6, Data2: 0x8C67, Data3: 0x4B5B,
		Data4: [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64},
	}
	clsidPolicyConfigClient = windows.GUID{
		Data1: 0x870AF99C, Data2: 0x171D, Data3: 0x4F9E,
		Data4: [8]byte{0xAF, 0x0D, 0xE6, 0x3D, 0xF4, 0x0C, 0x2B, 0xC9},
	}
	iidIPolicyConfig = windows.GUID{
		Data1: 0xF8679F50, Data2: 0x850A, Data3: 0x41CF,
		Data4: [8]byte{0x9C, 0x72, 0x43, 0x0F, 0x29, 0x02, 0x90, 0xC8},
	}
	iidAudioPolicyConfig21H2 = windows.GUID{
		Data1: 0xAB3D4648, Data2: 0xE242, Data3: 0x459F,
		Data4: [8]byte{0xB0, 0x2F, 0x54, 0x1C, 0x70, 0x30, 0x63, 0x24},
	}
	iidAudioPolicyConfigDownlevel = windows.GUID{
		Data1: 0x2A59116D, Data2: 0x6C4F, Data3: 0x45E0,
		Data4: [8]byte{0xA7, 0x4F, 0x70, 0x7E, 0x3F, 0xEF, 0x92, 0x58},
	}
)

type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

var pkeyDeviceFriendlyName = propertyKey{
	fmtid: windows.GUID{
		Data1: 0xA45C254E, Data2: 0xDF1C, Data3: 0x4EFD,
		Data4: [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0},
	},
	pid: 14,
}

type propVariant struct {
	vt   uint16
	res1 uint16
	res2 uint16
	res3 uint16
	val  uintptr
	val2 uintptr
}

// nativePtr converts an OS-allocated native pointer address (COM/Win32) to unsafe.Pointer.
func nativePtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(nativePtr(obj))
	fn := *(*uintptr)(unsafe.Add(nativePtr(vtbl), slot*int(unsafe.Sizeof(uintptr(0)))))
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

var float32GuidMethods sync.Map

// comCallFloat32Ptr invokes COM methods taking (float32, uintptr) such as
// IAudioEndpointVolume::SetMasterVolumeLevelScalar and ISimpleAudioVolume::SetMasterVolume.
// Uses purego so float32 is passed in XMM1 per the Windows x64/arm64 ABI.
func comCallFloat32Ptr(obj uintptr, slot int, f float32, ptr uintptr) uintptr {
	vtbl := *(*uintptr)(nativePtr(obj))
	fn := *(*uintptr)(unsafe.Add(nativePtr(vtbl), slot*int(unsafe.Sizeof(uintptr(0)))))
	m, ok := float32GuidMethods.Load(fn)
	if !ok {
		var call func(uintptr, float32, uintptr) uintptr
		purego.RegisterFunc(&call, fn)
		m, _ = float32GuidMethods.LoadOrStore(fn, call)
	}
	return m.(func(uintptr, float32, uintptr) uintptr)(obj, f, ptr)
}

func hresultFailed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

func hresultErr(what string, hr uintptr) error {
	return fmt.Errorf("%s failed: HRESULT 0x%08X", what, uint32(hr))
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func comQueryInterface(obj uintptr, iid *windows.GUID) uintptr {
	if obj == 0 {
		return 0
	}
	var out uintptr
	hr := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hresultFailed(hr) {
		return 0
	}
	return out
}

func coTaskMemString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	s := windows.UTF16PtrToString((*uint16)(nativePtr(ptr)))
	_, _, _ = procCoTaskMemFree.Call(ptr)
	return s
}

func createHString(s string) (uintptr, error) {
	if err := modCombase.Load(); err != nil {
		return 0, err
	}
	u16 := windows.StringToUTF16(s)
	// length excludes trailing NUL
	charLen := uint32(len(u16) - 1)
	var hstr uintptr
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(charLen),
		uintptr(unsafe.Pointer(&hstr)),
	)
	if hresultFailed(hr) {
		return 0, hresultErr("WindowsCreateString", hr)
	}
	return hstr, nil
}

func deleteHString(hstr uintptr) {
	if hstr != 0 {
		_, _, _ = procWindowsDeleteString.Call(hstr)
	}
}
