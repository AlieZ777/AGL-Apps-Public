package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEdge(t *testing.T) {
	e := edge{last: true}
	if a, b := e.update(true); a || b {
		t.Fatal("saved true must not attach")
	}
	if a, b := e.update(false); a || !b {
		t.Fatal("off edge")
	}
	if a, b := e.update(true); !a || b {
		t.Fatal("on edge")
	}
	if a, b := e.update(true); a || b {
		t.Fatal("no repeat")
	}
}
func TestConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	for _, x := range []struct {
		s      string
		v, bad bool
	}{{`{}`, false, false}, {`{"nativeui":true,"gain":46}`, true, false}, {`{"nativeui":false}`, false, false}, {`{"nativeui":"true"}`, false, true}, {`{"nativeui":true} {}`, false, true}} {
		os.WriteFile(p, []byte(x.s), 0600)
		v, e := readNative(p)
		if (e != nil) != x.bad || (!x.bad && v != x.v) {
			t.Fatal(x, v, e)
		}
	}
}
func TestIdentity(t *testing.T) {
	if x, e := ticks(os.Getpid()); e != nil || x == "" {
		t.Fatal(x, e)
	}
	if _, e := ticks(0); e == nil {
		t.Fatal("unknown accepted")
	}
}
