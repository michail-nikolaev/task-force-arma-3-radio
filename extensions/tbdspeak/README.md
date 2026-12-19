# tbdspeak_bridge

TFAR's Arma 3 extension for [TBDSpeak](https://tbdspeak.com), shipped next to
`task_force_radio_pipe` and used when the **Voice backend** addon setting is
TBDSpeak. With TeamSpeak selected the addon never calls it, so Arma never loads
it.

It is a dumb bridge. The addon hands it the same strings it would hand the
TeamSpeak extension; it forwards them verbatim to the player's TBDSpeak client
over a WebSocket and returns what the client answers. What the strings mean is
the client's business.

- `bridge/`: the DLL (Go, cgo)
- `extlink/`: the wire codec, documented in `extlink/doc.go`. The TBDSpeak client
  has the same package, and the protocol is frozen.

## Calls

```sqf
"tbdspeak_bridge" callExtension ["setEndpoint", ["127.0.0.1", 9877]];
```

says where the client listens and starts connecting to it. It returns
`["OK", 0, 0]`, or `ERR ...` with return code 1 for an address or port that
cannot be used, which keeps the previous one. The DLL handles this call itself.
`TFAR_fnc_applyVoiceBackend` makes it from the player's settings. Repeating the
same endpoint does nothing; a new one reconnects at once. Without it the DLL uses
`127.0.0.1:9877`.

| Call | Connected | Not connected |
|---|---|---|
| a string ending in `~` | queued, answered at once with `OK` or the reply the client chose for that verb | `Not connected to TBDSpeak` |
| any other string | waits for the client, 100 ms unless it asks for another wait, never over 250 ms | `Not connected to TBDSpeak` |
| any other `callExtension` array | same as above | `Not connected to TBDSpeak` |

A client that stops answering is disconnected rather than allowed to stall the
game. After a reconnect the last `~` string of each verb is sent again.

The link has no encryption or authentication. The address is a client-side
setting that a server cannot override, but a mission script can make the call
above like any other.

## Log

`%LOCALAPPDATA%\Arma 3\tbdspeak_bridge.log`, next to Arma's RPT files, rewritten
for each game session. It has the version, the endpoint, connects, disconnects
and unanswered calls.

## Build

Needs Go and a MinGW-w64 gcc (MSYS2). CMake builds it with the other extension
when it finds both; set `TFAR_GO_EXECUTABLE` and `TFAR_CGO_CC` to choose them, or
`TFAR_BUILD_TBDSPEAK=OFF` to leave it out. By hand, from `bridge/`:

```sh
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false \
  -buildmode=c-shared -ldflags "-s -w -buildid=" -o tbdspeak_bridge_x64.dll .
```

Tests: `go test ./...` in `bridge/` and in `extlink/`.

Every distinct binary has to be whitelisted by BattlEye before protected servers
load it. Change this code only when there is a reason to, bump `buildVersion` in
`bridge/version.go` when you do, and keep the build flags as they are: they make
the same source on the same toolchain give the same bytes.

## Licence

Covered by the repository's [LICENSE.md](../../LICENSE.md). Third-party parts are
listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
