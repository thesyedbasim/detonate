package main

import (
	"syscall"
	"unsafe"
)

// monotonic returns CLOCK_MONOTONIC in nanoseconds, the same clock bpftrace's
// nsecs reads, so sinkhole records and eBPF events can be ordered together.
func monotonic() uint64 {
	var ts syscall.Timespec
	const clockMonotonic = 1
	syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockMonotonic, uintptr(unsafe.Pointer(&ts)), 0)
	return uint64(ts.Nano())
}
