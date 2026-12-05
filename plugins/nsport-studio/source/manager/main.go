// SPDX-License-Identifier: GPL-3.0-only
// BetterMEB manager: owns the exact child audio backend, native enable edge,
// and a reversible HMI session. No factory file modification or automatic sound.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type nativeConfig struct {
	Native bool `json:"nativeui"`
}

func readNative(path string) (bool, error) {
	f, e := os.Open(path)
	if e != nil {
		return false, e
	}
	defer f.Close()
	var c nativeConfig
	d := json.NewDecoder(io.LimitReader(f, 65536))
	if e = d.Decode(&c); e != nil {
		return false, e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return false, fmt.Errorf("invalid config tail")
	}
	return c.Native, nil
}

type edge struct{ last bool }

func (e *edge) update(v bool) (on, off bool) {
	on = v && !e.last
	off = !v && e.last
	e.last = v
	return
}
func ticks(pid int) (string, error) {
	b, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if e != nil {
		return "", e
	}
	i := strings.LastIndexByte(string(b), ')')
	if i < 0 {
		return "", fmt.Errorf("bad process stat")
	}
	v := strings.Fields(string(b[i+1:]))
	if len(v) < 20 || v[0] == "Z" {
		return "", fmt.Errorf("process gone")
	}
	return v[19], nil
}
func status(tmp, s string) {
	p := filepath.Join(tmp, "native.status")
	if e := os.WriteFile(p+".new", []byte(s+"\n"), 0600); e == nil {
		_ = os.Rename(p+".new", p)
	}
}
func invoke(root, verb string, pid int, start string) error {
	args := []string{filepath.Join(root, "native-control.sh"), verb}
	if verb == "start" {
		args = append(args, "PARKED")
	}
	c := exec.Command("/bin/sh", args...)
	c.Env = append(os.Environ(), "NSPORT_BACKEND_PID="+strconv.Itoa(pid), "NSPORT_BACKEND_START="+start)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
func serve() error {
	root, tmp, config := os.Getenv("PLUGIN_DIR"), os.Getenv("PLUGIN_TMP_DIR"), os.Getenv("PLUGIN_CONFIG")
	if os.Getenv("PLUGIN_ID") != "nsport-studio" || !filepath.IsAbs(root) || !filepath.IsAbs(tmp) || !filepath.IsAbs(config) {
		return fmt.Errorf("BetterMEB context required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if e := invoke(root, "stop", 0, ""); e != nil {
		status(tmp, "FAILED: retained native session cleanup")
		return e
	}
	initial, e := readNative(config)
	if e != nil {
		return e
	}
	ed := edge{last: initial}
	status(tmp, "OFF: toggle nativeui OFF then ON while parked")
	child := exec.Command(filepath.Join(root, "nsport-studio"), "--controller")
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	if e = child.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	pid := child.Process.Pid
	start, e := ticks(pid)
	if e != nil {
		_ = child.Process.Kill()
		<-done
		return e
	}
	// On normal termination, close our native view before the supervisor's fallback cleanup.
	defer func() {
		if e := invoke(root, "stop", 0, ""); e != nil {
			status(tmp, "FAILED: native cleanup requires retry")
		} else {
			status(tmp, "OFF")
		}
	}()
	t := time.NewTicker(600 * time.Millisecond)
	defer t.Stop()
	active := false
	for {
		select {
		case e = <-done:
			return e
		case <-ctx.Done():
			_ = child.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				_ = child.Process.Kill()
				<-done
			}
			return nil
		case <-t.C:
			v, err := readNative(config)
			if err != nil {
				if active {
					if e := invoke(root, "stop", 0, ""); e == nil {
						active = false
					}
					status(tmp, "FAILED: invalid config; native cleanup attempted")
				}
				continue
			}
			on, off := ed.update(v)
			if off {
				if e := invoke(root, "stop", 0, ""); e != nil {
					status(tmp, "FAILED: native cleanup")
				} else {
					active = false
					status(tmp, "OFF")
				}
			}
			if on {
				if ctx.Err() != nil {
					continue
				}
				status(tmp, "REGISTERING")
				if e := invoke(root, "start", pid, start); e != nil {
					status(tmp, "FAILED: native attach; toggle OFF before retry")
					active = true
				} else {
					active = true
					status(tmp, "REGISTERED")
				}
			}
		}
	}
}
func main() {
	if e := serve(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
