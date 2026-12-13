package app

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Playback restores normal memory priority when its launcher gave it less.
func TestPlaybackMemoryPriority(t *testing.T) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	get := kernel.NewProc("GetProcessInformation")
	set := kernel.NewProc("SetProcessInformation")
	process := uintptr(windows.CurrentProcess())
	read := func() uint32 {
		var p uint32
		if ok, _, err := get.Call(process, 0, uintptr(unsafe.Pointer(&p)), unsafe.Sizeof(p)); ok == 0 {
			t.Fatal(err)
		}
		return p
	}
	write := func(p uint32) {
		if ok, _, err := set.Call(process, 0, uintptr(unsafe.Pointer(&p)), unsafe.Sizeof(p)); ok == 0 {
			t.Fatal(err)
		}
	}
	original := read()
	defer write(original)
	write(3)
	setPlaybackMemoryPriority()
	if got := read(); got != 5 {
		t.Fatalf("memory priority = %d, want 5", got)
	}
}
