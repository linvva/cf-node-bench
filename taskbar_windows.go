package main

import (
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// ITaskbarList3 layout through SetProgressState. Wails exposes the taskbar
// class and interface IDs, but its wrapper only exposes the overlay icon.
type taskbarList struct {
	vtable *taskbarListVTable
}

type taskbarListVTable struct {
	queryInterface, addRef, release                          uintptr
	init, addTab, deleteTab, activateTab, setActiveAlt       uintptr
	markFullscreenWindow, setProgressValue, setProgressState uintptr
}

func newTaskbarProgress(window *application.WebviewWindow) func(taskbarProgress) {
	var last taskbarProgress
	var updatedAt time.Time
	return func(progress taskbarProgress) {
		application.InvokeAsync(func() {
			hwnd := window.NativeWindow()
			if hwnd == nil {
				return
			}
			if progress == last && (progress.state == taskbarHidden || time.Since(updatedAt) < 2*time.Second) {
				return
			}
			if setTaskbarProgress(uintptr(hwnd), progress) {
				last, updatedAt = progress, time.Now()
			}
		})
	}
}

func setTaskbarProgress(hwnd uintptr, progress taskbarProgress) bool {
	const apartmentThreaded = 2
	if int32(w32.CoInitializeEx(apartmentThreaded)) < 0 {
		return false
	}
	defer w32.CoUninitialize()

	var taskbar *taskbarList
	if int32(w32.CoCreateInstance(&w32.CLSID_TaskbarList, w32.CLSCTX_INPROC_SERVER,
		&w32.IID_ITaskbarList3, uintptr(unsafe.Pointer(&taskbar)))) < 0 {
		return false
	}
	this := uintptr(unsafe.Pointer(taskbar))
	defer syscall.SyscallN(taskbar.vtable.release, this)
	if result, _, _ := syscall.SyscallN(taskbar.vtable.init, this); int32(result) < 0 {
		return false
	}
	if result, _, _ := syscall.SyscallN(taskbar.vtable.setProgressState, this, hwnd, uintptr(progress.state)); int32(result) < 0 {
		return false
	}
	if progress.state == taskbarNormal {
		// The project's Windows targets are amd64 and arm64, where each
		// 64-bit value occupies a single syscall argument.
		result, _, _ := syscall.SyscallN(taskbar.vtable.setProgressValue, this, hwnd, uintptr(progress.percent), 100)
		return int32(result) >= 0
	}
	return true
}
