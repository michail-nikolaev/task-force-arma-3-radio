package main

import (
	"bytes"
	"testing"
	"time"

	"tbdspeak/arma/extlink"
)

// The reply is copied into Arma's buffer whole when it fits, cut on a rune
// boundary when it does not, and always NUL-terminated; a buffer with no room
// is left alone.
func TestReplyFitsTheBufferArmaGives(t *testing.T) {
	cases := []struct {
		size  int
		reply string
		want  string
	}{
		{16, "PONG", "PONG"},
		{5, "PONG", "PONG"},
		{4, "PONG", "PON"},
		{1, "PONG", ""},
		{3, "aé!", "a"}, // é is two bytes and only one would fit after the a
		{4, "aé!", "aé"},
		{5, "aé!", "aé!"},
		{3, "€uro", ""}, // € is three bytes and only two fit
	}
	for _, c := range cases {
		buf := bytes.Repeat([]byte{0xFF}, c.size+2) // two guard bytes past the end
		writeOutputBytes(buf[:c.size], c.reply)
		if got := string(buf[:len(c.want)]); got != c.want || buf[len(c.want)] != 0 {
			t.Errorf("size %d, reply %q: buffer holds %q, want %q then NUL", c.size, c.reply, buf[:c.size], c.want)
		}
		if buf[c.size] != 0xFF || buf[c.size+1] != 0xFF {
			t.Errorf("size %d, reply %q: wrote past the end of the buffer", c.size, c.reply)
		}
	}
	writeOutputBytes(nil, "PONG") // no buffer: nothing to do, and no fault
	writeOutputBytes([]byte{}, "PONG")
}

// A fault inside a call does not take the game down with it: the call gets
// the fallback reply and the next one works. The inverse of TFR-13.
func TestPanicInACallReturnsTheFallback(t *testing.T) {
	fallback := func() string { return "FALLBACK" }
	if got := guard("test", fallback, func() string { panic("boom") }); got != "FALLBACK" {
		t.Fatalf("a call that panicked returned %q, want the fallback", got)
	}
	if got := guard("test", fallback, func() string {
		return string(rune(at([]int{1, 2, 3}, 7))) // a runtime panic, not one raised by hand
	}); got != "FALLBACK" {
		t.Fatalf("a call that hit a runtime panic returned %q, want the fallback", got)
	}
	if got := guard("test", fallback, func() string { return "PONG" }); got != "PONG" {
		t.Fatalf("an ordinary call returned %q", got)
	}
}

// A fault while handling something the client sent ends that connection, not
// the process, and the link is dialled again.
func TestPanicInTheReaderReconnects(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	l.setCallback(func(name, function, data string) int { panic("callback fault") })
	f.latest().send(extlink.TypeCallback, extlink.EncodeCallback(extlink.Callback{Name: "n", Function: "fn", Data: "d"}))
	f.expect(extlink.TypeHello) // dialled again
	l.setCallback(nil)
	waitUp(t, l)
	done := make(chan string, 1)
	go func() { done <- l.transact("TS_INFO\tPING") }()
	f.reply(f.expect(extlink.TypeRequest), "PONG")
	select {
	case got := <-done:
		if got != "PONG" {
			t.Fatalf("after the fault the link answered %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no answer after the link came back")
	}
}

// at indexes a slice where the compiler cannot see the index is out of range.
func at(s []int, i int) int { return s[i] }

// waitUp waits for the link to be connected.
func waitUp(t *testing.T, l *link) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		l.mu.Lock()
		up := l.connected
		l.mu.Unlock()
		if up {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("link never came up")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
