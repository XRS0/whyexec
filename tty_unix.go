//go:build darwin || linux

package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Query the terminal driver. ModeCharDevice alone also accepts /dev/null.
func isTTY(file *os.File) bool {
	var size [4]uint16 // struct winsize
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(file)
	return errno == 0
}
