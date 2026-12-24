package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// holdWindow keeps a window that Windows opened only for Tapal, after a double-click, so its last message can be read.
func holdWindow() {
	var ids [2]uint32
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	if n == 1 { // in PowerShell or as a service, there is another program in the window
		fmt.Print("\nPress Enter to close this window.")
		fmt.Scanln()
	}
}
