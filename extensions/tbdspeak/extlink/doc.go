// Package extlink is the wire codec of the extension link: the connection
// between the Arma 3 extension DLL (arma/tfar) and the TBDSpeak client.
//
// The DLL is a dumb bridge. It forwards every callExtension string Arma hands
// it, verbatim, and returns whatever the client answers; it parses nothing.
// That is what lets TFAR support live entirely in the client and evolve
// without a rebuild of the DLL — every DLL build needs a BattlEye whitelist
// pass, so the DLL is built to never need one again. This package is the one
// piece of code the two sides share, and it is kept free of dependencies so
// the DLL module can import it without dragging the client's into its build.
//
// # Transport
//
// A WebSocket. The client serves ws://127.0.0.1:<link port>/extlink (Path;
// port 9877 unless configured otherwise); the DLL dials it, sends HELLO, and
// keeps the connection for as long as Arma runs, reconnecting with backoff
// whenever it drops. There is no authentication and no origin check, by
// decision: anything that can reach the port and speak the protocol is
// accepted, including a web page, and a valid HELLO replaces the connection
// before it.
//
// # Framing
//
// One frame per WebSocket binary message; the message boundary is the frame
// boundary, so there is no length field. Every frame is, little-endian:
//
//	u8  type       see the Type constants
//	u8  flags      FlagReplay: a DLL→client frame re-sent from the DLL's
//	               per-verb cache after a (re)connect, not fresh input
//	u16 reserved   0; receivers ignore it
//	u32 seq        per sender, one per frame sent
//	u64 ts_ns      the sender's monotonic clock in nanoseconds; diagnostics
//	               only, never compared across the two sides
//	[]  payload    per type
//
// Strings inside payloads are u32 length + bytes, uninterpreted. Lists are u16
// count + elements. A message longer than MaxFrame is a protocol error and the
// receiver closes the connection; one shorter than the header is skipped, and
// so is a text message.
//
// # Frames, DLL → client
//
//	Hello           magic "TBDL", u16 proto, u16 minProto, string dllVersion,
//	                u32 caps. The first frame on every connection.
//	Async           string input. A callExtension string Arma marked as
//	                fire-and-forget (it ended in '~'). The DLL has already
//	                answered Arma from its canned-reply table; never replied to.
//	Request         string input. A callExtension string Arma is blocking on.
//	                The client MUST answer with a Reply carrying this seq, and
//	                promptly: the DLL holds Arma's thread until it arrives or
//	                its sync timeout passes.
//	Args            string function, list argv: an RVExtensionArgs call.
//	                Answered like Request; the reply string goes to Arma.
//	CallbackResult  u32 cbSeq, i32 rc: what Arma's callback returned for a
//	                Callback frame, -1 when no callback is registered.
//	Ping            empty; the DLL's liveness probe when idle.
//
// # Frames, client → DLL
//
//	HelloAck    u16 proto, string clientVersion, options. The client's answer
//	            to Hello; proto is the version it will speak, never above the
//	            DLL's.
//	Reply       u32 reqSeq, string reply. The answer to a Request or Args.
//	SetOptions  options. Replaces the fields it carries; see Options.
//	Callback    string name, string function, string data. Delivered to Arma
//	            through the callback the extension registered
//	            (RVExtensionRegisterCallback), from any thread.
//	Bye         empty; the client is closing on purpose (a restart). The DLL
//	            reconnects as it would after any drop.
//	Pong        empty.
//
// # Options
//
// A TLV list: u16 tag, u32 length, value; unknown tags are skipped.
//
//	1  syncTimeoutMs   u32   how long the DLL holds Arma's thread for a Reply
//	                         (default 100)
//	2  canned          list of (string verb, string reply): the reply the DLL
//	                         gives Arma at once for an Async input whose first
//	                         tab-separated field is verb. Whole-table replace;
//	                         an empty list means every Async is answered "OK".
//	3  queueCap        u32   how many frames the DLL buffers while the client
//	                         is slow (default 512); beyond it the oldest are
//	                         dropped
//	4  heartbeatMs     u32   Ping interval while idle, 0 for none
//	5  replayOnConnect u8    whether the DLL re-sends its per-verb last-frame
//	                         cache after connecting (default 1)
//
// # Compatibility
//
// This protocol is frozen: the DLL that speaks version 1 of it is meant to be
// the last DLL ever built, so every change has to be one it already tolerates.
// Both sides skip frame types they do not know and text messages, ignore option
// tags they do not know, ignore payload bytes past what they read, and ignore
// the reserved header field. The DLL never rejects a proto number; the client adapts to the
// DLL's. New behaviour is added on the client side, or through new option tags
// the DLL can ignore. The proto number is bumped only for a change an old DLL
// could not survive — which is to say, not.
package extlink
