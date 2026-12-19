package main

// The parts of the export layer that are plain Go, kept out of main.go so
// they can be tested: a test file cannot import "C".

import (
	"runtime/debug"
	"sync/atomic"
	"unicode/utf8"
)

// maxArgs is the most arguments RVExtensionArgs will read. Arma passes at
// most 2048; a count beyond this is not Arma's, and the array it claims to
// describe is not read.
const maxArgs = 4096

// nPanics counts recovered panics, for the log.
var nPanics atomic.Int64

// logPanic records a recovered panic: the first in full, with its stack, and
// then one line in every hundred, so a fault that repeats on every call does
// not fill the disk.
func logPanic(where string, r any) {
	n := nPanics.Add(1)
	if n == 1 {
		logf("internal fault in %s: %v\n%s", where, r, debug.Stack())
		return
	}
	if n%100 == 0 {
		logf("internal fault in %s: %v (%d so far)", where, r, n)
	}
}

// guard runs one call from Arma and returns its reply, or the fallback when
// the call panicked.
//
// A Go panic that leaves an exported function does not unwind into Arma: the
// Go runtime prints to a console the game does not have and exits the
// process. The player sees the game vanish with no crash report. Nothing in
// this DLL is known to panic, and this is here for the day something does:
// the call that hit it gets the answer it would have had with no client
// running, and the fault is in the log.
//
// It catches panics, which is everything a bug in this package's own code
// raises. The runtime's fatal errors (out of memory, a corrupted heap, two
// goroutines writing one map) are not panics and nothing can catch them.
func guard(where string, fallback func() string, call func() string) (reply string) {
	defer func() {
		if r := recover(); r != nil {
			logPanic(where, r)
			reply = fallback()
		}
	}()
	return call()
}

// writeOutputBytes copies s (truncated to fit) plus a NUL terminator into
// the buffer Arma provides for the reply. An empty buffer is left alone.
//
// Truncation stops on a rune boundary: replies are ASCII in practice, but
// TS_INFO CHANNEL returns a server-supplied channel name, and cutting that
// mid-rune would hand Arma an invalid UTF-8 sequence.
func writeOutputBytes(buf []byte, s string) {
	if len(buf) == 0 {
		return
	}
	if max := len(buf) - 1; len(s) > max {
		for max > 0 && !utf8.RuneStart(s[max]) {
			max--
		}
		s = s[:max]
	}
	n := copy(buf, s)
	buf[n] = 0
}
