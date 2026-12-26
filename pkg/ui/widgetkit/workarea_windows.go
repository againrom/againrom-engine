package widgetkit

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	defaultToPrimary = 1
	smCyCaption      = 4
	smCxSizeFrame    = 32
	smCySizeFrame    = 33
	smCxPaddedBorder = 92
)

var (
	workUser          = windows.NewLazySystemDLL("user32.dll")
	procWindowMonitor = workUser.NewProc("MonitorFromWindow")
	procMonitorInfo   = workUser.NewProc("GetMonitorInfoW")
	procWindowDpi     = workUser.NewProc("GetDpiForWindow")
	procMetricsForDpi = workUser.NewProc("GetSystemMetricsForDpi")
	procMetrics       = workUser.NewProc("GetSystemMetrics")
	procSystemDpi     = workUser.NewProc("GetDpiForSystem")
)

type winRect struct{ Left, Top, Right, Bottom int32 }

func metric(index, dpi uintptr) int {
	if procMetricsForDpi.Find() == nil {
		r, _, _ := procMetricsForDpi.Call(index, dpi)
		return int(int32(r))
	}
	r, _, _ := procMetrics.Call(index)
	return int(int32(r))
}

// platformDesktop is the current monitor's work area (the screen less the
// taskbar) and the title bar and sizing border of a resizable window, in
// device-independent pixels.
func platformDesktop() Desktop {
	window := windows.GetForegroundWindow()
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(window, &pid); err != nil || pid != windows.GetCurrentProcessId() {
		window = 0
	}
	monitor, _, _ := procWindowMonitor.Call(uintptr(window), defaultToPrimary)
	var info struct {
		size         uint32
		screen, work winRect
		flags        uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := procMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return Desktop{}
	}
	var dpi uintptr
	if window != 0 && procWindowDpi.Find() == nil {
		dpi, _, _ = procWindowDpi.Call(uintptr(window))
	}
	if dpi == 0 && procSystemDpi.Find() == nil {
		dpi, _, _ = procSystemDpi.Call()
	}
	if dpi == 0 {
		dpi = 96
	}
	pad := metric(smCxPaddedBorder, dpi)
	frameW := 2 * (metric(smCxSizeFrame, dpi) + pad)
	frameH := metric(smCyCaption, dpi) + 2*(metric(smCySizeFrame, dpi)+pad)
	r := info.work
	return desktopOf(int(r.Left-info.screen.Left), int(r.Top-info.screen.Top), int(r.Right-r.Left), int(r.Bottom-r.Top), frameW, frameH, float64(dpi)/96)
}
