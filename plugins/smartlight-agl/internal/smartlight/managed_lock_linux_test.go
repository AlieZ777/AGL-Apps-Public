package smartlight

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestManagedStartupAfterKilledMonitor(t *testing.T) {
	f := newFixture(t)
	f.configure(func(f *fixture) { f.active = false })
	stateDir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	owner := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestManagedLockProcess$")
	owner.Env = append(os.Environ(), "SMARTLIGHT_TEST_STATE_DIR="+stateDir)
	ready, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	owner.Stderr = os.Stderr
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = owner.Process.Kill()
		_ = owner.Wait()
	}()
	signal := make([]byte, 1)
	if _, err := io.ReadFull(ready, signal); err != nil || signal[0] != 'R' {
		t.Fatalf("lock owner did not start: %q %v", signal, err)
	}

	args := []string{"carplay", "--apply", "--recover-state", "--state-dir", stateDir, "--iterations", "1",
		"--adaptive-follow=false", "--base", f.server.URL + "/smartlight/", "--nav-registry", f.server.URL + "/registry/"}
	var output bytes.Buffer
	if code := Run(ctx, args, &output, io.Discard); code == 0 || !strings.Contains(output.String(), "already holds") {
		t.Fatalf("second monitor entered an active state directory: exit %d, %s", code, &output)
	}

	manager := &RequestManager{Client: f.client(t), Apply: true}
	pending := filepath.Join(stateDir, "carplay-owned.json")
	if ok, err := manager.Start(ctx, Selector{Direction: "left"}, pending); !ok || err != nil {
		t.Fatalf("create fixture request: %t %v", ok, err)
	}
	uncertain := filepath.Join(stateDir, "carplay-unknown.json")
	if err := WriteState(uncertain, &State{Kind: "smartlight-short-request-v2", Phase: "creating"}, true); err != nil {
		t.Fatal(err)
	}
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	if _, err := os.Stat(filepath.Join(stateDir, "carplay-monitor.lock")); err != nil {
		t.Fatalf("interrupt did not leave the old marker: %v", err)
	}

	output.Reset()
	if code := Run(ctx, append(append([]string(nil), args...), "--apply=false"), &output, io.Discard); code != 0 || len(f.snapshot().writes) != 1 {
		t.Fatalf("dry-run touched interrupted requests: exit %d, %s", code, &output)
	}

	f.configure(func(f *fixture) { f.deleteError = true })
	output.Reset()
	if code := Run(ctx, args, &output, io.Discard); code != 78 || strings.Contains(output.String(), "carplay_started") {
		t.Fatalf("monitor started without successful cleanup: exit %d, %s", code, &output)
	}
	if _, err := os.Stat(pending); err != nil {
		t.Fatalf("failed cleanup lost the request record: %v", err)
	}

	f.configure(func(f *fixture) { f.deleteError = false })
	output.Reset()
	if code := Run(ctx, args, &output, io.Discard); code != 0 || !strings.Contains(output.String(), "carplay_started") {
		t.Fatalf("restart did not recover: exit %d, %s", code, &output)
	}
	f.assertBaseline(t)
	wantWrites := []string{"POST /smartlight/queuedpurposes/created-1", "DELETE_FAILED /smartlight/queuedpurposes/created-1", "DELETE /smartlight/queuedpurposes/created-1"}
	if got := f.snapshot().writes; !reflect.DeepEqual(got, wantWrites) {
		t.Fatalf("unexpected queue writes: %v", got)
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recovered record remains: %v", err)
	}
	archives, err := filepath.Glob(filepath.Join(stateDir, "ignored-post-*.json"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("uncertain state not archived: %v %v", archives, err)
	}
}

func TestManagedLockProcess(t *testing.T) {
	stateDir := os.Getenv("SMARTLIGHT_TEST_STATE_DIR")
	if stateDir == "" {
		return
	}
	dir, err := openStateDirectory(stateDir, true, func(string, *State) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	_, _ = os.Stdout.WriteString("R")
	time.Sleep(time.Minute)
}
