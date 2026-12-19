package extlink

import (
	"encoding/binary"
	"errors"
	"time"
)

// ErrShortPayload is returned when a payload ends before a field it must hold.
var ErrShortPayload = errors.New("extlink: payload too short")

// ErrBadMagic is returned by DecodeHello for a payload that does not open with
// Magic: whatever connected is not a TBDSpeak extension.
var ErrBadMagic = errors.New("extlink: not a TBDSpeak extension hello")

// writer builds a payload.
type writer struct{ b []byte }

func (w *writer) u16(v uint16) { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *writer) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) str(s string) { w.u32(uint32(len(s))); w.b = append(w.b, s...) }
func (w *writer) list(l []string) {
	w.u16(uint16(len(l)))
	for _, s := range l {
		w.str(s)
	}
}

// reader consumes a payload. Every read past the end sets err and yields the
// zero value, so a caller can read a whole struct and check once — and a
// payload with more bytes than the reader consumes is fine, by design.
type reader struct {
	b   []byte
	err error
}

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if len(r.b) < n {
		r.err = ErrShortPayload
		return false
	}
	return true
}

func (r *reader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b)
	r.b = r.b[2:]
	return v
}

func (r *reader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v
}

func (r *reader) bytes(n int) []byte {
	if !r.need(n) {
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *reader) str() string {
	n := r.u32()
	if r.err != nil {
		return ""
	}
	if n > uint32(len(r.b)) {
		r.err = ErrShortPayload
		return ""
	}
	return string(r.bytes(int(n)))
}

func (r *reader) list() []string {
	n := int(r.u16())
	if r.err != nil {
		return nil
	}
	out := make([]string, 0, n)
	for i := 0; i < n && r.err == nil; i++ {
		out = append(out, r.str())
	}
	if r.err != nil {
		return nil
	}
	return out
}

// Capability bits a Hello advertises.
const (
	// CapCallback: the DLL exports RVExtensionRegisterCallback and will deliver
	// Callback frames to Arma once the game registers one.
	CapCallback uint32 = 1 << 0
	// CapArgs: the DLL exports RVExtensionArgs and forwards it as Args frames.
	CapArgs uint32 = 1 << 1
)

// Hello is the DLL's opening frame.
type Hello struct {
	Proto    uint16 // the protocol the DLL speaks
	MinProto uint16 // the oldest it will accept from the client
	Version  string // the DLL's RVExtensionVersion string
	Caps     uint32 // Cap* bits
}

// EncodeHello builds a Hello payload.
func EncodeHello(h Hello) []byte {
	var w writer
	w.b = append(w.b, Magic...)
	w.u16(h.Proto)
	w.u16(h.MinProto)
	w.str(h.Version)
	w.u32(h.Caps)
	return w.b
}

// DecodeHello reads a Hello payload.
func DecodeHello(p []byte) (Hello, error) {
	r := reader{b: p}
	if string(r.bytes(len(Magic))) != Magic {
		if r.err != nil {
			return Hello{}, r.err
		}
		return Hello{}, ErrBadMagic
	}
	h := Hello{Proto: r.u16(), MinProto: r.u16(), Version: r.str(), Caps: r.u32()}
	return h, r.err
}

// HelloAck is the client's answer to Hello.
type HelloAck struct {
	Proto         uint16 // the protocol the client will speak, ≤ the DLL's
	ClientVersion string
	Options       Options
}

// EncodeHelloAck builds a HelloAck payload.
func EncodeHelloAck(a HelloAck) []byte {
	var w writer
	w.u16(a.Proto)
	w.str(a.ClientVersion)
	w.b = append(w.b, EncodeOptions(a.Options)...)
	return w.b
}

// DecodeHelloAck reads a HelloAck payload.
func DecodeHelloAck(p []byte) (HelloAck, error) {
	r := reader{b: p}
	a := HelloAck{Proto: r.u16(), ClientVersion: r.str()}
	if r.err != nil {
		return HelloAck{}, r.err
	}
	a.Options = DecodeOptions(r.b)
	return a, nil
}

// Options is what the client tunes on the DLL. Every field is optional: a nil
// field is absent from the wire and leaves the DLL's current value alone,
// which is what lets SetOptions change one thing at a time. Defaults are the
// Default* constants.
type Options struct {
	// SyncTimeout is how long the DLL holds Arma's thread waiting for a Reply.
	SyncTimeout *time.Duration
	// Canned is the reply the DLL gives Arma at once for an Async input whose
	// first tab-separated field is the key. Whole-table replace: sending an
	// empty (non-nil) map clears every entry, after which every Async is
	// answered DefaultReply.
	Canned map[string]string
	// QueueCap is how many frames the DLL buffers while the client is slow.
	QueueCap *int
	// Heartbeat is the Ping interval while the link is idle; 0 turns it off.
	Heartbeat *time.Duration
	// Replay is whether the DLL re-sends its per-verb last-frame cache after
	// connecting.
	Replay *bool
}

// The DLL's defaults for Options, and the reply it gives an Async input with
// no canned entry.
const (
	DefaultSyncTimeout = 100 * time.Millisecond
	DefaultQueueCap    = 512
	DefaultHeartbeat   = 2 * time.Second
	DefaultReplay      = true
	DefaultReply       = "OK"
)

// Bounds for the options the DLL applies. The DLL runs inside Arma, and the
// values it takes from the link shape allocations and how long Arma's thread
// is held: an unbounded QueueCap is a `make(chan)` of that size, an unbounded
// SyncTimeout freezes the game. The peer is normally the TBDSpeak client, but
// anything that binds the loopback port first speaks to the DLL just as well,
// so the DLL clamps rather than trusts. See Options.Clamped.
//
// MaxSyncTimeout is a quarter of a second because that is how long one call
// may hold the game: Arma warns at a full second, and the DLL allows a few
// timeouts in a row before it stops waiting altogether. It was ten seconds,
// which let whatever answered on the port freeze the game for that long on
// every call.
const (
	MinSyncTimeout = 10 * time.Millisecond
	MaxSyncTimeout = 250 * time.Millisecond
	MinQueueCap    = 16
	MaxQueueCap    = 4096
	MinHeartbeat   = 100 * time.Millisecond
	MaxHeartbeat   = 60 * time.Second
)

// Clamped returns o with every bounded field forced into its range. A nil
// field stays nil (unset); a Heartbeat of 0 stays 0, which means off. Canned
// and Replay have no range and pass through as they are.
func (o Options) Clamped() Options {
	if o.SyncTimeout != nil {
		d := min(max(*o.SyncTimeout, MinSyncTimeout), MaxSyncTimeout)
		o.SyncTimeout = &d
	}
	if o.QueueCap != nil {
		c := min(max(*o.QueueCap, MinQueueCap), MaxQueueCap)
		o.QueueCap = &c
	}
	if o.Heartbeat != nil && *o.Heartbeat != 0 {
		d := min(max(*o.Heartbeat, MinHeartbeat), MaxHeartbeat)
		o.Heartbeat = &d
	}
	return o
}

// Option tags.
const (
	optSyncTimeout uint16 = 1
	optCanned      uint16 = 2
	optQueueCap    uint16 = 3
	optHeartbeat   uint16 = 4
	optReplay      uint16 = 5
)

// EncodeOptions builds an options TLV list.
func EncodeOptions(o Options) []byte {
	var w writer
	tlv := func(tag uint16, val []byte) {
		w.u16(tag)
		w.u32(uint32(len(val)))
		w.b = append(w.b, val...)
	}
	u32 := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	if o.SyncTimeout != nil {
		tlv(optSyncTimeout, u32(uint32(o.SyncTimeout.Milliseconds())))
	}
	if o.Canned != nil {
		var cw writer
		cw.u16(uint16(len(o.Canned)))
		for _, k := range sortedKeys(o.Canned) {
			cw.str(k)
			cw.str(o.Canned[k])
		}
		tlv(optCanned, cw.b)
	}
	if o.QueueCap != nil {
		tlv(optQueueCap, u32(uint32(*o.QueueCap)))
	}
	if o.Heartbeat != nil {
		tlv(optHeartbeat, u32(uint32(o.Heartbeat.Milliseconds())))
	}
	if o.Replay != nil {
		v := byte(0)
		if *o.Replay {
			v = 1
		}
		tlv(optReplay, []byte{v})
	}
	return w.b
}

// DecodeOptions reads an options TLV list. Unknown tags and malformed values
// are skipped rather than failing the whole list: an option the receiver does
// not understand is, by the compatibility rule, one it is free to ignore.
func DecodeOptions(p []byte) Options {
	var o Options
	r := reader{b: p}
	for r.err == nil && len(r.b) > 0 {
		tag := r.u16()
		n := r.u32()
		if r.err != nil || n > uint32(len(r.b)) {
			break
		}
		val := r.bytes(int(n))
		switch tag {
		case optSyncTimeout:
			if len(val) >= 4 {
				d := time.Duration(binary.LittleEndian.Uint32(val)) * time.Millisecond
				o.SyncTimeout = &d
			}
		case optCanned:
			cr := reader{b: val}
			m := map[string]string{}
			count := int(cr.u16())
			for i := 0; i < count && cr.err == nil; i++ {
				k := cr.str()
				v := cr.str()
				if cr.err == nil {
					m[k] = v
				}
			}
			o.Canned = m
		case optQueueCap:
			if len(val) >= 4 {
				c := int(binary.LittleEndian.Uint32(val))
				o.QueueCap = &c
			}
		case optHeartbeat:
			if len(val) >= 4 {
				d := time.Duration(binary.LittleEndian.Uint32(val)) * time.Millisecond
				o.Heartbeat = &d
			}
		case optReplay:
			if len(val) >= 1 {
				b := val[0] != 0
				o.Replay = &b
			}
		}
	}
	return o
}

// sortedKeys is a stable order for encoding a map, so two encodings of the
// same table are byte-identical.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Insertion sort: the table has a handful of entries at most.
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// EncodeString builds the payload of an Async or Request frame: the
// callExtension input, verbatim.
func EncodeString(s string) []byte {
	var w writer
	w.str(s)
	return w.b
}

// DecodeString reads a single-string payload.
func DecodeString(p []byte) (string, error) {
	r := reader{b: p}
	s := r.str()
	return s, r.err
}

// Reply is the client's answer to a Request or Args frame.
type Reply struct {
	ReqSeq uint32 // the seq of the frame being answered
	Text   string // what Arma gets back from callExtension
}

// EncodeReply builds a Reply payload.
func EncodeReply(r Reply) []byte {
	var w writer
	w.u32(r.ReqSeq)
	w.str(r.Text)
	return w.b
}

// DecodeReply reads a Reply payload.
func DecodeReply(p []byte) (Reply, error) {
	r := reader{b: p}
	out := Reply{ReqSeq: r.u32(), Text: r.str()}
	return out, r.err
}

// Args is an RVExtensionArgs call: the function name and its arguments, each
// as Arma formatted it.
type Args struct {
	Function string
	Argv     []string
}

// EncodeArgs builds an Args payload.
func EncodeArgs(a Args) []byte {
	var w writer
	w.str(a.Function)
	w.list(a.Argv)
	return w.b
}

// DecodeArgs reads an Args payload.
func DecodeArgs(p []byte) (Args, error) {
	r := reader{b: p}
	a := Args{Function: r.str(), Argv: r.list()}
	return a, r.err
}

// Callback is a push into the game through Arma's extension callback:
// ExtensionCallback(name, function, data).
type Callback struct {
	Name     string
	Function string
	Data     string
}

// EncodeCallback builds a Callback payload.
func EncodeCallback(c Callback) []byte {
	var w writer
	w.str(c.Name)
	w.str(c.Function)
	w.str(c.Data)
	return w.b
}

// DecodeCallback reads a Callback payload.
func DecodeCallback(p []byte) (Callback, error) {
	r := reader{b: p}
	c := Callback{Name: r.str(), Function: r.str(), Data: r.str()}
	return c, r.err
}

// CallbackResult reports what Arma's callback returned for a Callback frame.
type CallbackResult struct {
	CbSeq uint32 // the seq of the Callback frame
	RC    int32  // the callback's return, -1 when none was registered
}

// EncodeCallbackResult builds a CallbackResult payload.
func EncodeCallbackResult(c CallbackResult) []byte {
	var w writer
	w.u32(c.CbSeq)
	w.u32(uint32(c.RC))
	return w.b
}

// DecodeCallbackResult reads a CallbackResult payload.
func DecodeCallbackResult(p []byte) (CallbackResult, error) {
	r := reader{b: p}
	c := CallbackResult{CbSeq: r.u32(), RC: int32(r.u32())}
	return c, r.err
}
