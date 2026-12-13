package app

import (
	"log"

	"golang.org/x/sys/windows"
)

// Windows's process priority classes, normal and the high one the app asks for.
const (
	normalPriorityClass = 0x00000020
	highPriorityClass   = 0x00000080
)

var (
	setPriorityClass = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetPriorityClass")
	getPriorityClass = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPriorityClass")
)

// setApplicationPriority runs the app at high priority, ahead of most other
// work, or back at the normal class.
func setApplicationPriority(high bool) {
	class := uintptr(normalPriorityClass)
	if high {
		class = highPriorityClass
	}
	if ok, _, err := setPriorityClass.Call(uintptr(windows.CurrentProcess()), class); ok == 0 {
		log.Printf("set process priority: %v", err)
	}
}

// processPriorityClass is the class Windows runs the app at.
func processPriorityClass() uint32 {
	class, _, _ := getPriorityClass.Call(uintptr(windows.CurrentProcess()))
	return uint32(class)
}
