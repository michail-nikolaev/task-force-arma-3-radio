package main

// The bridge proper: one connection to the TBDSpeak client, kept up for as
// long as Arma runs, and the two rules that decide what Arma gets back.
//
// Upstream TFAR's own extension has exactly these two rules and nothing else,
// and they are the whole of what this DLL knows about the traffic:
//
//   - A callExtension string ending in '~' is fire-and-forget. It is queued
//     for the client and Arma is answered at once — with "OK", unless the
//     client has installed a canned reply for that string's first field (the
//     client uses this to make DFRAME answer NEEDCFG, which asks the addon to
//     resend its config; the DLL neither knows nor cares what DFRAME is).
//   - Anything else blocks Arma's thread until the client replies, or until
//     the sync timeout passes, in which case Arma gets notConnectedReply.
//
// While there is no connection both kinds get notConnectedReply at once: TFAR
// sends positions as '~' strings, and their reply is how a player who forgot to
// start the client is told.
//
// One call is the DLL's own and never reaches the client: the setEndpoint
// command, with which the addon says where the client is.
//
// Everything about the strings' meaning lives in the client. The one other
// thing kept here is a per-first-field cache of the last '~' string seen, so
// a client that (re)starts mid-mission can be handed the last SETCFG, the last
// tower registration and the like; the client decides what to do with a
// replayed frame, this side only marks it as one.
//
// Threading: Arma may call RVExtension from more than one thread, and the
// client's frames arrive on a third. Everything shared sits behind mu or is
// atomic; the outbound queue is a channel; a synchronous call waits on its own
// channel, which the reader fills or the timeout abandons.
//
// The connection is a WebSocket (github.com/coder/websocket), one frame per
// binary message. It is only ever closed with CloseNow: Close runs the close
// handshake and can wait seconds for the peer, and the unanswered-calls drop
// below happens on Arma's own thread.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"tbdspeak/arma/extlink"
)

// helloTimeout bounds the WebSocket handshake, and then the wait for the
// client's HelloAck.
const helloTimeout = 2 * time.Second

// Reconnect backoff, from the first retry to the ceiling.
const (
	backoffMin = 250 * time.Millisecond
	backoffMax = 5 * time.Second
)

// replayCacheMax bounds the per-verb replay cache. TFAR has a dozen verbs; a
// future addon with more than this many distinct '~' verbs simply has its
// least recently seen ones forgotten.
const replayCacheMax = 64

// replayStringMax is the longest string the replay cache keeps for a verb.
// TFAR's own are a few hundred bytes; the largest a mission could send is a
// megabyte, and sixty-four of those held for the session, and re-sent on every
// reconnect, is not what a cache of last-known state is for.
const replayStringMax = 64 << 10

// The breaker: how much of the game's time a peer that does not answer may
// take. A synchronous call waits on Arma's own thread, so every unanswered one
// is a stutter the player sees. breakerTimeouts of them inside breakerWindow
// drop the connection, and while it is down every call is answered at once.
// The count is over a window rather than "in a row" so that a peer answering
// one call in ten is dropped like one answering none.
//
// After a drop for that reason the DLL waits before dialling again, and
// longer each time, up to tripBackoffMax: a peer that accepts a connection
// and then goes quiet would otherwise cost the game a fresh round of timeouts
// every quarter of a second for the whole session. A connection that lasted
// tripForgive is taken as proof the peer is well, and the wait starts over.
const (
	breakerTimeouts = 3
	breakerWindow   = 5 * time.Second
	tripBackoffMin  = time.Second
	tripBackoffMax  = 30 * time.Second
	tripForgive     = time.Minute
	// idleSlack is added to two heartbeats to give the longest silence a
	// connection may keep before it is presumed dead; see reader.
	idleSlack = time.Second
)

// tuning is the breaker's timing, a field rather than the constants so a test
// can run it in milliseconds.
type tuning struct {
	breakerWindow                  time.Duration
	tripBackoffMin, tripBackoffMax time.Duration
	tripForgive                    time.Duration
	idleSlack                      time.Duration
}

func defaultTuning() tuning {
	return tuning{breakerWindow: breakerWindow, tripBackoffMin: tripBackoffMin,
		tripBackoffMax: tripBackoffMax, tripForgive: tripForgive, idleSlack: idleSlack}
}

// outFrame is one queued frame for the writer.
type outFrame struct {
	typ     extlink.Type
	flags   uint8
	seq     uint32
	payload []byte
}

// callback is the Go side of Arma's extension callback.
type callback func(name, function, data string) int

type link struct {
	tun     tuning
	started sync.Once
	// wake cuts the connector's wait short when the endpoint changed.
	wake chan struct{}

	mu        sync.Mutex
	ep        endpoint // where to dial; read again for every attempt
	running   bool     // the connector has been started
	connected bool
	conn      *websocket.Conn
	pending   map[uint32]chan string // synchronous calls awaiting a reply
	canned    map[string]string      // first field → immediate reply
	timeout   time.Duration
	queueCap  int
	heartbeat time.Duration
	replay    bool
	// replayCache is the last '~' string per first field, in insertion order
	// so the oldest can be evicted.
	replayCache map[string]string
	replayOrder []string
	// recent holds the times of the last breakerTimeouts unanswered calls on
	// this connection, as a ring; tripped says the connection was dropped
	// because they came too close together.
	recent  [breakerTimeouts]time.Time
	recentI int
	tripped bool

	seq   atomic.Uint32
	queue chan outFrame // outbound, in order; replaced on (re)connect
	cb    atomic.Pointer[callback]

	// Counters for the log.
	nAsync, nSync, nTimeout, nDropped, nOversize atomic.Int64
}

func newLink() *link {
	return &link{
		tun:         defaultTuning(),
		wake:        make(chan struct{}, 1),
		ep:          defaultEndpoint(),
		pending:     map[uint32]chan string{},
		canned:      map[string]string{},
		timeout:     extlink.DefaultSyncTimeout,
		queueCap:    extlink.DefaultQueueCap,
		heartbeat:   extlink.DefaultHeartbeat,
		replay:      extlink.DefaultReplay,
		replayCache: map[string]string{},
		queue:       make(chan outFrame, extlink.DefaultQueueCap),
	}
}

// start begins connecting. Called on the first callExtension rather than at
// load: a DLL that opens sockets from DllMain is a DLL that misbehaves.
func (l *link) start() {
	l.started.Do(func() {
		l.mu.Lock()
		l.running = true
		ep := l.ep
		l.mu.Unlock()
		logf("%s: bridge starting, client at %s", version, ep.url())
		go l.connector()
	})
}

// cmdSetEndpoint is the one RVExtensionArgs function the DLL answers itself:
//
//	"tbdspeak_bridge" callExtension ["setEndpoint", ["127.0.0.1", 9877]]
const cmdSetEndpoint = "setEndpoint"

// setEndpoint points the link at another client and starts it if it was not
// running. The endpoint it already has changes nothing, so the addon can send
// it at every mission start; a different one drops the connection and is
// dialled at once.
func (l *link) setEndpoint(ep endpoint) {
	l.mu.Lock()
	changed := l.ep != ep
	l.ep = ep
	running := l.running
	conn := l.conn
	l.mu.Unlock()
	if !running {
		l.start()
		return
	}
	if !changed {
		return
	}
	logf("endpoint changed, client at %s", ep.url())
	if conn != nil {
		l.down(conn)
	}
	select {
	case l.wake <- struct{}{}:
	default: // a wake is already waiting to be seen
	}
}

// verbOf is the first tab-separated field of a callExtension string, without
// the '~' marker. It is the key of the canned table and the replay cache, and
// the only structure this DLL ever reads out of a string.
func verbOf(input string) string {
	verb, _, _ := strings.Cut(input, "\t")
	return strings.TrimSuffix(verb, "~")
}

// transact handles one RVExtension call.
func (l *link) transact(input string) string {
	if input == "" {
		return ""
	}
	l.start()
	if strings.HasSuffix(input, "~") {
		return l.async(input)
	}
	return l.sync(extlink.TypeRequest, extlink.EncodeString(input))
}

// transactArgs handles one RVExtensionArgs call and returns its reply and
// return code. setEndpoint is answered here; everything else is synchronous,
// like a request, and answered by the client or with notConnectedReply.
func (l *link) transactArgs(function string, argv []string) (string, int) {
	if function == cmdSetEndpoint {
		ep, err := parseEndpoint(argv)
		if err != nil {
			logf("setEndpoint refused: %v", err)
			return "ERR " + err.Error(), 1
		}
		l.setEndpoint(ep)
		return extlink.DefaultReply, 0
	}
	l.start()
	return l.sync(extlink.TypeArgs, extlink.EncodeArgs(extlink.Args{Function: function, Argv: argv})), 0
}

func (l *link) async(input string) string {
	l.nAsync.Add(1)
	verb := verbOf(input)
	payload := extlink.EncodeString(input)
	fits := len(payload) <= extlink.MaxPayload
	l.mu.Lock()
	reply, ok := l.canned[verb]
	if !ok {
		reply = extlink.DefaultReply
	}
	if fits {
		l.remember(verb, input)
	}
	connected := l.connected
	l.mu.Unlock()
	if !fits {
		// It cannot be sent, so it is not kept either: cached, it failed again
		// on every reconnect and the link never came back up.
		l.oversize(len(payload))
		return reply
	}
	if !connected {
		// Nothing is queued while disconnected: there is nobody to send it to,
		// and a position from before the client came up is worthless by then.
		return notConnectedReply
	}
	l.enqueue(outFrame{typ: extlink.TypeAsync, seq: l.seq.Add(1), payload: payload})
	return reply
}

// oversize counts a call too large for one frame, and says so in the log the
// first time and every hundredth after, as timeouts are.
func (l *link) oversize(n int) {
	if c := l.nOversize.Add(1); c == 1 || c%100 == 0 {
		logf("a call of %d bytes is larger than a frame (%d) and was not sent (%d so far)",
			n, extlink.MaxPayload, c)
	}
}

// remember stores input as the last of its verb for replay. mu held.
func (l *link) remember(verb, input string) {
	// A string too large to keep is sent now and not replayed later. Whatever
	// was cached for its verb goes too: it is older than what the client was
	// just told, and replaying it would put the client back.
	if len(input) > replayStringMax {
		if _, ok := l.replayCache[verb]; ok {
			delete(l.replayCache, verb)
			for i, v := range l.replayOrder {
				if v == verb {
					l.replayOrder = append(l.replayOrder[:i], l.replayOrder[i+1:]...)
					break
				}
			}
		}
		return
	}
	if _, ok := l.replayCache[verb]; !ok {
		if len(l.replayOrder) >= replayCacheMax {
			delete(l.replayCache, l.replayOrder[0])
			l.replayOrder = l.replayOrder[1:]
		}
		l.replayOrder = append(l.replayOrder, verb)
	}
	l.replayCache[verb] = input
}

func (l *link) sync(typ extlink.Type, payload []byte) string {
	l.nSync.Add(1)
	if len(payload) > extlink.MaxPayload {
		// Refused here rather than at the socket, where failing to write it
		// used to end the connection for every other call as well.
		l.oversize(len(payload))
		return notConnectedReply
	}
	l.mu.Lock()
	if !l.connected {
		l.mu.Unlock()
		return notConnectedReply
	}
	seq := l.seq.Add(1)
	ch := make(chan string, 1)
	l.pending[seq] = ch
	timeout := l.timeout
	l.mu.Unlock()
	l.enqueue(outFrame{typ: typ, seq: seq, payload: payload})
	select {
	case reply, ok := <-ch:
		if !ok {
			// The connection went away under us.
			return notConnectedReply
		}
		return reply
	case <-time.After(timeout):
		now := time.Now()
		l.mu.Lock()
		delete(l.pending, seq) // a late reply now finds nobody waiting
		conn := l.conn
		trip := conn != nil && l.noteTimeoutLocked(now)
		if trip {
			l.tripped = true
		}
		l.mu.Unlock()
		if n := l.nTimeout.Add(1); n == 1 || n%100 == 0 {
			logf("synchronous call unanswered within %s (%d so far)", timeout, n)
		}
		if trip {
			logf("%d calls unanswered within %s: dropping the connection", breakerTimeouts, l.tun.breakerWindow)
			// down, not just a close: the next call must find the link down
			// and be answered at once, not wait out a timeout of its own while
			// the reader notices. It never blocks (CloseNow, never Close):
			// this is Arma's thread.
			l.down(conn)
		}
		return notConnectedReply
	}
}

// noteTimeoutLocked records one unanswered call and reports whether that
// makes breakerTimeouts of them within the window. mu held.
func (l *link) noteTimeoutLocked(now time.Time) bool {
	l.recent[l.recentI] = now
	l.recentI = (l.recentI + 1) % len(l.recent)
	oldest := l.recent[l.recentI]
	return !oldest.IsZero() && now.Sub(oldest) <= l.tun.breakerWindow
}

// enqueue adds a frame to the outbound queue, dropping the oldest when full.
// The queue is never allowed to block Arma's thread.
func (l *link) enqueue(f outFrame) {
	l.mu.Lock()
	q := l.queue
	l.mu.Unlock()
	for {
		select {
		case q <- f:
			return
		default:
		}
		select {
		case <-q:
			if n := l.nDropped.Add(1); n == 1 {
				logf("outbound queue full (%d frames): dropping the oldest; the client is not keeping up", cap(q))
			}
		default:
		}
	}
}

// setCallback installs, or with nil removes, the Go side of Arma's callback.
func (l *link) setCallback(cb callback) {
	if cb == nil {
		l.cb.Store(nil)
		logf("extension callback unregistered")
		return
	}
	l.cb.Store(&cb)
	logf("extension callback registered")
}

// linkHTTPClient carries the WebSocket handshake. It has its own transport
// with no proxy: the link goes straight to the client, whatever HTTP_PROXY in
// the player's environment says — which matters once the client can be on
// another host, since loopback is never proxied anyway.
var linkHTTPClient = &http.Client{Transport: &http.Transport{
	Proxy:       nil,
	DialContext: (&net.Dialer{Timeout: helloTimeout}).DialContext,
}}

// dial opens the WebSocket to the client, handshake included, within
// helloTimeout.
func dial(url string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), helloTimeout)
	defer cancel()
	// The handshake response is the library's to close, and it does; the
	// body is never handed to this code.
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: linkHTTPClient}) //nolint:bodyclose // closed by the websocket package
	if err != nil {
		return nil, err
	}
	// The default read limit is 32 KiB; a frame may be up to MaxFrame.
	conn.SetReadLimit(extlink.MaxFrame)
	return conn, nil
}

// connector dials the client forever, running one connection at a time.
func (l *link) connector() {
	var st connState
	var last endpoint
	for {
		l.mu.Lock()
		ep := l.ep
		l.mu.Unlock()
		if ep != last {
			// What the last endpoint did says nothing about this one.
			st = connState{backoff: backoffMin}
			last = ep
		}
		select {
		case <-time.After(l.connectOnce(ep, &st)):
		case <-l.wake:
		}
	}
}

// connState is what the connector carries from one attempt to the next.
type connState struct {
	backoff     time.Duration // after a failed dial
	failures    int
	tripBackoff time.Duration // after a connection the breaker dropped
}

// connectOnce makes one attempt, runs the connection if there is one, and
// returns how long to wait before the next. A panic anywhere under it is
// logged and treated as a lost connection: this goroutine is the only thing
// that ever brings the link back, so it must not end.
func (l *link) connectOnce(ep endpoint, st *connState) (wait time.Duration) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("connector", r)
			wait = backoffMax
		}
	}()
	url := ep.url()
	conn, err := dial(url)
	if err != nil {
		st.failures++
		// The first failure is worth a line, and then one every so often:
		// a client that is simply not running would otherwise fill the log
		// at the backoff rate for the whole session.
		if st.failures == 1 || st.failures%60 == 0 {
			logf("cannot reach the TBDSpeak client at %s (%v); retrying", url, err)
		}
		wait = st.backoff
		if st.backoff *= 2; st.backoff > backoffMax {
			st.backoff = backoffMax
		}
		return wait
	}
	began := time.Now()
	if err := l.serve(conn, ep); err != nil {
		logf("connection to the client ended: %v", err)
	} else {
		logf("connection to the client closed")
	}
	st.backoff, st.failures = backoffMin, 0
	l.mu.Lock()
	tripped := l.tripped
	l.tripped = false
	l.mu.Unlock()
	if time.Since(began) >= l.tun.tripForgive {
		st.tripBackoff = 0
	}
	if !tripped {
		return backoffMin
	}
	switch {
	case st.tripBackoff == 0:
		st.tripBackoff = l.tun.tripBackoffMin
	case st.tripBackoff*2 > l.tun.tripBackoffMax:
		st.tripBackoff = l.tun.tripBackoffMax
	default:
		st.tripBackoff *= 2
	}
	logf("the client stopped answering: waiting %s before connecting again", st.tripBackoff)
	return st.tripBackoff
}

// serve runs one connection to ep from hello to loss.
func (l *link) serve(conn *websocket.Conn, ep endpoint) error {
	defer conn.CloseNow()
	// Whatever way this returns, a panic included, the link is marked down:
	// pending calls are released and nothing more waits on this connection.
	defer l.down(conn)
	// ctx lives as long as the connection; every read and write runs under it,
	// and cancelling it unblocks both.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ack, err := l.hello(ctx, conn)
	if err != nil {
		return err
	}

	// Bring the connection up: fresh queue, options from the ack, replay.
	l.mu.Lock()
	if l.ep != ep {
		// setEndpoint ran while this one was still being dialled, and found no
		// connection to drop.
		l.mu.Unlock()
		return errEndpointChanged
	}
	l.conn = conn
	l.applyOptionsLocked(ack.Options)
	q := make(chan outFrame, l.queueCap)
	l.queue = q
	replay := l.replay
	var replayFrames []outFrame
	if replay {
		for _, verb := range l.replayOrder {
			replayFrames = append(replayFrames, outFrame{typ: extlink.TypeAsync, flags: extlink.FlagReplay,
				seq: l.seq.Add(1), payload: extlink.EncodeString(l.replayCache[verb])})
		}
	}
	heartbeat := l.heartbeat
	l.connected = true
	l.recent, l.recentI = [breakerTimeouts]time.Time{}, 0
	l.tripped = false
	l.mu.Unlock()
	logf("connected to TBDSpeak client %s (link v%d); replaying %d cached frames", ack.ClientVersion, ack.Proto, len(replayFrames))
	for _, rf := range replayFrames {
		if err := l.write(ctx, conn, rf); err != nil {
			if errors.Is(err, extlink.ErrFrameTooLarge) {
				continue // nothing reached the socket; the link is fine
			}
			l.down(conn)
			return err
		}
	}

	errc := make(chan error, 2)
	go func() { errc <- l.writer(ctx, conn, q, heartbeat) }()
	go func() { errc <- l.reader(ctx, conn, l.idleLimit(heartbeat)) }()
	err = <-errc
	l.down(conn)
	cancel()
	<-errc
	if cleanEnd(err) {
		return nil
	}
	return err
}

// hello sends the Hello and waits, within helloTimeout, for the HelloAck.
func (l *link) hello(ctx context.Context, conn *websocket.Conn) (extlink.HelloAck, error) {
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	if err := l.write(ctx, conn, outFrame{typ: extlink.TypeHello, seq: l.seq.Add(1),
		payload: extlink.EncodeHello(extlink.Hello{Proto: extlink.Proto, MinProto: extlink.Proto,
			Version: version, Caps: extlink.CapCallback | extlink.CapArgs})}); err != nil {
		return extlink.HelloAck{}, err
	}
	typ, b, err := conn.Read(ctx)
	if err != nil {
		return extlink.HelloAck{}, err
	}
	f, err := extlink.Unmarshal(b)
	if typ != websocket.MessageBinary || err != nil || f.Type != extlink.TypeHelloAck {
		return extlink.HelloAck{}, errors.New("first message from the client was not a hello-ack")
	}
	return extlink.DecodeHelloAck(f.Payload)
}

// cleanEnd reports whether err is the connection ending as connections do — a
// Bye, a close frame, or this side closing it — rather than a fault worth
// logging.
func cleanEnd(err error) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return true
	}
	switch websocket.CloseStatus(err) {
	case websocket.StatusNormalClosure, websocket.StatusGoingAway:
		return true
	}
	return false
}

// down marks the connection lost: pending calls get notConnectedReply, everything
// the peer set goes back to its default, and nothing more is queued until the
// next hello.
//
// The options go back as well as the canned table. They used to stay: a peer
// that asked for the longest wait and then left had set it for whoever
// connected next, and the real client sends no timeout of its own to undo it.
func (l *link) down(conn *websocket.Conn) {
	conn.CloseNow()
	l.mu.Lock()
	if l.conn != conn {
		l.mu.Unlock()
		return
	}
	l.connected = false
	l.conn = nil
	for seq, ch := range l.pending {
		close(ch)
		delete(l.pending, seq)
	}
	l.canned = map[string]string{}
	l.timeout = extlink.DefaultSyncTimeout
	l.queueCap = extlink.DefaultQueueCap
	l.heartbeat = extlink.DefaultHeartbeat
	l.replay = extlink.DefaultReplay
	l.mu.Unlock()
}

// applyOptionsLocked takes the fields an Options carries, each forced into
// its range first: this runs inside Arma, and whatever bound the loopback port
// first is the peer. mu held.
func (l *link) applyOptionsLocked(o extlink.Options) {
	o = o.Clamped()
	if o.SyncTimeout != nil && *o.SyncTimeout > 0 {
		l.timeout = *o.SyncTimeout
	}
	if o.Canned != nil {
		l.canned = make(map[string]string, len(o.Canned))
		for k, v := range o.Canned {
			l.canned[k] = v
		}
	}
	if o.QueueCap != nil && *o.QueueCap > 0 {
		l.queueCap = *o.QueueCap
	}
	if o.Heartbeat != nil {
		l.heartbeat = *o.Heartbeat
	}
	if o.Replay != nil {
		l.replay = *o.Replay
	}
}

// ts is the monotonic timestamp stamped on outbound frames.
func (l *link) ts() uint64 { return uint64(time.Since(processStart)) }

var processStart = time.Now()

// write sends one frame as one binary message.
func (l *link) write(ctx context.Context, conn *websocket.Conn, f outFrame) error {
	b, err := extlink.Marshal(extlink.Frame{Type: f.typ, Flags: f.flags, Seq: f.seq, TS: l.ts(), Payload: f.payload})
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageBinary, b)
}

// writer drains the queue onto the connection and pings once per heartbeat,
// until the connection is lost (a write fails) or ctx is cancelled.
//
// The ping goes out on a fixed beat, traffic or no traffic. It used to be sent
// only when the queue had been idle, but it is the peer's Pong that tells the
// reader the peer is alive, and a game that sends position updates every
// frame never left the queue idle.
func (l *link) writer(ctx context.Context, conn *websocket.Conn, q chan outFrame, heartbeat time.Duration) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("writer", r)
			err = errPanicked
		}
	}()
	var beat <-chan time.Time
	if heartbeat > 0 {
		t := time.NewTicker(heartbeat)
		defer t.Stop()
		beat = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return io.EOF
		case f := <-q:
			// A frame that cannot be built is dropped, not the connection:
			// nothing was written, and every other call still depends on it.
			if err := l.write(ctx, conn, f); err != nil && !errors.Is(err, extlink.ErrFrameTooLarge) {
				return err
			}
		case <-beat:
			if err := l.write(ctx, conn, outFrame{typ: extlink.TypePing, seq: l.seq.Add(1)}); err != nil {
				return err
			}
		}
	}
}

// errSilent ends a connection whose peer sent nothing for too long;
// errPanicked ends one whose goroutine recovered from a panic;
// errEndpointChanged ends one the addon no longer wants.
var (
	errSilent          = errors.New("the client sent nothing for too long")
	errPanicked        = errors.New("internal fault, see the panic above")
	errEndpointChanged = errors.New("the endpoint changed while connecting")
)

// idleLimit is the longest silence a connection may keep: two heartbeats and
// a little. Every ping is answered with a pong, so a peer that is alive is
// never silent for one heartbeat, let alone two. Zero, with the heartbeat
// off, means no limit: the breaker in sync is then the only detector.
func (l *link) idleLimit(heartbeat time.Duration) time.Duration {
	if heartbeat <= 0 {
		return 0
	}
	return 2*heartbeat + l.tun.idleSlack
}

// reader handles everything the client sends, and ends the connection when
// the client has sent nothing for idle (0: never).
//
// That is what notices a client that hung without closing its socket. Before,
// only unanswered calls did, and each of those was a wait on Arma's thread:
// the game paid a second of stutter to learn what this goroutine can learn
// for nothing.
func (l *link) reader(ctx context.Context, conn *websocket.Conn, idle time.Duration) (err error) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("reader", r)
			err = errPanicked
		}
	}()
	for {
		rctx, cancel := ctx, context.CancelFunc(func() {})
		if idle > 0 {
			rctx, cancel = context.WithTimeout(ctx, idle)
		}
		typ, b, err := conn.Read(rctx)
		cancel()
		if err != nil {
			if idle > 0 && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				return errSilent
			}
			return err
		}
		if typ != websocket.MessageBinary {
			continue // a text message: skipped, by rule
		}
		f, err := extlink.Unmarshal(b)
		if err != nil {
			continue // shorter than a header: nothing here can read it
		}
		switch f.Type {
		case extlink.TypeReply:
			r, err := extlink.DecodeReply(f.Payload)
			if err != nil {
				continue
			}
			l.mu.Lock()
			ch, ok := l.pending[r.ReqSeq]
			if ok {
				delete(l.pending, r.ReqSeq)
			}
			l.mu.Unlock()
			if ok {
				ch <- r.Text
			}
			// A reply nobody is waiting for is one that came after its timeout:
			// dropped, by the rule that a late answer must not reach a later call.
		case extlink.TypeSetOptions:
			l.mu.Lock()
			l.applyOptionsLocked(extlink.DecodeOptions(f.Payload))
			l.mu.Unlock()
		case extlink.TypeCallback:
			c, err := extlink.DecodeCallback(f.Payload)
			if err != nil {
				continue
			}
			rc := int32(-1)
			if cb := l.cb.Load(); cb != nil {
				rc = int32((*cb)(c.Name, c.Function, c.Data))
			}
			l.enqueue(outFrame{typ: extlink.TypeCallbackResult, seq: l.seq.Add(1),
				payload: extlink.EncodeCallbackResult(extlink.CallbackResult{CbSeq: f.Seq, RC: rc})})
		case extlink.TypePing:
			l.enqueue(outFrame{typ: extlink.TypePong, seq: l.seq.Add(1)})
		case extlink.TypeBye:
			return io.EOF
		default:
			// A frame type from a newer client: skipped, by rule.
		}
	}
}
