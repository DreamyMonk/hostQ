//go:build linux

package main

import (
	"log"
	"runtime"
	"runtime/debug"
	"syscall"
)

// gently runs heavy work, such as a backup or a malware scan, at the lowest
// priority for processor and disk, so that visitors of the websites go first.
// Programs that fn starts inherit it. Only one thread changes, and it is thrown
// away afterwards.
func gently(fn func()) {
	failed := make(chan interface{}, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with this goroutine
		defer func() {
			p := recover()
			if p != nil {
				log.Printf("background work: panic: %v\n%s", p, debug.Stack())
			}
			failed <- p
		}()
		tid := syscall.Gettid()
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, tid, 19)
		// Class 2 (best effort), level 7 (last). The idle class could wait for ever.
		_, _, _ = syscall.RawSyscall(syscall.SYS_IOPRIO_SET, 1, uintptr(tid), 2<<13|7)
		fn()
	}()
	if p := <-failed; p != nil {
		panic(p) // the caller's own handling decides what happens
	}
}
