package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) *manager {
	t.Helper()
	root := t.TempDir()
	m := &manager{root: root, data: filepath.Join(root, "data"), tmp: filepath.Join(root, "runtime"), proc: filepath.Join(root, "proc")}
	for _, path := range []string{m.data, m.tmp, filepath.Join(m.proc, "123/root/vw/hmi/Resources/skin1")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(m.proc, "123/cmdline"), []byte("/opt/java/bin/java\x00de.vw.mib.MIBMain\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	setStart(t, m, "99")
	jar := []byte("fixture original viewhandler")
	if err := os.WriteFile(filepath.Join(m.proc, "123/root/vw/hmi/Resources/skin1/viewhandler.jar"), jar, 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(jar)
	m.firmware = map[string]string{"2995": hex.EncodeToString(hash[:])}
	return m
}

func setStart(t *testing.T, m *manager, ticks string) {
	t.Helper()
	fields := strings.Fields(strings.Repeat("0 ", 20))
	fields[19] = ticks
	if err := os.WriteFile(filepath.Join(m.proc, "123/stat"), []byte("123 (java worker) "+strings.Join(fields, " ")), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestOwnedLifecycleAndFirmwareGate(t *testing.T) {
	m := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var actions []string
	m.invoke = func(s session, action string) (result, error) {
		if s.PID != 123 || s.Start != "99" || s.Firmware != "2995" {
			t.Fatalf("wrong selection: %+v", s)
		}
		actions = append(actions, action)
		if action == "install" {
			cancel()
		}
		return result{Installed: action == "install"}, nil
	}
	if err := m.serve(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Join(actions, ",") != "status,install,remove" {
		t.Fatal(actions)
	}
	if _, err := os.Stat(m.record()); !os.IsNotExist(err) {
		t.Fatal("session survived cleanup")
	}
	if _, err := os.Stat(filepath.Join(m.tmp, "ready")); !os.IsNotExist(err) {
		t.Fatal("stopped install published readiness")
	}
	status, _ := os.ReadFile(filepath.Join(m.tmp, "cleanup.status"))
	if string(status) != "CLEAN\n" {
		t.Fatal(string(status))
	}
	m.firmware = map[string]string{"2995": strings.Repeat("0", 64)}
	if _, err := m.discover(); err == nil {
		t.Fatal("unknown firmware accepted")
	}
}

func TestUnmanagedPatchIsNotRemoved(t *testing.T) {
	m := fixture(t)
	var actions []string
	m.invoke = func(_ session, action string) (result, error) {
		actions = append(actions, action)
		return result{Installed: true}, nil
	}
	if err := m.serve(context.Background()); err == nil {
		t.Fatal("unmanaged patch accepted")
	}
	if strings.Join(actions, ",") != "status" {
		t.Fatalf("modified unmanaged patch: %v", actions)
	}
}

func TestFailedRemovePreservesRecoveryRecord(t *testing.T) {
	m := fixture(t)
	s := session{PID: 123, Start: "99", Firmware: "2995"}
	data, _ := json.Marshal(s)
	if err := os.WriteFile(m.record(), data, 0600); err != nil {
		t.Fatal(err)
	}
	m.invoke = func(_ session, action string) (result, error) {
		if action != "remove" {
			t.Fatal(action)
		}
		return result{}, errors.New("recovery pending")
	}
	if err := m.cleanup(); err == nil {
		t.Fatal("cleanup failure hidden")
	}
	if _, err := os.Stat(m.record()); err != nil {
		t.Fatal("lost recovery record")
	}
	status, _ := os.ReadFile(filepath.Join(m.tmp, "cleanup.status"))
	if !strings.HasPrefix(string(status), "FAILED:") {
		t.Fatal(string(status))
	}
}

func TestPIDReuseDoesNotTouchNewJVM(t *testing.T) {
	m := fixture(t)
	data, _ := json.Marshal(session{PID: 123, Start: "98", Firmware: "2995"})
	if err := os.WriteFile(m.record(), data, 0600); err != nil {
		t.Fatal(err)
	}
	m.invoke = func(session, string) (result, error) { t.Fatal("touched reused PID"); return result{}, nil }
	if err := m.cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.record()); !os.IsNotExist(err) {
		t.Fatal("old session retained")
	}
}

func TestAmbiguousHMIAndCorruptRecordAreRejected(t *testing.T) {
	m := fixture(t)
	if err := os.Mkdir(filepath.Join(m.proc, "124"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stat", "cmdline"} {
		data, err := os.ReadFile(filepath.Join(m.proc, "123", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(m.proc, "124", name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.discover(); err == nil {
		t.Fatal("ambiguous HMI accepted")
	}
	data, _ := json.Marshal(session{PID: 123, Start: "corrupt", Firmware: "2995"})
	if err := os.WriteFile(m.record(), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.cleanup(); err == nil {
		t.Fatal("corrupt ownership record treated as clean")
	}
}

func TestFailedInstallIsRolledBack(t *testing.T) {
	m := fixture(t)
	var actions []string
	m.invoke = func(_ session, action string) (result, error) {
		actions = append(actions, action)
		if action == "install" {
			return result{}, errors.New("installation failed")
		}
		return result{}, nil
	}
	if err := m.serve(context.Background()); err == nil {
		t.Fatal("failed install accepted")
	}
	if strings.Join(actions, ",") != "status,install,remove" {
		t.Fatal(actions)
	}
	if _, err := os.Stat(m.record()); !os.IsNotExist(err) {
		t.Fatal("rolled-back install retained session")
	}
}

func TestReadinessIsPublishedOnlyWhileRunning(t *testing.T) {
	m := fixture(t)
	m.invoke = func(_ session, action string) (result, error) { return result{Installed: action == "install"}, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- m.serve(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if data, err := os.ReadFile(filepath.Join(m.tmp, "ready")); err == nil {
			if !strings.Contains(string(data), "pid=123 firmware=2995 start_ticks=99") {
				t.Fatal(string(data))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("readiness not published")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.tmp, "ready")); !os.IsNotExist(err) {
		t.Fatal("readiness survived stop")
	}
}

func TestPatchResultsMustMatchOperationAndJVM(t *testing.T) {
	m := fixture(t)
	folder := filepath.Join(m.root, "bin/2995")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	valid := result{OK: true, Action: "status", State: "ORIGINAL", Runtime: "123@fixture", StartMS: 1}
	for _, tc := range []struct {
		name     string
		change   func(*result)
		rejected bool
	}{
		{"valid", func(*result) {}, false},
		{"wrong JVM", func(r *result) { r.Runtime = "124@fixture" }, true},
		{"wrong action", func(r *result) { r.Action = "install" }, true},
		{"partial transition", func(r *result) { r.State = "INSTALLING" }, true},
		{"missing identity", func(r *result) { r.StartMS = 0 }, true},
		{"inconsistent state", func(r *result) { r.Installed = true }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := valid
			tc.change(&reply)
			raw, _ := json.Marshal(reply)
			script := "#!/bin/sh\nprintf '%s\\n' '" + string(raw) + "' 'Verified same JVM; fixture only.'\n"
			if err := os.WriteFile(filepath.Join(folder, "daynight-patch"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			_, err := m.patch(session{PID: 123, Start: "99", Firmware: "2995"}, "status")
			if (err != nil) != tc.rejected {
				t.Fatalf("result validation: %v", err)
			}
		})
	}
}
