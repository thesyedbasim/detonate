//go:build !linux

package main

import "time"

var start = time.Now()

// monotonic: the sinkhole only runs on Linux; this keeps other builds working.
func monotonic() uint64 { return uint64(time.Since(start)) }
