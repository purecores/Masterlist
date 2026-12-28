//go:build windows

package main

import "syscall"

var (
	modKernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess       = modKernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSiz = modKernel32.NewProc("SetProcessWorkingSetSize")
)

// osTrimWorkingSet asks the Windows Memory Manager to trim untouched cold startup/DLL pages
// from the process working set (standard documented Win32 SetProcessWorkingSetSize(-1, -1)).
func osTrimWorkingSet() {
	h, _, _ := procGetCurrentProcess.Call()
	if h == 0 {
		return
	}
	neg1 := ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetSiz.Call(h, neg1, neg1)
}
