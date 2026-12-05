package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionIdentityIsDurableBeforeInstallAndUsedForCleanup(t *testing.T) {
	m := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	token := ""
	m.invoke = func(s session, action string) (result, error) {
		switch action {
		case "status":
			return result{}, nil
		case "install":
			var recorded session
			raw, err := os.ReadFile(m.record())
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &recorded); err != nil {
				t.Fatal(err)
			}
			if s.Schema != 2 || len(s.Token) != 32 || recorded.Token != s.Token {
				t.Fatalf("missing durable identity: %+v", recorded)
			}
			token = s.Token
			cancel()
			return result{Namespace: strings.Repeat("a", 64), Generation: 7}, nil
		case "remove":
			if s.Token != token || s.Generation != 7 || s.Namespace != strings.Repeat("a", 64) {
				t.Fatalf("cleanup lost identity: %+v", s)
			}
			return result{}, nil
		}
		t.Fatal(action)
		return result{}, nil
	}
	if err := m.serve(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPatchRejectsAnotherSessionAndPreservesAgentFailureDetail(t *testing.T) {
	m := fixture(t)
	folder := filepath.Join(m.root, "bin/2995")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	s := session{PID: 123, Start: "99", Firmware: "2995", Schema: 2, Token: strings.Repeat("a", 32), Namespace: strings.Repeat("b", 64), Generation: 3}
	reply := result{OK: true, Action: "remove", State: "ORIGINAL", Runtime: "123@fixture", StartMS: 1, Protocol: 1, Token: s.Token, Namespace: s.Namespace, Generation: 3}
	for _, tc := range []struct {
		name   string
		edit   func(*result)
		reject bool
	}{
		{"valid", func(*result) {}, false},
		{"other owner", func(r *result) { r.Token = strings.Repeat("c", 32) }, true},
		{"other generation", func(r *result) { r.Generation++ }, true},
		{"other build", func(r *result) { r.Namespace = strings.Repeat("c", 64) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := reply
			tc.edit(&value)
			raw, _ := json.Marshal(value)
			if err := os.WriteFile(filepath.Join(folder, "daynight-patch"), []byte("#!/bin/sh\nprintf '%s\\n' '"+string(raw)+"'\n"), 0700); err != nil {
				t.Fatal(err)
			}
			_, err := m.patch(s, "remove")
			if (err != nil) != tc.reject {
				t.Fatalf("ownership result: %v", err)
			}
		})
	}
	reply.OK = false
	reply.Detail = "CLEANUP_INCOMPLETE: navigation callback still owned"
	raw, _ := json.Marshal(reply)
	if err := os.WriteFile(filepath.Join(folder, "daynight-patch"), []byte("#!/bin/sh\nprintf '%s\\n' '"+string(raw)+"'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	_, err := m.patch(s, "remove")
	if err == nil || !strings.Contains(err.Error(), reply.Detail) {
		t.Fatalf("agent detail hidden: %v", err)
	}
}

func TestUnknownSessionSchemaRetainsRecoveryRecord(t *testing.T) {
	m := fixture(t)
	raw, _ := json.Marshal(session{PID: 123, Start: "99", Firmware: "2995", Schema: 3, Token: strings.Repeat("a", 32)})
	if err := os.WriteFile(m.record(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	m.invoke = func(session, string) (result, error) { return result{}, errors.New("must not invoke patch") }
	if err := m.cleanup(); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.record()); err != nil {
		t.Fatal("recovery record removed", err)
	}
}

func TestBootIdentityMismatchDoesNotTouchAnotherJVM(t *testing.T) {
	m := fixture(t)
	path := filepath.Join(m.proc, "sys/kernel/random")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "boot_id"), []byte("new-boot\n"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(session{PID: 123, Start: "99", Firmware: "2995", Schema: 2, Token: strings.Repeat("a", 32), BootID: "old-boot"})
	if err := os.WriteFile(m.record(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	m.invoke = func(session, string) (result, error) { t.Fatal("touched another boot"); return result{}, nil }
	if err := m.cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.record()); !os.IsNotExist(err) {
		t.Fatal("stale boot record retained", err)
	}
}
