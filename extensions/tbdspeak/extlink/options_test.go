package extlink

import (
	"testing"
	"time"
)

func TestOptionsClamped(t *testing.T) {
	huge := 1 << 31
	tiny := 1
	long := 49 * 24 * time.Hour
	short := time.Nanosecond
	off := time.Duration(0)
	o := Options{SyncTimeout: &long, QueueCap: &huge, Heartbeat: &long}.Clamped()
	if *o.SyncTimeout != MaxSyncTimeout || *o.QueueCap != MaxQueueCap || *o.Heartbeat != MaxHeartbeat {
		t.Fatalf("upper bounds not applied: %v %d %v", *o.SyncTimeout, *o.QueueCap, *o.Heartbeat)
	}
	o = Options{SyncTimeout: &short, QueueCap: &tiny, Heartbeat: &short}.Clamped()
	if *o.SyncTimeout != MinSyncTimeout || *o.QueueCap != MinQueueCap || *o.Heartbeat != MinHeartbeat {
		t.Fatalf("lower bounds not applied: %v %d %v", *o.SyncTimeout, *o.QueueCap, *o.Heartbeat)
	}
	// Unset stays unset, and a heartbeat of 0 still means off.
	o = Options{Heartbeat: &off}.Clamped()
	if o.SyncTimeout != nil || o.QueueCap != nil || *o.Heartbeat != 0 {
		t.Fatalf("unset or off fields changed: %+v", o)
	}
	// The wire decoder hands absurd values through unchanged; the clamp is
	// the receiver's job, so a DLL built against this package applies it.
	d := DecodeOptions(EncodeOptions(Options{QueueCap: &huge}))
	if *d.QueueCap != huge {
		t.Fatalf("decoder clamped on its own: %d", *d.QueueCap)
	}
}
