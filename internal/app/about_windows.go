//go:build windows

package app

import (
	"encoding/binary"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	// TaskDialogIndirect exists only in version 6 of the common controls,
	// which Windows loads when the executable's manifest asks for it.
	procTaskDialogIndirect  = windows.NewLazyDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procLoadImage           = user32.NewProc("LoadImageW")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")

	aboutCallback = windows.NewCallback(onAboutEvent)
)

// taskDialogConfigSize is the size of TASKDIALOGCONFIG on 64-bit Windows. The
// structure is packed to 1 byte, so a Go struct cannot describe it.
const taskDialogConfigSize = 160

func showAbout(content aboutContent) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !showAboutTaskDialog(content) {
		title, _ := windows.UTF16PtrFromString(content.title)
		message, _ := windows.UTF16PtrFromString(content.plain())
		windows.MessageBox(0, message, title, windows.MB_OK|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND)
	}
}

func showAboutTaskDialog(content aboutContent) bool {
	const (
		enableHyperlinks  = 0x1
		useIconHandle     = 0x2
		allowCancellation = 0x8
		sizeToContent     = 0x01000000
		closeButton       = 0x20
	)
	if unsafe.Sizeof(uintptr(0)) != 8 || procTaskDialogIndirect.Find() != nil {
		return false
	}

	// The config holds addresses the garbage collector cannot see.
	var pinner runtime.Pinner
	defer pinner.Unpin()
	config := make([]byte, taskDialogConfigSize)
	setUint32 := func(offset int, value uint32) { binary.LittleEndian.PutUint32(config[offset:], value) }
	setHandle := func(offset int, value uintptr) { binary.LittleEndian.PutUint64(config[offset:], uint64(value)) }
	setString := func(offset int, value string) {
		pointer, err := windows.UTF16PtrFromString(value)
		if err != nil {
			return
		}
		pinner.Pin(pointer)
		setHandle(offset, uintptr(unsafe.Pointer(pointer)))
	}

	flags := uint32(enableHyperlinks | allowCancellation | sizeToContent)
	if icon := loadAppIcon(); icon != 0 {
		flags |= useIconHandle
		setHandle(36, icon) // hMainIcon
	}
	setUint32(0, taskDialogConfigSize) // cbSize
	setUint32(20, flags)               // dwFlags
	setUint32(24, closeButton)         // dwCommonButtons
	setString(28, content.title)       // pszWindowTitle
	setString(44, content.heading)     // pszMainInstruction
	setString(52, content.linked())    // pszContent
	setHandle(140, aboutCallback)      // pfCallback

	result, _, _ := procTaskDialogIndirect.Call(uintptr(unsafe.Pointer(&config[0])), 0, 0, 0)
	return result == 0
}

// loadAppIcon loads the icon that go-winres embeds as resource 1.
func loadAppIcon() uintptr {
	const (
		imageIcon = 1
		shared    = 0x8000
		iconWidth = 11
		appIconID = 1
	)
	var module windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &module); err != nil {
		return 0
	}
	size, _, _ := procGetSystemMetrics.Call(iconWidth)
	icon, _, _ := procLoadImage.Call(uintptr(module), appIconID, imageIcon, size, size, shared)
	return icon
}

func onAboutEvent(window, event, _, data, _ uintptr) uintptr {
	const (
		created          = 0
		hyperlinkClicked = 3
	)
	switch uint32(event) {
	case created:
		procSetForegroundWindow.Call(window)
	case hyperlinkClicked:
		url := windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&data)))
		if strings.HasPrefix(url, "https://") {
			openURL(url)
		}
	}
	return 0
}

func openURL(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return
	}
	_ = windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}
