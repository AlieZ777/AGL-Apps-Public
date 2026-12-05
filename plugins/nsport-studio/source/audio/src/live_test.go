//go:build !windows

// Paired with live.go: these tests exercise the Linux-only live PCM path.

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

func TestFreshPCM(t *testing.T) {
	e, err := load("../sounds", .05)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	o := observation{Sample: Sample{Valid: true, Unit: "kWhPer100Km", Value: 30}, LoadProxy: 30, Render: true, received: now}
	b := renderFresh(e, o, now)
	if len(b) != chunk*4 || bytes.Equal(b, make([]byte, len(b))) {
		t.Fatal("missing PCM")
	}
	for _, c := range []observation{{}, {Sample: o.Sample, LoadProxy: 30, Render: true, received: now.Add(-2 * time.Second)}, {Sample: Sample{Valid: false}, Render: true, received: now}, {Sample: o.Sample, Render: false, received: now}} {
		b = renderFresh(e, c, now)
		if !bytes.Equal(b, make([]byte, len(b))) {
			t.Fatal("invalid not silent")
		}
	}
}
func TestTimedStream(t *testing.T) {
	e, err := load("../sounds", .05)
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan observation, 1)
	ch <- observation{Sample: Sample{Valid: true, Unit: "kWhPer100Km"}, LoadProxy: 50, Render: true, received: time.Now()}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	var b bytes.Buffer
	if err = livePCM(ctx, e, ch, &b); err != nil {
		t.Fatal(err)
	}
	if b.Len() < 2*chunk*4 || b.Len() > 4*chunk*4 || bytes.Equal(b.Bytes(), make([]byte, b.Len())) {
		t.Fatal(b.Len())
	}
}

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }
func TestShortWrite(t *testing.T) {
	e, err := load("../sounds", .05)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err = livePCM(ctx, e, make(chan observation), shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}
