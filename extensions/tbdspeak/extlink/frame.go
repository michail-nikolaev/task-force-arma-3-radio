package extlink

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Proto is the link protocol version this package implements.
const Proto uint16 = 1

// Magic opens every Hello payload, so a stray connection that is not a
// TBDSpeak extension — a port scanner, some other program's WebSocket — is
// recognised and dropped on its first frame. It is not authentication:
// anything that knows the protocol can send it.
const Magic = "TBDL"

// DefaultPort is the port the DLL dials and the client listens on unless
// configured otherwise: the HTTP game API's 9876, plus one.
const DefaultPort = 9877

// Path is the HTTP path of the link's WebSocket endpoint: the DLL dials
// ws://<host>:<port>/extlink.
const Path = "/extlink"

// Type is a frame's kind. DLL → client types have the high bit clear, client
// → DLL types have it set.
type Type uint8

// Frame types.
const (
	TypeHello          Type = 0x01
	TypeAsync          Type = 0x02
	TypeRequest        Type = 0x03
	TypeArgs           Type = 0x04
	TypeCallbackResult Type = 0x05
	TypePing           Type = 0x06

	TypeHelloAck   Type = 0x81
	TypeReply      Type = 0x82
	TypeSetOptions Type = 0x83
	TypeCallback   Type = 0x84
	TypeBye        Type = 0x85
	TypePong       Type = 0x86
)

func (t Type) String() string {
	switch t {
	case TypeHello:
		return "hello"
	case TypeAsync:
		return "async"
	case TypeRequest:
		return "request"
	case TypeArgs:
		return "args"
	case TypeCallbackResult:
		return "callback-result"
	case TypePing:
		return "ping"
	case TypeHelloAck:
		return "hello-ack"
	case TypeReply:
		return "reply"
	case TypeSetOptions:
		return "set-options"
	case TypeCallback:
		return "callback"
	case TypeBye:
		return "bye"
	case TypePong:
		return "pong"
	default:
		return fmt.Sprintf("type-0x%02x", uint8(t))
	}
}

// Frame flags.
const (
	// FlagReplay marks a DLL → client frame re-sent from the DLL's per-verb
	// cache after a (re)connect. The input is real but not fresh: the client
	// decides per verb whether to act on it.
	FlagReplay uint8 = 1 << 0
)

// headerSize is the fixed part of every message, ahead of the payload.
const headerSize = 1 + 1 + 2 + 4 + 8

// MaxPayload is the largest payload a message can carry: MaxFrame less the
// header. A sender checks against it before queueing, so that something too
// large is refused where it was asked for rather than at the socket.
const MaxPayload = MaxFrame - headerSize

// MaxFrame bounds a message, header and payload together; both sides set it as
// their WebSocket read limit. Arma's callExtension input is at most a few
// kilobytes in practice (TFAR batches radio towers 50 at a time to stay under
// the limit), so anything near this is a corrupt or hostile peer.
const MaxFrame = 1 << 20

// Frame is one unit on the wire: one WebSocket binary message. Payload is the
// type-specific body, raw; the payload codecs in payload.go build and read it.
type Frame struct {
	Type    Type
	Flags   uint8
	Seq     uint32
	TS      uint64 // sender's monotonic nanoseconds
	Payload []byte
}

// ErrFrameTooLarge is returned by Marshal and Unmarshal for a message above
// MaxFrame.
var ErrFrameTooLarge = errors.New("extlink: frame exceeds MaxFrame")

// ErrFrameTooShort is returned by Unmarshal for a message that cannot hold the
// header.
var ErrFrameTooShort = errors.New("extlink: frame shorter than its header")

// Marshal builds f's message: the header, then the payload.
func Marshal(f Frame) ([]byte, error) {
	if len(f.Payload) > MaxPayload {
		return nil, ErrFrameTooLarge
	}
	buf := make([]byte, headerSize+len(f.Payload))
	buf[0] = uint8(f.Type)
	buf[1] = f.Flags
	binary.LittleEndian.PutUint16(buf[2:], 0)
	binary.LittleEndian.PutUint32(buf[4:], f.Seq)
	binary.LittleEndian.PutUint64(buf[8:], f.TS)
	copy(buf[headerSize:], f.Payload)
	return buf, nil
}

// Unmarshal reads the frame one message carries. The payload aliases b.
func Unmarshal(b []byte) (Frame, error) {
	if len(b) > MaxFrame {
		return Frame{}, ErrFrameTooLarge
	}
	if len(b) < headerSize {
		return Frame{}, ErrFrameTooShort
	}
	f := Frame{
		Type:  Type(b[0]),
		Flags: b[1],
		// b[2:4] is reserved and ignored.
		Seq: binary.LittleEndian.Uint32(b[4:]),
		TS:  binary.LittleEndian.Uint64(b[8:]),
	}
	if len(b) > headerSize {
		f.Payload = b[headerSize:]
	}
	return f, nil
}
