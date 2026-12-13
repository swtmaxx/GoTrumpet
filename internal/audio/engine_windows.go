//go:build windows

package audio

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetForegroundWindow        = modUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId   = modUser32.NewProc("GetWindowThreadProcessId")
	procEnumChildWindows           = modUser32.NewProc("EnumChildWindows")
	procQueryFullProcessImageNameW = modKernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	devInterfaceAudioRender = "#{e6327cad-dcec-4949-ae8a-991e976a79d2}"
	mmDevAPIToken           = `\\?\SWD#MMDEVAPI#`
)

// WindowsEngine executes all Windows Core Audio COM calls on a single locked COM thread.
type WindowsEngine struct {
	reqCh   chan func()
	closeCh chan struct{}
	once    sync.Once

	enumerator        uintptr
	policyConfig      uintptr
	audioPolicyConfig uintptr
}

// NewBackend creates and initializes the Windows Core Audio backend.
func NewBackend() (Backend, error) {
	e := &WindowsEngine{
		reqCh:   make(chan func(), 64),
		closeCh: make(chan struct{}),
	}
	initErr := make(chan error, 1)
	go e.workerLoop(initErr)
	if err := <-initErr; err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

func (e *WindowsEngine) workerLoop(initErr chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if hresultFailed(hr) && uint32(hr) != 0x80010106 { // RPC_E_CHANGED_MODE is acceptable
		initErr <- hresultErr("CoInitializeEx", hr)
		return
	}
	defer procCoUninitialize.Call()

	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&e.enumerator)),
	)
	if hresultFailed(hr) || e.enumerator == 0 {
		initErr <- hresultErr("CoCreateInstance(MMDeviceEnumerator)", hr)
		return
	}

	initErr <- nil

	for {
		select {
		case fn := <-e.reqCh:
			fn()
		case <-e.closeCh:
			comRelease(e.audioPolicyConfig)
			comRelease(e.policyConfig)
			comRelease(e.enumerator)
			e.audioPolicyConfig = 0
			e.policyConfig = 0
			e.enumerator = 0
			return
		}
	}
}

func (e *WindowsEngine) do(fn func() error) error {
	done := make(chan error, 1)
	select {
	case <-e.closeCh:
		return fmt.Errorf("audio engine closed")
	case e.reqCh <- func() { done <- fn() }:
	}
	select {
	case err := <-done:
		return err
	case <-e.closeCh:
		return fmt.Errorf("audio engine closed")
	}
}

func (e *WindowsEngine) Close() {
	e.once.Do(func() {
		close(e.closeCh)
	})
}

func (e *WindowsEngine) Snapshot() (Snapshot, error) {
	var snap Snapshot
	err := e.do(func() error {
		var err error
		snap, err = e.snapshotLocked()
		return err
	})
	return snap, err
}

func (e *WindowsEngine) snapshotLocked() (Snapshot, error) {
	defaultID := e.getDefaultDeviceIDLocked(eConsole)
	if defaultID == "" {
		defaultID = e.getDefaultDeviceIDLocked(eMultimedia)
	}

	var col uintptr
	hr := comCall(e.enumerator, 3, eRender, deviceStateActive, uintptr(unsafe.Pointer(&col)))
	if hresultFailed(hr) || col == 0 {
		return Snapshot{}, hresultErr("EnumAudioEndpoints", hr)
	}
	defer comRelease(col)

	var count uint32
	hr = comCall(col, 3, uintptr(unsafe.Pointer(&count)))
	if hresultFailed(hr) {
		return Snapshot{}, hresultErr("IMMDeviceCollection.GetCount", hr)
	}

	snap := Snapshot{
		DefaultDeviceID: defaultID,
		Devices:         make([]Device, 0, count),
	}

	// Deduplicate sessions sharing the same (deviceID, processName/system) so multi-stream
	// apps like Chrome show a single clean slider per output device.
	seenSessions := make(map[string]int)

	for i := uint32(0); i < count; i++ {
		var dev uintptr
		hr = comCall(col, 4, uintptr(i), uintptr(unsafe.Pointer(&dev)))
		if hresultFailed(hr) || dev == 0 {
			continue
		}

		d := e.readDeviceLocked(dev, defaultID)
		if d.ID != "" {
			snap.Devices = append(snap.Devices, d)
			devSessions := e.readSessionsLocked(dev, d.ID)
			for _, s := range devSessions {
				if idx, exists := seenSessions[s.Key]; exists {
					existing := &snap.Sessions[idx]
					if s.Active && !existing.Active {
						existing.Volume = s.Volume
					}
					if s.Active {
						existing.Active = true
					}
					if s.Peak > existing.Peak {
						existing.Peak = s.Peak
					}
					if !s.Muted {
						existing.Muted = false
					}
				} else {
					seenSessions[s.Key] = len(snap.Sessions)
					snap.Sessions = append(snap.Sessions, s)
				}
			}
		}
		comRelease(dev)
	}

	sort.Slice(snap.Devices, func(i, j int) bool {
		if snap.Devices[i].IsDefault != snap.Devices[j].IsDefault {
			return snap.Devices[i].IsDefault
		}
		return strings.ToLower(snap.Devices[i].Name) < strings.ToLower(snap.Devices[j].Name)
	})

	sort.Slice(snap.Sessions, func(i, j int) bool {
		if snap.Sessions[i].IsSystem != snap.Sessions[j].IsSystem {
			return !snap.Sessions[i].IsSystem
		}
		if snap.Sessions[i].Active != snap.Sessions[j].Active {
			return snap.Sessions[i].Active
		}
		return strings.ToLower(snap.Sessions[i].Label()) < strings.ToLower(snap.Sessions[j].Label())
	})

	return snap, nil
}

func (e *WindowsEngine) getDefaultDeviceIDLocked(role uint32) string {
	var dev uintptr
	hr := comCall(e.enumerator, 4, eRender, uintptr(role), uintptr(unsafe.Pointer(&dev)))
	if hresultFailed(hr) || dev == 0 {
		return ""
	}
	defer comRelease(dev)
	var idPtr uintptr
	if hr := comCall(dev, 5, uintptr(unsafe.Pointer(&idPtr))); hresultFailed(hr) {
		return ""
	}
	return coTaskMemString(idPtr)
}

func (e *WindowsEngine) readDeviceLocked(dev uintptr, defaultID string) Device {
	var idPtr uintptr
	if hr := comCall(dev, 5, uintptr(unsafe.Pointer(&idPtr))); hresultFailed(hr) {
		return Device{}
	}
	id := coTaskMemString(idPtr)
	name := e.readDeviceFriendlyNameLocked(dev)
	if name == "" {
		name = id
	}

	d := Device{
		ID:        id,
		Name:      name,
		IsDefault: id != "" && id == defaultID,
	}

	var epVol uintptr
	if hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&epVol))); !hresultFailed(hr) && epVol != 0 {
		var scalar float32
		if !hresultFailed(comCall(epVol, 9, uintptr(unsafe.Pointer(&scalar)))) {
			d.Volume = ScalarToPct(scalar)
		}
		var muted int32
		if !hresultFailed(comCall(epVol, 15, uintptr(unsafe.Pointer(&muted)))) {
			d.Muted = muted != 0
		}
		comRelease(epVol)
	}

	var meter uintptr
	if hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioMeterInformation)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&meter))); !hresultFailed(hr) && meter != 0 {
		var peak float32
		if !hresultFailed(comCall(meter, 3, uintptr(unsafe.Pointer(&peak)))) {
			d.Peak = float64(peak)
		}
		comRelease(meter)
	}
	return d
}

func (e *WindowsEngine) readDeviceFriendlyNameLocked(dev uintptr) string {
	var store uintptr
	hr := comCall(dev, 4, stgmRead, uintptr(unsafe.Pointer(&store)))
	if hresultFailed(hr) || store == 0 {
		return ""
	}
	defer comRelease(store)

	var pv propVariant
	key := pkeyDeviceFriendlyName
	hr = comCall(store, 5, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&pv)))
	if hresultFailed(hr) {
		return ""
	}
	defer func() {
		_, _, _ = procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	}()

	if pv.vt == vtLPWSTR && pv.val != 0 {
		return windows.UTF16PtrToString((*uint16)(nativePtr(pv.val)))
	}
	return ""
}

func (e *WindowsEngine) readSessionsLocked(dev uintptr, deviceID string) []Session {
	var mgr2 uintptr
	hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&mgr2)))
	if hresultFailed(hr) || mgr2 == 0 {
		return nil
	}
	defer comRelease(mgr2)

	var enum uintptr
	hr = comCall(mgr2, 5, uintptr(unsafe.Pointer(&enum)))
	if hresultFailed(hr) || enum == 0 {
		return nil
	}
	defer comRelease(enum)

	var count int32
	if hr := comCall(enum, 3, uintptr(unsafe.Pointer(&count))); hresultFailed(hr) || count <= 0 {
		return nil
	}

	out := make([]Session, 0, count)
	for i := int32(0); i < count; i++ {
		var ctrl uintptr
		if hr := comCall(enum, 4, uintptr(i), uintptr(unsafe.Pointer(&ctrl))); hresultFailed(hr) || ctrl == 0 {
			continue
		}
		ctrl2 := comQueryInterface(ctrl, &iidIAudioSessionControl2)
		if ctrl2 == 0 {
			comRelease(ctrl)
			continue
		}

		var state uint32
		_ = comCall(ctrl2, 3, uintptr(unsafe.Pointer(&state)))
		if state == audioSessionStateExpired {
			comRelease(ctrl2)
			comRelease(ctrl)
			continue
		}

		isSystem := comCall(ctrl2, 15) == 0 // S_OK
		var pid uint32
		_ = comCall(ctrl2, 14, uintptr(unsafe.Pointer(&pid)))

		var dispPtr uintptr
		_ = comCall(ctrl2, 4, uintptr(unsafe.Pointer(&dispPtr)))
		dispName := coTaskMemString(dispPtr)

		var instPtr uintptr
		_ = comCall(ctrl2, 13, uintptr(unsafe.Pointer(&instPtr)))
		instID := coTaskMemString(instPtr)

		exePath, procName := queryProcessInfo(pid)
		if !isSystem && pid > 0 && procName == "" {
			// Process has likely exited while session lingers briefly.
			comRelease(ctrl2)
			comRelease(ctrl)
			continue
		}

		var volPct int
		var muted bool
		simpleVol := comQueryInterface(ctrl, &iidISimpleAudioVolume)
		if simpleVol != 0 {
			var scalar float32
			if !hresultFailed(comCall(simpleVol, 4, uintptr(unsafe.Pointer(&scalar)))) {
				volPct = ScalarToPct(scalar)
			}
			var m int32
			if !hresultFailed(comCall(simpleVol, 6, uintptr(unsafe.Pointer(&m)))) {
				muted = m != 0
			}
			comRelease(simpleVol)
		}

		var peak float64
		meter := comQueryInterface(ctrl, &iidIAudioMeterInformation)
		if meter != 0 {
			var p float32
			if !hresultFailed(comCall(meter, 3, uintptr(unsafe.Pointer(&p)))) {
				peak = float64(p)
			}
			comRelease(meter)
		}

		var key string
		switch {
		case isSystem:
			key = deviceID + "|sys"
		case procName != "":
			key = deviceID + "|proc:" + strings.ToLower(procName)
		case instID != "":
			key = deviceID + "|inst:" + instID
		default:
			key = deviceID + "|pid:" + strconv.FormatUint(uint64(pid), 10)
		}

		out = append(out, Session{
			Key:         key,
			DeviceID:    deviceID,
			PID:         pid,
			ProcessName: procName,
			DisplayName: dispName,
			ExePath:     exePath,
			Volume:      volPct,
			Muted:       muted,
			Peak:        peak,
			Active:      state == audioSessionStateActive,
			IsSystem:    isSystem,
		})

		comRelease(ctrl2)
		comRelease(ctrl)
	}
	return out
}

func (e *WindowsEngine) getDevicePtrLocked(deviceID string) (uintptr, error) {
	if deviceID == "" {
		var dev uintptr
		hr := comCall(e.enumerator, 4, eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
		if hresultFailed(hr) || dev == 0 {
			return 0, hresultErr("GetDefaultAudioEndpoint", hr)
		}
		return dev, nil
	}
	idPtr, err := windows.UTF16PtrFromString(deviceID)
	if err != nil {
		return 0, err
	}
	var dev uintptr
	hr := comCall(e.enumerator, 5, uintptr(unsafe.Pointer(idPtr)), uintptr(unsafe.Pointer(&dev)))
	if hresultFailed(hr) || dev == 0 {
		return 0, hresultErr("GetDevice", hr)
	}
	return dev, nil
}

func (e *WindowsEngine) SetDeviceVolume(deviceID string, pct int) error {
	pct = ClampVolume(pct)
	return e.do(func() error {
		dev, err := e.getDevicePtrLocked(deviceID)
		if err != nil {
			return err
		}
		defer comRelease(dev)

		var epVol uintptr
		hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&epVol)))
		if hresultFailed(hr) || epVol == 0 {
			return hresultErr("Activate(IAudioEndpointVolume)", hr)
		}
		defer comRelease(epVol)

		hr = comCallFloat32Ptr(epVol, 7, PctToScalar(pct), 0)
		if hresultFailed(hr) {
			return hresultErr("SetMasterVolumeLevelScalar", hr)
		}
		return nil
	})
}

func (e *WindowsEngine) SetDeviceMute(deviceID string, muted bool) error {
	return e.do(func() error {
		dev, err := e.getDevicePtrLocked(deviceID)
		if err != nil {
			return err
		}
		defer comRelease(dev)

		var epVol uintptr
		hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&epVol)))
		if hresultFailed(hr) || epVol == 0 {
			return hresultErr("Activate(IAudioEndpointVolume)", hr)
		}
		defer comRelease(epVol)

		var bMute uintptr
		if muted {
			bMute = 1
		}
		hr = comCall(epVol, 14, bMute, 0)
		if hresultFailed(hr) {
			return hresultErr("SetMute", hr)
		}
		return nil
	})
}

func (e *WindowsEngine) SetDefaultDevice(deviceID string) error {
	if deviceID == "" {
		return fmt.Errorf("device ID cannot be empty")
	}
	return e.do(func() error {
		if e.policyConfig == 0 {
			hr, _, _ := procCoCreateInstance.Call(
				uintptr(unsafe.Pointer(&clsidPolicyConfigClient)),
				0,
				clsctxAll,
				uintptr(unsafe.Pointer(&iidIPolicyConfig)),
				uintptr(unsafe.Pointer(&e.policyConfig)),
			)
			if hresultFailed(hr) || e.policyConfig == 0 {
				return hresultErr("CoCreateInstance(IPolicyConfig)", hr)
			}
		}
		idPtr, err := windows.UTF16PtrFromString(deviceID)
		if err != nil {
			return err
		}
		for _, role := range []uintptr{eConsole, eMultimedia, eCommunications} {
			hr := comCall(e.policyConfig, 13, uintptr(unsafe.Pointer(idPtr)), role)
			if hresultFailed(hr) {
				return hresultErr("IPolicyConfig.SetDefaultEndpoint", hr)
			}
		}
		return nil
	})
}

func (e *WindowsEngine) SetSessionVolume(sessionKey string, pct int) error {
	pct = ClampVolume(pct)
	return e.updateMatchingSessions(sessionKey, func(simpleVol uintptr) error {
		hr := comCallFloat32Ptr(simpleVol, 3, PctToScalar(pct), 0)
		if hresultFailed(hr) {
			return hresultErr("ISimpleAudioVolume.SetMasterVolume", hr)
		}
		return nil
	})
}

func (e *WindowsEngine) SetSessionMute(sessionKey string, muted bool) error {
	var bMute uintptr
	if muted {
		bMute = 1
	}
	return e.updateMatchingSessions(sessionKey, func(simpleVol uintptr) error {
		hr := comCall(simpleVol, 5, bMute, 0)
		if hresultFailed(hr) {
			return hresultErr("ISimpleAudioVolume.SetMute", hr)
		}
		return nil
	})
}

func (e *WindowsEngine) updateMatchingSessions(sessionKey string, fn func(simpleVol uintptr) error) error {
	return e.do(func() error {
		deviceID, tag, ok := strings.Cut(sessionKey, "|")
		if !ok {
			return fmt.Errorf("invalid session key %q", sessionKey)
		}
		dev, err := e.getDevicePtrLocked(deviceID)
		if err != nil {
			return err
		}
		defer comRelease(dev)

		var mgr2 uintptr
		hr := comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), clsctxInprocServer, 0, uintptr(unsafe.Pointer(&mgr2)))
		if hresultFailed(hr) || mgr2 == 0 {
			return hresultErr("Activate(IAudioSessionManager2)", hr)
		}
		defer comRelease(mgr2)

		var enum uintptr
		if hr := comCall(mgr2, 5, uintptr(unsafe.Pointer(&enum))); hresultFailed(hr) || enum == 0 {
			return hresultErr("GetSessionEnumerator", hr)
		}
		defer comRelease(enum)

		var count int32
		if hr := comCall(enum, 3, uintptr(unsafe.Pointer(&count))); hresultFailed(hr) {
			return hresultErr("GetCount", hr)
		}

		updated := 0
		var lastErr error
		for i := int32(0); i < count; i++ {
			var ctrl uintptr
			if hr := comCall(enum, 4, uintptr(i), uintptr(unsafe.Pointer(&ctrl))); hresultFailed(hr) || ctrl == 0 {
				continue
			}
			ctrl2 := comQueryInterface(ctrl, &iidIAudioSessionControl2)
			if ctrl2 != 0 {
				var matched bool
				switch {
				case tag == "sys":
					matched = comCall(ctrl2, 15) == 0
				case strings.HasPrefix(tag, "proc:"):
					want := strings.TrimPrefix(tag, "proc:")
					var pid uint32
					_ = comCall(ctrl2, 14, uintptr(unsafe.Pointer(&pid)))
					_, procName := queryProcessInfo(pid)
					matched = strings.EqualFold(procName, want)
				case strings.HasPrefix(tag, "inst:"):
					want := strings.TrimPrefix(tag, "inst:")
					var instPtr uintptr
					_ = comCall(ctrl2, 13, uintptr(unsafe.Pointer(&instPtr)))
					matched = coTaskMemString(instPtr) == want
				case strings.HasPrefix(tag, "pid:"):
					want := strings.TrimPrefix(tag, "pid:")
					var pid uint32
					_ = comCall(ctrl2, 14, uintptr(unsafe.Pointer(&pid)))
					matched = strconv.FormatUint(uint64(pid), 10) == want
				}
				if matched {
					simpleVol := comQueryInterface(ctrl, &iidISimpleAudioVolume)
					if simpleVol != 0 {
						if err := fn(simpleVol); err != nil {
							lastErr = err
						} else {
							updated++
						}
						comRelease(simpleVol)
					}
				}
				comRelease(ctrl2)
			}
			comRelease(ctrl)
		}
		if updated == 0 && lastErr != nil {
			return lastErr
		}
		return nil
	})
}

func (e *WindowsEngine) SetAppDevice(pid uint32, deviceID string) error {
	if pid == 0 {
		return fmt.Errorf("invalid PID 0")
	}
	return e.do(func() error {
		factory, err := e.ensureAudioPolicyConfigLocked()
		if err != nil {
			return err
		}
		var hstr uintptr
		if strings.TrimSpace(deviceID) != "" {
			packed := mmDevAPIToken + deviceID + devInterfaceAudioRender
			hstr, err = createHString(packed)
			if err != nil {
				return err
			}
			defer deleteHString(hstr)
		}
		for _, role := range []uintptr{eMultimedia, eConsole} {
			// IAudioPolicyConfigFactory::SetPersistedDefaultAudioEndpoint is slot 25
			// (IUnknown:3 + IInspectable:3 + 19 preceding methods = 25).
			hr := comCall(factory, 25, uintptr(pid), eRender, role, hstr)
			if hresultFailed(hr) {
				return hresultErr("SetPersistedDefaultAudioEndpoint", hr)
			}
		}
		return nil
	})
}

func (e *WindowsEngine) ensureAudioPolicyConfigLocked() (uintptr, error) {
	if e.audioPolicyConfig != 0 {
		return e.audioPolicyConfig, nil
	}
	if err := modCombase.Load(); err != nil {
		return 0, err
	}
	classHStr, err := createHString("Windows.Media.Internal.AudioPolicyConfig")
	if err != nil {
		return 0, err
	}
	defer deleteHString(classHStr)

	for _, iid := range []*windows.GUID{&iidAudioPolicyConfig21H2, &iidAudioPolicyConfigDownlevel} {
		var factory uintptr
		hr, _, _ := procRoGetActivationFactory.Call(
			classHStr,
			uintptr(unsafe.Pointer(iid)),
			uintptr(unsafe.Pointer(&factory)),
		)
		if !hresultFailed(hr) && factory != 0 {
			e.audioPolicyConfig = factory
			return factory, nil
		}
	}
	return 0, fmt.Errorf("无法激活 Windows.Media.Internal.AudioPolicyConfig (需要 Windows 10 1803+)")
}

func (e *WindowsEngine) GetForegroundAppPID() uint32 {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0
	}
	_, proc := queryProcessInfo(pid)
	if strings.EqualFold(proc, "ApplicationFrameHost.exe") {
		childPID := findUWPChildPID(hwnd, pid)
		if childPID != 0 {
			return childPID
		}
	}
	return pid
}

type uwpChildSearch struct {
	hostPID uint32
	found   uint32
}

var enumChildCallback = syscall.NewCallback(func(child uintptr, lParam uintptr) uintptr {
	ctx := (*uwpChildSearch)(nativePtr(lParam))
	var cpid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(child, uintptr(unsafe.Pointer(&cpid)))
	if cpid != 0 && cpid != ctx.hostPID {
		ctx.found = cpid
		return 0 // stop enumeration
	}
	return 1
})

func findUWPChildPID(parentHwnd uintptr, hostPID uint32) uint32 {
	ctx := uwpChildSearch{hostPID: hostPID}
	_, _, _ = procEnumChildWindows.Call(parentHwnd, enumChildCallback, uintptr(unsafe.Pointer(&ctx)))
	return ctx.found
}

func queryProcessInfo(pid uint32) (exePath, procName string) {
	if pid == 0 {
		return "", ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)

	var buf [1024]uint16
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 || size == 0 {
		return "", ""
	}
	exePath = windows.UTF16ToString(buf[:size])
	procName = filepath.Base(exePath)
	return exePath, procName
}
