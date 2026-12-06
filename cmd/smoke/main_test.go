package main

import "testing"

func TestGreeting(t *testing.T) {
	got := Greeting("linux", "arm64", "lima-detonate")
	want := "detonate smoke ok: linux/arm64 on lima-detonate"
	if got != want {
		t.Fatalf("Greeting() = %q, want %q", got, want)
	}
}
