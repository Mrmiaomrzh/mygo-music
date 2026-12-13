package app

import (
	"log"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Keep playback pages at the normal Windows memory priority when the system
// is under pressure, instead of inheriting a lower priority from the launcher.
func setPlaybackMemoryPriority() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	get := kernel.NewProc("GetProcessInformation")
	set := kernel.NewProc("SetProcessInformation")
	process := windows.CurrentProcess()
	var priority uint32
	const processMemoryPriority = 0
	const normalMemoryPriority = 5
	if ok, _, err := get.Call(uintptr(process), processMemoryPriority, uintptr(unsafe.Pointer(&priority)), unsafe.Sizeof(priority)); ok == 0 {
		log.Printf("read process memory priority: %v", err)
		return
	}
	if priority >= normalMemoryPriority {
		return
	}
	priority = normalMemoryPriority
	if ok, _, err := set.Call(uintptr(process), processMemoryPriority, uintptr(unsafe.Pointer(&priority)), unsafe.Sizeof(priority)); ok == 0 {
		log.Printf("set process memory priority: %v", err)
	}
}
