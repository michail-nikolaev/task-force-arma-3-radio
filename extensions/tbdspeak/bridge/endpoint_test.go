package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"tbdspeak/arma/extlink"
)

func TestParseEndpoint(t *testing.T) {
	good := []struct {
		argv []string
		want endpoint
	}{
		{[]string{`"127.0.0.1"`, "9877"}, endpoint{"127.0.0.1", 9877}}, // as Arma sends it
		{[]string{"127.0.0.1", `"9877"`}, endpoint{"127.0.0.1", 9877}},
		{[]string{`" my-pc.lan "`, "1"}, endpoint{"my-pc.lan", 1}},
		{[]string{`"::1"`, "65535"}, endpoint{"::1", 65535}},
		{[]string{`"[::1]"`, "65535"}, endpoint{"::1", 65535}},
	}
	for _, c := range good {
		if got, err := parseEndpoint(c.argv); err != nil || got != c.want {
			t.Errorf("parseEndpoint(%q) = %+v, %v; want %+v", c.argv, got, err, c.want)
		}
	}
	for _, argv := range [][]string{
		nil, {`"127.0.0.1"`}, {`"127.0.0.1"`, "1", "2"},
		{`""`, "9877"}, {`"  "`, "9877"}, {`"a/b"`, "9877"}, {`"user@host"`, "9877"}, {`"a""b"`, "9877"},
		{`"127.0.0.1"`, "0"}, {`"127.0.0.1"`, "65536"}, {`"127.0.0.1"`, "-1"},
		{`"127.0.0.1"`, "98.5"}, {`"127.0.0.1"`, "1e+006"}, {`"127.0.0.1"`, ""},
	} {
		if got, err := parseEndpoint(argv); err == nil {
			t.Errorf("parseEndpoint(%q) = %+v, want an error", argv, got)
		}
	}
}

// setEndpoint is the DLL's own: the client never sees it. It also starts the
// link, so that it is up before the mission's first call.
func TestSetEndpointConnectsAndIsNotForwarded(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := newLink()
	reply, code := l.transactArgs("setEndpoint", endpointArgs(f.port()))
	if reply != "OK" || code != 0 {
		t.Fatalf("setEndpoint = %q, %d", reply, code)
	}
	f.expect(extlink.TypeHello)
	waitUp(t, l)
	f.none(extlink.TypeArgs, 100*time.Millisecond)
}

// A refused endpoint says why and leaves the connection alone.
func TestRefusedEndpointKeepsTheLink(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	reply, code := l.transactArgs("setEndpoint", []string{`"127.0.0.1"`, "0"})
	if !strings.HasPrefix(reply, "ERR ") || code != 1 {
		t.Fatalf("setEndpoint with port 0 = %q, %d", reply, code)
	}
	if !isUp(l) {
		t.Fatal("a refused endpoint dropped the link")
	}
}

// The addon repeats the endpoint at every mission start.
func TestSameEndpointKeepsTheLink(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	l.transactArgs("setEndpoint", endpointArgs(f.port()))
	if !isUp(l) {
		t.Fatal("setting the same endpoint dropped the link")
	}
	f.none(extlink.TypeHello, 400*time.Millisecond)
}

// A new endpoint replaces a live connection, and the calls follow it.
func TestNewEndpointMovesTheLink(t *testing.T) {
	a, b := newFakeClient(t, extlink.Options{}), newFakeClient(t, extlink.Options{})
	l := startedLink(t, a)
	l.transactArgs("setEndpoint", endpointArgs(b.port()))
	b.expect(extlink.TypeHello)
	waitUp(t, l)
	l.transact("DFRAME~")
	b.expect(extlink.TypeAsync)
	a.none(extlink.TypeHello, 400*time.Millisecond)
}

// A new endpoint does not wait out the backoff earned by the old one.
func TestNewEndpointCutsTheBackoffShort(t *testing.T) {
	l := newLink()
	l.setEndpoint(local(1)) // refuses
	time.Sleep(2500 * time.Millisecond)
	f := newFakeClient(t, extlink.Options{})
	start := time.Now()
	l.setEndpoint(local(f.port()))
	f.expect(extlink.TypeHello)
	if el := time.Since(start); el > 500*time.Millisecond {
		t.Fatalf("dialled the new endpoint after %v", el)
	}
}

// endpointArgs is what Arma passes for [address, port].
func endpointArgs(port int) []string {
	return []string{`"` + defaultHost + `"`, strconv.Itoa(port)}
}
