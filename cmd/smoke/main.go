// Command smoke is the M0 smoke test: it proves the repo builds and runs
// inside the Linux VM. It prints where it is running and exits.
package main

import (
	"fmt"
	"os"
	"runtime"
)

func main() {
	host, _ := os.Hostname()
	fmt.Println(Greeting(runtime.GOOS, runtime.GOARCH, host))
}

// Greeting builds the smoke-test line. Kept separate so CI has something to test.
func Greeting(goos, goarch, host string) string {
	return fmt.Sprintf("detonate smoke ok: %s/%s on %s", goos, goarch, host)
}
