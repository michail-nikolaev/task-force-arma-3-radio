package extlink

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestFrameRoundTrip(t *testing.T) {
	in := Frame{Type: TypeRequest, Flags: FlagReplay, Seq: 42, TS: 1 << 40,
		Payload: EncodeString("IS_SPEAKING_BULK\tAlpha\tBravo")}
	b, err := Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != headerSize+len(in.Payload) {
		t.Fatalf("message is %d bytes, want header plus payload (%d)", len(b), headerSize+len(in.Payload))
	}
	got, err := Unmarshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("decoded %+v, want %+v", got, in)
	}
	// A frame with no payload is the bare header and decodes to a nil payload.
	b, err = Marshal(Frame{Type: TypePing, Seq: 43})
	if err != nil {
		t.Fatal(err)
	}
	ping, err := Unmarshal(b)
	if err != nil || len(b) != headerSize || ping.Type != TypePing || ping.Seq != 43 || ping.Payload != nil {
		t.Fatalf("ping = %+v (%d bytes), %v", ping, len(b), err)
	}
}

func TestUnmarshalRejectsBadLengths(t *testing.T) {
	if _, err := Unmarshal(make([]byte, MaxFrame+1)); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("oversize: %v", err)
	}
	if _, err := Unmarshal([]byte{1, 2, 3}); !errors.Is(err, ErrFrameTooShort) {
		t.Fatalf("undersize: %v", err)
	}
	if _, err := Unmarshal(nil); !errors.Is(err, ErrFrameTooShort) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := Marshal(Frame{Payload: make([]byte, MaxFrame)}); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("marshal oversize: %v", err)
	}
	// The largest payload that fits is accepted both ways.
	b, err := Marshal(Frame{Payload: make([]byte, MaxFrame-headerSize)})
	if err != nil {
		t.Fatalf("marshal at the limit: %v", err)
	}
	if _, err := Unmarshal(b); err != nil {
		t.Fatalf("unmarshal at the limit: %v", err)
	}
}

// TestReservedAndTrailingBytesIgnored pins the compatibility rule: a future
// sender may fill the reserved field or append payload, and a version-1
// receiver must not care.
func TestReservedAndTrailingBytesIgnored(t *testing.T) {
	b, _ := Marshal(Frame{Type: TypeReply, Seq: 7, Payload: append(EncodeReply(Reply{ReqSeq: 3, Text: "PONG"}), 0xde, 0xad)})
	b[2], b[3] = 0xff, 0xff // reserved
	f, err := Unmarshal(b)
	if err != nil {
		t.Fatal(err)
	}
	r, err := DecodeReply(f.Payload)
	if err != nil || r.ReqSeq != 3 || r.Text != "PONG" {
		t.Fatalf("reply = %+v, %v", r, err)
	}
}

func TestHelloRoundTrip(t *testing.T) {
	h := Hello{Proto: 1, MinProto: 1, Version: "TBDSpeak-TFAR 2.0.0", Caps: CapCallback | CapArgs}
	got, err := DecodeHello(EncodeHello(h))
	if err != nil || got != h {
		t.Fatalf("hello = %+v, %v", got, err)
	}
	if _, err := DecodeHello([]byte("GET / HTTP/1.1\r\n")); !errors.Is(err, ErrBadMagic) {
		t.Fatalf("browser hello: %v", err)
	}
	if _, err := DecodeHello([]byte("TB")); !errors.Is(err, ErrShortPayload) {
		t.Fatalf("short hello: %v", err)
	}
}

func TestHelloAckAndOptionsRoundTrip(t *testing.T) {
	d := 250 * time.Millisecond
	cap := 64
	hb := time.Duration(0)
	replay := false
	a := HelloAck{Proto: 1, ClientVersion: "0.9.0", Options: Options{
		SyncTimeout: &d,
		Canned:      map[string]string{"DFRAME": "NEEDCFG", "MISSIONEND": "OK"},
		QueueCap:    &cap,
		Heartbeat:   &hb,
		Replay:      &replay,
	}}
	got, err := DecodeHelloAck(EncodeHelloAck(a))
	if err != nil {
		t.Fatal(err)
	}
	if got.Proto != 1 || got.ClientVersion != "0.9.0" {
		t.Fatalf("ack = %+v", got)
	}
	o := got.Options
	if *o.SyncTimeout != d || *o.QueueCap != cap || *o.Heartbeat != hb || *o.Replay != replay {
		t.Fatalf("options = %+v", o)
	}
	if !reflect.DeepEqual(o.Canned, a.Options.Canned) {
		t.Fatalf("canned = %v", o.Canned)
	}
	// Absent fields stay absent; an empty canned table is present and empty.
	empty := DecodeOptions(EncodeOptions(Options{Canned: map[string]string{}}))
	if empty.SyncTimeout != nil || empty.Canned == nil || len(empty.Canned) != 0 {
		t.Fatalf("empty table = %+v", empty)
	}
	if none := DecodeOptions(EncodeOptions(Options{})); none.Canned != nil {
		t.Fatalf("no options should decode to no canned table: %+v", none)
	}
}

// TestUnknownOptionTagSkipped is the other half of the compatibility rule.
func TestUnknownOptionTagSkipped(t *testing.T) {
	d := 10 * time.Millisecond
	known := EncodeOptions(Options{SyncTimeout: &d})
	var w writer
	w.u16(0x7fff)
	w.u32(3)
	w.b = append(w.b, 1, 2, 3)
	unknown := w.b
	o := DecodeOptions(append(unknown, known...))
	if o.SyncTimeout == nil || *o.SyncTimeout != d {
		t.Fatalf("known tag lost after unknown one: %+v", o)
	}
	// A truncated trailing tag ends the list without losing what came before.
	o = DecodeOptions(append(known, 0x03, 0x00, 0xff))
	if o.SyncTimeout == nil || *o.SyncTimeout != d {
		t.Fatalf("truncated tail lost earlier tag: %+v", o)
	}
}

func TestPayloadRoundTrips(t *testing.T) {
	s, err := DecodeString(EncodeString("POS\tSentry\t[0,0,0]~"))
	if err != nil || s != "POS\tSentry\t[0,0,0]~" {
		t.Fatalf("string = %q, %v", s, err)
	}
	if _, err := DecodeString([]byte{9, 0, 0, 0, 'a'}); !errors.Is(err, ErrShortPayload) {
		t.Fatalf("short string: %v", err)
	}
	a, err := DecodeArgs(EncodeArgs(Args{Function: "fn", Argv: []string{"1", "[2,3]", ""}}))
	if err != nil || a.Function != "fn" || !reflect.DeepEqual(a.Argv, []string{"1", "[2,3]", ""}) {
		t.Fatalf("args = %+v, %v", a, err)
	}
	c, err := DecodeCallback(EncodeCallback(Callback{"task_force_radio_pipe", "speakers", "[1,2]"}))
	if err != nil || c != (Callback{"task_force_radio_pipe", "speakers", "[1,2]"}) {
		t.Fatalf("callback = %+v, %v", c, err)
	}
	cr, err := DecodeCallbackResult(EncodeCallbackResult(CallbackResult{CbSeq: 9, RC: -1}))
	if err != nil || cr != (CallbackResult{CbSeq: 9, RC: -1}) {
		t.Fatalf("callback result = %+v, %v", cr, err)
	}
}

func FuzzUnmarshal(f *testing.F) {
	hello, _ := Marshal(Frame{Type: TypeHello, Payload: EncodeHello(Hello{Proto: 1, Version: "x"})})
	f.Add(hello)
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		fr, err := Unmarshal(b)
		if err != nil {
			return
		}
		// Every payload decoder must survive any bytes.
		DecodeHello(fr.Payload)
		DecodeHelloAck(fr.Payload)
		DecodeOptions(fr.Payload)
		DecodeString(fr.Payload)
		DecodeReply(fr.Payload)
		DecodeArgs(fr.Payload)
		DecodeCallback(fr.Payload)
		DecodeCallbackResult(fr.Payload)
	})
}
