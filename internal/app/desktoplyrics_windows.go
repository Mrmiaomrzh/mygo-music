//go:build windows

package app

import (
	"log"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

func stripDesktopLyricsFrame(win *mygo.Window) {
	if win == nil || win.NativeHandle() == 0 {
		return
	}
	hwnd := windows.HWND(win.NativeHandle())
	disabled := int32(1)
	if err := windows.DwmSetWindowAttribute(hwnd, windows.DWMWA_NCRENDERING_POLICY, unsafe.Pointer(&disabled), uint32(unsafe.Sizeof(disabled))); err != nil {
		log.Printf("desktop lyrics: disable the window frame: %v", err)
	}
	square := int32(1)
	_ = windows.DwmSetWindowAttribute(hwnd, windows.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&square), uint32(unsafe.Sizeof(square)))
}
