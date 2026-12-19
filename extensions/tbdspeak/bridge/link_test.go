package main

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"tbdspeak/arma/extlink"
)

// fakeClient stands in for the TBDSpeak client: it serves the link's
// WebSocket, answers the hello, and lets a test script the rest.
type fakeClient struct {
	t    *testing.T
	ln   net.Listener
	opts extlink.Options // sent in the hello-ack

	mu    sync.Mutex
	conns []*fakeClientConn
	got   chan extlink.Frame // every frame from every connection, in order

	// hang makes every connection stop reading once it has answered the
	// hello: a client process that hung without closing its socket.
	hang atomic.Bool
	quit chan struct{} // closed when the test ends
}

type fakeClientConn struct {
	c   *websocket.Conn
	seq uint32
	wmu sync.Mutex
}

func (fc *fakeClientConn) send(t extlink.Type, payload []byte) uint32 {
	fc.wmu.Lock()
	defer fc.wmu.Unlock()
	fc.seq++
	b, _ := extlink.Marshal(extlink.Frame{Type: t, Seq: fc.seq, Payload: payload})
	fc.c.Write(context.Background(), websocket.MessageBinary, b)
	return fc.seq
}

// sendRaw sends one message as is: something that is not a frame.
func (fc *fakeClientConn) sendRaw(typ websocket.MessageType, b []byte) {
	fc.wmu.Lock()
	defer fc.wmu.Unlock()
	fc.c.Write(context.Background(), typ, b)
}

func newFakeClient(t *testing.T, opts extlink.Options) *fakeClient {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeClient{t: t, ln: ln, opts: opts, got: make(chan extlink.Frame, 1024), quit: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc(extlink.Path, f.serve)
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() {
		close(f.quit)
		// Close leaves hijacked connections alone, so they go one by one.
		srv.Close()
		f.mu.Lock()
		for _, fc := range f.conns {
			fc.c.CloseNow()
		}
		f.mu.Unlock()
	})
	return f
}

func (f *fakeClient) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeClient) serve(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	c.SetReadLimit(extlink.MaxFrame)
	fc := &fakeClientConn{c: c}
	f.mu.Lock()
	f.conns = append(f.conns, fc)
	f.mu.Unlock()
	for {
		typ, b, err := c.Read(context.Background())
		if err != nil {
			return
		}
		fr, err := extlink.Unmarshal(b)
		if typ != websocket.MessageBinary || err != nil {
			f.t.Errorf("the DLL sent a message that is not a frame: type %v, %d bytes", typ, len(b))
			return
		}
		if fr.Type == extlink.TypeHello {
			fc.send(extlink.TypeHelloAck, extlink.EncodeHelloAck(extlink.HelloAck{
				Proto: 1, ClientVersion: "test", Options: f.opts}))
			if f.hang.Load() {
				f.got <- fr
				<-f.quit
				return
			}
		}
		f.got <- fr
	}
}

// drop closes the latest connection, as a client that went away does.
func (f *fakeClient) drop() { f.latest().c.CloseNow() }

// expect waits for the next frame of a type, discarding others.
func (f *fakeClient) expect(t extlink.Type) extlink.Frame {
	deadline := time.After(3 * time.Second)
	for {
		select {
		case fr := <-f.got:
			if fr.Type == t {
				return fr
			}
		case <-deadline:
			f.t.Fatalf("no %v frame", t)
		}
	}
}

// none asserts that no frame of a type arrives within d.
func (f *fakeClient) none(t extlink.Type, d time.Duration) {
	deadline := time.After(d)
	for {
		select {
		case fr := <-f.got:
			if fr.Type == t {
				f.t.Fatalf("unexpected %v frame", t)
			}
		case <-deadline:
			return
		}
	}
}

// latest is the most recent connection.
func (f *fakeClient) latest() *fakeClientConn {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.conns) == 0 {
		return nil
	}
	return f.conns[len(f.conns)-1]
}

// reply answers a request frame.
func (f *fakeClient) reply(req extlink.Frame, text string) {
	f.latest().send(extlink.TypeReply, extlink.EncodeReply(extlink.Reply{ReqSeq: req.Seq, Text: text}))
}

// local is the endpoint of something listening on this machine.
func local(port int) endpoint { return endpoint{host: defaultHost, port: port} }

// startedLink is a link connected to the fake client.
func startedLink(t *testing.T, f *fakeClient) *link {
	t.Helper()
	l := newLink()
	l.setEndpoint(local(f.port()))
	f.expect(extlink.TypeHello)
	deadline := time.Now().Add(3 * time.Second)
	for {
		l.mu.Lock()
		up := l.connected
		l.mu.Unlock()
		if up {
			return l
		}
		if time.Now().After(deadline) {
			t.Fatal("link never came up")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAsyncIsQueuedAndAnsweredAtOnce(t *testing.T) {
	f := newFakeClient(t, extlink.Options{Canned: map[string]string{"DFRAME": "NEEDCFG"}})
	l := startedLink(t, f)

	start := time.Now()
	if got := l.transact("POS\tMe\t[0,0,0]~"); got != "OK" {
		t.Fatalf("async reply = %q", got)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("an async call blocked")
	}
	if got := l.transact("DFRAME~"); got != "NEEDCFG" {
		t.Fatalf("canned reply = %q, want NEEDCFG", got)
	}
	fr := f.expect(extlink.TypeAsync)
	if s, _ := extlink.DecodeString(fr.Payload); s != "POS\tMe\t[0,0,0]~" {
		t.Fatalf("forwarded %q: the input must reach the client verbatim, '~' included", s)
	}
	fr = f.expect(extlink.TypeAsync)
	if s, _ := extlink.DecodeString(fr.Payload); s != "DFRAME~" {
		t.Fatalf("forwarded %q", s)
	}
	// SetOptions replaces the table.
	f.latest().send(extlink.TypeSetOptions, extlink.EncodeOptions(extlink.Options{Canned: map[string]string{}}))
	deadline := time.Now().Add(2 * time.Second)
	for l.transact("DFRAME~") != "OK" {
		if time.Now().After(deadline) {
			t.Fatal("canned table not cleared by set-options")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSyncRoundTrip(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	var got string
	done := make(chan struct{})
	go func() { got = l.transact("TS_INFO\tPING"); close(done) }()
	req := f.expect(extlink.TypeRequest)
	if s, _ := extlink.DecodeString(req.Payload); s != "TS_INFO\tPING" {
		t.Fatalf("request = %q", s)
	}
	f.reply(req, "PONG")
	<-done
	if got != "PONG" {
		t.Fatalf("reply = %q", got)
	}
	// Args go the same way.
	done = make(chan struct{})
	go func() { got, _ = l.transactArgs("fn", []string{"1", "2"}); close(done) }()
	req = f.expect(extlink.TypeArgs)
	if a, _ := extlink.DecodeArgs(req.Payload); a.Function != "fn" || len(a.Argv) != 2 {
		t.Fatalf("args = %+v", a)
	}
	f.reply(req, "42")
	<-done
	if got != "42" {
		t.Fatalf("args reply = %q", got)
	}
}

func TestSyncTimeoutGivesFallbackAndDropsLateReply(t *testing.T) {
	d := 60 * time.Millisecond
	f := newFakeClient(t, extlink.Options{SyncTimeout: &d})
	l := startedLink(t, f)
	start := time.Now()
	got := l.transact("IS_SPEAKING\tAlpha")
	if got != notConnectedReply {
		t.Fatalf("timed-out reply = %q, want the fallback", got)
	}
	if el := time.Since(start); el < d || el > d+200*time.Millisecond {
		t.Fatalf("timeout took %s, want about %s", el, d)
	}
	req := f.expect(extlink.TypeRequest)
	// The reply arrives late; it must not be handed to the next call.
	f.reply(req, "10")
	done := make(chan string, 1)
	go func() { done <- l.transact("TS_INFO\tPING") }()
	req2 := f.expect(extlink.TypeRequest)
	f.reply(req2, "PONG")
	if got := <-done; got != "PONG" {
		t.Fatalf("second call got %q; a late reply leaked into it", got)
	}
}

func TestDisconnectedAnswersAtOnce(t *testing.T) {
	l := newLink()
	// Never started against anything listening: port 1 refuses.
	l.setEndpoint(local(1))
	start := time.Now()
	if got := l.transact("TS_INFO\tPING"); got != "Not connected to TBDSpeak" {
		t.Fatalf("disconnected sync = %q", got)
	}
	// The reply to a position is what TFAR shows the player.
	if got := l.transact("POS\tx~"); got != "Not connected to TBDSpeak" {
		t.Fatalf("disconnected async = %q", got)
	}
	if got := l.transact(""); got != "" {
		t.Fatalf("empty input = %q", got)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("a disconnected call blocked")
	}
}

func TestReconnectReplaysCache(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	l.transact("SETCFG\tserious_channelName\tX\tSTRING~")
	l.transact("SETCFG\tserious_channelName\tY\tSTRING~") // the last one wins
	l.transact("POS\tMe\t[0,0,0]~")
	f.expect(extlink.TypeAsync)
	f.expect(extlink.TypeAsync)
	f.expect(extlink.TypeAsync)
	// The client goes away and comes back.
	f.drop()
	f.expect(extlink.TypeHello)
	var replayed []string
	for i := 0; i < 2; i++ {
		fr := f.expect(extlink.TypeAsync)
		if fr.Flags&extlink.FlagReplay == 0 {
			t.Fatalf("replayed frame without the replay flag: %+v", fr)
		}
		s, _ := extlink.DecodeString(fr.Payload)
		replayed = append(replayed, s)
	}
	joined := strings.Join(replayed, "|")
	if !strings.Contains(joined, "SETCFG\tserious_channelName\tY") || !strings.Contains(joined, "POS\tMe") ||
		strings.Contains(joined, "\tX\t") {
		t.Fatalf("replayed %q", joined)
	}
	// And live traffic flows again, unflagged.
	l.transact("FREQ\t[]\t[]~")
	fr := f.expect(extlink.TypeAsync)
	if fr.Flags != 0 {
		t.Fatalf("live frame carries flags %x", fr.Flags)
	}
}

func TestNoReplayWhenClientDeclines(t *testing.T) {
	off := false
	f := newFakeClient(t, extlink.Options{Replay: &off})
	l := startedLink(t, f)
	l.transact("SETCFG\tk\tv\tSTRING~")
	f.expect(extlink.TypeAsync)
	f.drop()
	f.expect(extlink.TypeHello)
	f.none(extlink.TypeAsync, 300*time.Millisecond)
}

func TestConnectionLossFailsPendingCalls(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	done := make(chan string, 1)
	go func() { done <- l.transact("TS_INFO\tPING") }()
	f.expect(extlink.TypeRequest)
	f.drop()
	select {
	case got := <-done:
		if got != notConnectedReply {
			t.Fatalf("pending call after loss = %q, want the fallback", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending call not released when the connection dropped")
	}
	// The canned table is back to defaults until the next hello-ack.
	l.mu.Lock()
	n := len(l.canned)
	l.mu.Unlock()
	if n != 0 {
		t.Fatalf("canned table survived the drop: %d entries", n)
	}
}

func TestQueueDropsOldestWhenFull(t *testing.T) {
	// A link with nothing draining its queue, so the queue can actually fill:
	// on a live connection the writer empties it faster than a test can fill
	// it, and TCP buffering would hide a stalled far side anyway.
	l := newLink()
	q := make(chan outFrame, 4)
	l.mu.Lock()
	l.queue = q
	l.mu.Unlock()
	for i := range 4 {
		q <- outFrame{typ: extlink.TypeAsync, seq: uint32(i)}
	}
	l.enqueue(outFrame{typ: extlink.TypeAsync, seq: 99})
	if l.nDropped.Load() != 1 {
		t.Fatalf("dropped = %d, want 1", l.nDropped.Load())
	}
	// The oldest went, the newest is in.
	var last outFrame
	for range 4 {
		last = <-q
	}
	if last.seq != 99 {
		t.Fatalf("newest frame lost; last in queue is seq %d", last.seq)
	}
}

func TestLinkIgnoresAbsurdQueueCap(t *testing.T) {
	// A peer that is not the TBDSpeak client â€” anything that bound the
	// loopback port first â€” can put any number in the hello-ack. Before the
	// clamp a QueueCap of 2^31 was a make(chan) of that size inside Arma, and
	// a SyncTimeout of weeks held the game's thread for that long.
	huge := 1 << 31
	weeks := 49 * 24 * time.Hour
	f := newFakeClient(t, extlink.Options{QueueCap: &huge, SyncTimeout: &weeks})
	l := startedLink(t, f)
	l.mu.Lock()
	capGot, timeoutGot := l.queueCap, l.timeout
	l.mu.Unlock()
	if capGot != extlink.MaxQueueCap || timeoutGot != extlink.MaxSyncTimeout {
		t.Fatalf("queueCap = %d, timeout = %v; want %d, %v", capGot, timeoutGot, extlink.MaxQueueCap, extlink.MaxSyncTimeout)
	}
	// And the link still works after that hello.
	var got string
	done := make(chan struct{})
	go func() { got = l.transact("TS_INFO\tPING"); close(done) }()
	f.reply(f.expect(extlink.TypeRequest), "PONG")
	<-done
	if got != "PONG" {
		t.Fatalf("reply = %q", got)
	}
}

func TestCallbackReachesArmaAndReports(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	var got []string
	l.setCallback(func(name, function, data string) int {
		got = []string{name, function, data}
		return 7
	})
	seq := f.latest().send(extlink.TypeCallback, extlink.EncodeCallback(extlink.Callback{Name: "n", Function: "fn", Data: "d"}))
	fr := f.expect(extlink.TypeCallbackResult)
	r, _ := extlink.DecodeCallbackResult(fr.Payload)
	if r.CbSeq != seq || r.RC != 7 || strings.Join(got, ",") != "n,fn,d" {
		t.Fatalf("callback result %+v, called with %v", r, got)
	}
	l.setCallback(nil)
	f.latest().send(extlink.TypeCallback, extlink.EncodeCallback(extlink.Callback{Name: "n", Function: "fn", Data: "d"}))
	fr = f.expect(extlink.TypeCallbackResult)
	if r, _ := extlink.DecodeCallbackResult(fr.Payload); r.RC != -1 {
		t.Fatalf("rc with no callback = %d, want -1", r.RC)
	}
}

func TestHeartbeatPings(t *testing.T) {
	hb := 50 * time.Millisecond
	f := newFakeClient(t, extlink.Options{Heartbeat: &hb})
	startedLink(t, f)
	f.expect(extlink.TypePing)
	f.latest().send(extlink.TypePing, nil)
	f.expect(extlink.TypePong)
}

// TestNonFramesSkipped: a text message, or a binary one too short to hold a
// header, is not a frame this DLL can read. It is skipped, by the same rule as
// an unknown frame type, and the connection carries on.
func TestNonFramesSkipped(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)
	f.latest().sendRaw(websocket.MessageText, []byte(`{"type":"hello"}`))
	f.latest().sendRaw(websocket.MessageBinary, []byte{0x82, 0})
	f.latest().send(extlink.TypePing, nil)
	f.expect(extlink.TypePong)
	l.mu.Lock()
	up := l.connected
	l.mu.Unlock()
	if !up {
		t.Fatal("a message that is not a frame dropped the connection")
	}
}

// tunedLink is startedLink with the breaker's timing changed first.
func tunedLink(t *testing.T, f *fakeClient, tune func(*tuning)) *link {
	t.Helper()
	l := newLink()
	tune(&l.tun)
	l.setEndpoint(local(f.port()))
	f.expect(extlink.TypeHello)
	waitUp(t, l)
	return l
}

func isUp(l *link) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.connected
}

// However long a wait the peer asks for, one call holds Arma's thread for a
// quarter of a second at most. The inverse of TFR-04, where the answer on the
// port could ask for ten seconds a call.
func TestPeerCannotRaiseTheWaitBeyondAQuarterSecond(t *testing.T) {
	if extlink.MaxSyncTimeout > 250*time.Millisecond {
		t.Fatalf("MaxSyncTimeout = %v: one call may not hold the game longer than a quarter of a second", extlink.MaxSyncTimeout)
	}
	long := 10 * time.Second
	f := newFakeClient(t, extlink.Options{SyncTimeout: &long})
	f.hang.Store(true)
	l := startedLink(t, f)
	start := time.Now()
	if got := l.transact("TS_INFO\tPING"); got != notConnectedReply {
		t.Fatalf("reply = %q, want the fallback", got)
	}
	if el := time.Since(start); el > extlink.MaxSyncTimeout+150*time.Millisecond {
		t.Fatalf("an unanswered call held the caller for %v", el)
	}
}

// A client that hung without closing its socket leaves synchronous calls
// unanswered. Three of them close together drop the connection, on the spot:
// the call after that is answered at once rather than waiting out a timeout
// of its own. None of this may block, since it happens on Arma's thread.
func TestThreeTimeoutsInFiveSecondsDropTheLink(t *testing.T) {
	d := 20 * time.Millisecond
	f := newFakeClient(t, extlink.Options{SyncTimeout: &d})
	f.hang.Store(true)
	l := tunedLink(t, f, func(tu *tuning) { tu.tripBackoffMin = 50 * time.Millisecond })
	for i := range breakerTimeouts {
		if !isUp(l) {
			t.Fatalf("the link was dropped after %d unanswered calls, before the %d it allows", i, breakerTimeouts)
		}
		start := time.Now()
		if got := l.transact("TS_INFO\tPING"); got != notConnectedReply {
			t.Fatalf("call %d = %q, want the fallback", i, got)
		}
		if el := time.Since(start); el > d+100*time.Millisecond {
			t.Fatalf("call %d took %s; dropping the connection must not block Arma", i, el)
		}
	}
	if isUp(l) {
		t.Fatalf("the link is still up after %d unanswered calls", breakerTimeouts)
	}
	start := time.Now()
	l.transact("TS_INFO\tPING")
	if el := time.Since(start); el > d/2 {
		t.Fatalf("the call after the drop waited %s; it should be answered at once", el)
	}
	f.expect(extlink.TypeHello) // dialled again
}

// The count is of unanswered calls close together, not of unanswered calls in
// a row: a peer that answers now and then is costing the game just as much.
func TestAPeerAnsweringNowAndThenIsStillDropped(t *testing.T) {
	d := 20 * time.Millisecond
	f := newFakeClient(t, extlink.Options{SyncTimeout: &d})
	l := startedLink(t, f)
	call := func(answer bool) {
		done := make(chan struct{})
		go func() { l.transact("TS_INFO\tPING"); close(done) }()
		req := f.expect(extlink.TypeRequest)
		if answer {
			f.reply(req, "PONG")
		}
		<-done
	}
	call(false)
	call(true)
	call(false)
	if !isUp(l) {
		t.Fatal("the link was dropped after two unanswered calls")
	}
	call(false)
	if isUp(l) {
		t.Fatal("three unanswered calls with an answered one between them did not drop the link")
	}
}

// After a drop for unanswered calls the DLL waits before it connects again,
// and longer the second time: a peer that accepts and then goes quiet does
// not get a fresh round of the game's time every quarter of a second.
func TestReconnectAfterTimeoutsBacksOff(t *testing.T) {
	d := 10 * time.Millisecond
	f := newFakeClient(t, extlink.Options{SyncTimeout: &d})
	f.hang.Store(true)
	l := tunedLink(t, f, func(tu *tuning) {
		tu.tripBackoffMin, tu.tripBackoffMax = 300*time.Millisecond, 600*time.Millisecond
	})
	trip := func() time.Duration {
		for range breakerTimeouts {
			l.transact("TS_INFO\tPING")
		}
		if isUp(l) {
			t.Fatal("the link did not drop")
		}
		start := time.Now()
		f.expect(extlink.TypeHello)
		waitUp(t, l)
		return time.Since(start)
	}
	if first := trip(); first < 250*time.Millisecond {
		t.Fatalf("reconnected %v after the first drop; want about 300ms", first)
	}
	if second := trip(); second < 550*time.Millisecond {
		t.Fatalf("reconnected %v after the second drop; want about 600ms", second)
	}
}

// What a peer set is gone when its connection is: the next peer starts from
// the defaults, not from the longest wait the last one asked for.
func TestOptionsResetWhenTheLinkDrops(t *testing.T) {
	wait := 200 * time.Millisecond
	queue := 1000
	hb := 30 * time.Second
	off := false
	f := newFakeClient(t, extlink.Options{SyncTimeout: &wait, QueueCap: &queue, Heartbeat: &hb, Replay: &off,
		Canned: map[string]string{"DFRAME": "NEEDCFG"}})
	l := startedLink(t, f)
	l.mu.Lock()
	applied := l.timeout == wait && l.queueCap == queue && l.heartbeat == hb && !l.replay
	l.mu.Unlock()
	if !applied {
		t.Fatal("the hello-ack's options were not applied")
	}
	f.ln.Close() // nobody to reconnect to
	f.drop()
	deadline := time.Now().Add(3 * time.Second)
	for isUp(l) {
		if time.Now().After(deadline) {
			t.Fatal("the link never noticed the drop")
		}
		time.Sleep(5 * time.Millisecond)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timeout != extlink.DefaultSyncTimeout || l.queueCap != extlink.DefaultQueueCap ||
		l.heartbeat != extlink.DefaultHeartbeat || l.replay != extlink.DefaultReplay || len(l.canned) != 0 {
		t.Fatalf("after the drop: timeout %v, queue %d, heartbeat %v, replay %v, %d canned replies; want the defaults",
			l.timeout, l.queueCap, l.heartbeat, l.replay, len(l.canned))
	}
}

// A client that has stopped is noticed without the game making a single
// call: it answers no ping, and two heartbeats of silence end the connection.
// The inverse of TFR-12, where only calls timing out on Arma's thread did.
func TestSilentPeerIsDroppedWithoutAnyCall(t *testing.T) {
	hb := 100 * time.Millisecond
	f := newFakeClient(t, extlink.Options{Heartbeat: &hb})
	l := tunedLink(t, f, func(tu *tuning) { tu.idleSlack = 50 * time.Millisecond })
	// The fake client reads the pings and answers none of them.
	start := time.Now()
	f.expect(extlink.TypeHello) // dialled again
	if el := time.Since(start); el < 2*hb {
		t.Fatalf("dropped after %v of silence; two heartbeats (%v) are allowed", el, 2*hb)
	}
	if n := l.nSync.Load(); n != 0 {
		t.Fatalf("%d synchronous calls were made; the drop must not need any", n)
	}
}

// A client that answers its pings stays connected however quiet the game is,
// and however busy: the ping goes out on a fixed beat even while the queue
// is never idle.
func TestPeerThatAnswersPingsStaysConnected(t *testing.T) {
	hb := 50 * time.Millisecond
	f := newFakeClient(t, extlink.Options{Heartbeat: &hb})
	l := tunedLink(t, f, func(tu *tuning) { tu.idleSlack = 50 * time.Millisecond })
	stop := make(chan struct{})
	busy := make(chan struct{})
	go func() {
		defer close(busy)
		for {
			select {
			case <-stop:
				return
			default:
				l.transact("POS\tsomething~")
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	pings := 0
	for deadline := time.Now().Add(600 * time.Millisecond); time.Now().Before(deadline); {
		select {
		case fr := <-f.got:
			switch fr.Type {
			case extlink.TypePing:
				pings++
				f.latest().send(extlink.TypePong, nil)
			case extlink.TypeHello:
				t.Fatal("the link was dialled again although the client answered every ping")
			}
		case <-time.After(20 * time.Millisecond):
		}
	}
	close(stop)
	<-busy
	if pings < 5 {
		t.Fatalf("%d pings in 600ms of constant traffic at a 50ms heartbeat; the ping must not wait for the queue to go idle", pings)
	}
	if !isUp(l) {
		t.Fatal("the link is down although the client answered every ping")
	}
}

func TestLinkURL(t *testing.T) {
	if got := defaultEndpoint().url(); got != "ws://127.0.0.1:9877/extlink" {
		t.Fatalf("default = %q", got)
	}
	if got := (endpoint{host: "::1", port: 9000}).url(); got != "ws://[::1]:9000/extlink" {
		t.Fatalf("IPv6 = %q", got)
	}
}

func TestVerbOf(t *testing.T) {
	for in, want := range map[string]string{
		"DFRAME~": "DFRAME", "POS\tMe\t[0,0,0]~": "POS", "TS_INFO\tPING": "TS_INFO", "x": "x", "": "",
	} {
		if got := verbOf(in); got != want {
			t.Errorf("verbOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConcurrentCallsAreSafe(t *testing.T) {
	d := 20 * time.Millisecond
	f := newFakeClient(t, extlink.Options{SyncTimeout: &d})
	l := startedLink(t, f)
	go func() {
		for {
			select {
			case fr := <-f.got:
				if fr.Type == extlink.TypeRequest {
					f.reply(fr, "PONG")
				}
			case <-time.After(time.Second):
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				l.transact("POS\tMe\t[0,0,0]~")
				l.transact("TS_INFO\tPING")
			}
		}()
	}
	wg.Wait()
}

// One string larger than a frame does not cost the player their radio. It
// cannot be sent, and it used to be cached for replay all the same: the writer
// failed on it, the connection dropped, and every reconnect replayed it and
// dropped again, until Arma was restarted.
func TestOversizedStringDoesNotBreakTheLink(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)

	huge := "BIG\t" + strings.Repeat("x", extlink.MaxFrame) + "~"
	if got := l.transact(huge); got != extlink.DefaultReply {
		t.Fatalf("oversized call answered %q, want the canned reply %q", got, extlink.DefaultReply)
	}
	if n := l.nOversize.Load(); n != 1 {
		t.Fatalf("%d oversized calls counted, want 1", n)
	}
	// An oversized synchronous request is refused the same way, at once.
	if got := l.transact("BIGSYNC\t" + strings.Repeat("x", extlink.MaxFrame)); got != notConnectedReply {
		t.Fatalf("oversized request answered %q, want the fallback", got)
	}

	// The link is still up and still carries calls.
	if !isUp(l) {
		t.Fatal("the link dropped")
	}
	l.transact("POS\tMe\t[0,0,0]~")
	if s, _ := extlink.DecodeString(f.expect(extlink.TypeAsync).Payload); !strings.HasPrefix(s, "POS\t") {
		t.Fatalf("the next call did not arrive; got %.20q", s)
	}

	// And a reconnect replays what it can and stays up.
	f.drop()
	f.expect(extlink.TypeHello)
	fr := f.expect(extlink.TypeAsync)
	if s, _ := extlink.DecodeString(fr.Payload); fr.Flags&extlink.FlagReplay == 0 || !strings.HasPrefix(s, "POS\t") {
		t.Fatalf("replayed %.20q with flags %x, want the POS", s, fr.Flags)
	}
	waitUp(t, l)
	f.none(extlink.TypeHello, 600*time.Millisecond) // no second reconnect follows
}

// A string too large to keep is delivered once and not replayed, and it takes
// the older entry for its verb out of the cache with it.
func TestLargeStringIsSentButNotReplayed(t *testing.T) {
	f := newFakeClient(t, extlink.Options{})
	l := startedLink(t, f)

	l.transact("NOTE\tsmall~")
	f.expect(extlink.TypeAsync)
	large := "NOTE\t" + strings.Repeat("y", replayStringMax) + "~"
	l.transact(large)
	if s, _ := extlink.DecodeString(f.expect(extlink.TypeAsync).Payload); len(s) != len(large) {
		t.Fatalf("the large string arrived as %d bytes, want %d", len(s), len(large))
	}
	l.transact("POS\tMe\t[0,0,0]~")
	f.expect(extlink.TypeAsync)

	l.mu.Lock()
	_, kept := l.replayCache["NOTE"]
	order := len(l.replayOrder)
	l.mu.Unlock()
	if kept || order != 1 {
		t.Fatalf("after a large NOTE: cached=%v, %d verbs in the replay order; want it gone and 1", kept, order)
	}

	f.drop()
	f.expect(extlink.TypeHello)
	if s, _ := extlink.DecodeString(f.expect(extlink.TypeAsync).Payload); !strings.HasPrefix(s, "POS\t") {
		t.Fatalf("replayed %.20q, want only the POS", s)
	}
	f.none(extlink.TypeAsync, 300*time.Millisecond)
}
