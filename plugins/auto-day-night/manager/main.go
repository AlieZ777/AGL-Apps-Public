// Own one runtime Attach session without replacing factory files or restarting HMI.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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

type session struct {
	Schema     int    `json:"schema_version,omitempty"`
	Token      string `json:"session_id,omitempty"`
	Namespace  string `json:"namespace_id,omitempty"`
	Generation int64  `json:"generation,omitempty"`
	BootID     string `json:"boot_id,omitempty"`
	JVMStartMS int64  `json:"jvm_start_time_ms,omitempty"`
	PID        int    `json:"pid"`
	Start      string `json:"start_ticks"`
	Firmware   string `json:"firmware"`
}

type result struct {
	Protocol     int    `json:"protocol_version"`
	Token        string `json:"session_id"`
	Namespace    string `json:"namespace_id"`
	Generation   int64  `json:"generation"`
	Detail       string `json:"error"`
	OK           bool   `json:"ok"`
	Action       string `json:"action"`
	Installed    bool   `json:"installed"`
	State        string `json:"state"`
	Runtime      string `json:"runtime"`
	StartMS      int64  `json:"start_time_ms"`
	TransitionMS *int   `json:"transition_ms"`
	CooldownMS   *int64 `json:"cooldown_ms"`
}

type manager struct {
	root, data, tmp, proc string
	firmware              map[string]string
	invoke                func(session, string) (result, error)
	config                string
	settings              themeSettings
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".daynight-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func startTicks(proc string, pid int) (string, error) {
	data, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", err
	}
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return "", errors.New("malformed process identity")
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 20 {
		return "", errors.New("truncated process identity")
	}
	if _, err = strconv.ParseUint(fields[19], 10, 64); err != nil {
		return "", err
	}
	return fields[19], nil
}

func (m *manager) sameProcess(s session) (bool, error) {
	if s.BootID != "" {
		boot, err := os.ReadFile(filepath.Join(m.proc, "sys/kernel/random/boot_id"))
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(string(boot)) != s.BootID {
			return false, nil
		}
	}
	start, err := startTicks(m.proc, s.PID)
	if os.IsNotExist(err) {
		return false, nil
	}
	return start == s.Start, err
}

func (m *manager) discover() (session, error) {
	entries, err := os.ReadDir(m.proc)
	if err != nil {
		return session{}, err
	}
	var matches []session
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(m.proc, entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(string(data), "\x00")
		if !strings.HasSuffix(args[0], "/java") {
			continue
		}
		for _, arg := range args[1:] {
			if arg == "de.vw.mib.MIBMain" {
				start, err := startTicks(m.proc, pid)
				if err != nil {
					return session{}, err
				}
				matches = append(matches, session{PID: pid, Start: start})
				break
			}
		}
	}
	if len(matches) != 1 {
		return session{}, fmt.Errorf("expected one factory HMI JVM; found %d", len(matches))
	}
	s := matches[0]
	boot, bootErr := os.ReadFile(filepath.Join(m.proc, "sys/kernel/random/boot_id"))
	if bootErr != nil && !os.IsNotExist(bootErr) {
		return session{}, bootErr
	}
	s.BootID = strings.TrimSpace(string(boot))
	path := filepath.Join(m.proc, strconv.Itoa(s.PID), "root/vw/hmi/Resources/skin1/viewhandler.jar")
	f, err := os.Open(path)
	if err != nil {
		return session{}, err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return session{}, err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	for version, expected := range m.firmware {
		if digest == expected {
			s.Firmware = version
			return s, nil
		}
	}
	return session{}, errors.New("factory viewhandler.jar does not match firmware 2995 or 3001")
}

func (m *manager) patch(s session, action string) (result, error) {
	var output result
	same, err := m.sameProcess(s)
	if err != nil || !same {
		return output, errors.New("HMI process identity changed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	args := []string{action, "--pid", strconv.Itoa(s.PID)}
	if action == "install" || action == "configure" {
		args = append(args, "--transition-ms", strconv.Itoa(m.settings.TransitionMS),
			"--cooldown-ms", strconv.FormatInt(m.settings.CooldownMS, 10))
	}
	if s.Token != "" {
		args = append(args, "--session", s.Token)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(m.root, "bin", s.Firmware, "daynight-patch"), args...)
	// Let a pending Attach request finish after the manager receives stop.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	data, err := cmd.CombinedOutput()
	decodeErr := json.NewDecoder(bytes.NewReader(data)).Decode(&output)
	if err != nil {
		if output.Detail != "" {
			return output, fmt.Errorf("%s failed: %s: %w\n%s", action, output.Detail, err, data)
		}
		return output, fmt.Errorf("%s failed: %w: %.8192s", action, err, data)
	}
	if err = decodeErr; err != nil {
		return output, err
	}
	if !output.OK || output.Action != action || strings.SplitN(output.Runtime, "@", 2)[0] != strconv.Itoa(s.PID) || output.StartMS <= 0 || (s.JVMStartMS > 0 && output.StartMS != s.JVMStartMS) {
		return output, errors.New("patch result does not identify the requested HMI operation")
	}
	if s.Token != "" && (output.Token != s.Token || output.Protocol != 1 || (len(output.Namespace) != 64 && !(action == "remove" && s.Generation == 0 && output.State == "ORIGINAL")) || (output.Generation <= 0 && !(action == "remove" && s.Generation == 0 && output.State == "ORIGINAL")) ||
		(s.Namespace != "" && output.Namespace != s.Namespace) || (s.Generation > 0 && output.Generation != s.Generation)) {
		return output, errors.New("patch result does not identify the owned runtime session")
	}
	if (output.State != "INSTALLED" && output.State != "ORIGINAL") || output.Installed != (output.State == "INSTALLED") {
		return output, errors.New("patch transition is incomplete or requires recovery")
	}
	if ((action == "install" || action == "configure") && !output.Installed) || (action == "remove" && output.Installed) {
		return output, errors.New("patch did not reach the requested state")
	}
	if (action == "install" || action == "configure") &&
		(output.TransitionMS == nil || output.CooldownMS == nil ||
			*output.TransitionMS != m.settings.TransitionMS || *output.CooldownMS != m.settings.CooldownMS) {
		return output, errors.New("patch did not confirm the requested theme settings")
	}
	same, err = m.sameProcess(s)
	if err != nil || !same {
		return output, errors.New("HMI identity changed during operation")
	}
	fmt.Print(string(data))
	return output, nil
}

func (m *manager) locked(action func() error) error {
	f, err := os.OpenFile(filepath.Join(m.data, "session.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return action()
}

func (m *manager) record() string { return filepath.Join(m.data, "session.json") }

func (m *manager) removeOwned() error {
	data, err := os.ReadFile(m.record())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var s session
	if err = json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.PID <= 1 || s.Start == "" || (s.Firmware != "2995" && s.Firmware != "3001") {
		return errors.New("invalid owned-session record; retain it for recovery")
	}
	if s.Schema != 0 && s.Schema != 2 {
		return errors.New("unsupported owned-session schema; retain it for recovery")
	}
	if s.Schema == 2 && s.Token == "" {
		return errors.New("owned-session token missing; retain it for recovery")
	}
	if s.Token != "" {
		decoded, tokenErr := hex.DecodeString(s.Token)
		if tokenErr != nil || len(decoded) != 16 {
			return errors.New("invalid owned-session token; retain it for recovery")
		}
	}
	if _, err = strconv.ParseUint(s.Start, 10, 64); err != nil {
		return errors.New("invalid owned-session start time; retain it for recovery")
	}
	same, err := m.sameProcess(s)
	if err != nil {
		return err
	}
	if same {
		if _, err = m.invoke(s, "remove"); err != nil {
			return err
		}
	}
	return os.Remove(m.record())
}

func (m *manager) cleanup() error {
	if err := os.Remove(filepath.Join(m.tmp, "ready")); err != nil && !os.IsNotExist(err) {
		return err
	}
	err := m.locked(m.removeOwned)
	status := "CLEAN\n"
	if err != nil {
		status = "FAILED: " + err.Error() + "\n"
	}
	return errors.Join(err, atomicWrite(filepath.Join(m.tmp, "cleanup.status"), []byte(status)))
}

func (m *manager) serve(ctx context.Context) (err error) {
	// A failed or interrupted install also retains a cleanup obligation.
	defer func() { err = errors.Join(err, m.cleanup()) }()
	if m.config == "" {
		m.config = filepath.Join(m.root, "config.json")
	}
	m.settings, err = readThemeSettings(m.config)
	if err != nil {
		return err
	}
	for _, name := range []string{"ready", "cleanup.status"} {
		if err := os.Remove(filepath.Join(m.tmp, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	var active session
	err = m.locked(func() error {
		if err := m.removeOwned(); err != nil {
			return err
		}
		var err error
		active, err = m.discover()
		if err != nil {
			return err
		}
		state, err := m.invoke(active, "status")
		if err != nil {
			return err
		}
		if state.Installed {
			return errors.New("an unmanaged patch is already installed; remove it before starting this plugin")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return err
		}
		active.JVMStartMS = state.StartMS
		active.Schema = 2
		active.Token = hex.EncodeToString(token[:])
		record, err := json.Marshal(active)
		if err != nil {
			return err
		}
		if err = atomicWrite(m.record(), record); err != nil {
			return err
		}
		installed, err := m.invoke(active, "install")
		if err != nil {
			return err
		}
		active.Namespace = installed.Namespace
		active.Generation = installed.Generation
		record, err = json.Marshal(active)
		if err != nil {
			return err
		}
		return atomicWrite(m.record(), record)
	})
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}
	if err = atomicWrite(filepath.Join(m.tmp, "ready"), []byte(fmt.Sprintf("READY pid=%d firmware=%s start_ticks=%s\n", active.PID, active.Firmware, active.Start))); err != nil {
		return err
	}
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	var lastConfigError string
	lastHealth := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			same, err := m.sameProcess(active)
			if err != nil {
				return err
			}
			if !same {
				return errors.New("HMI JVM ended; runtime patch no longer active")
			}
			if time.Since(lastHealth) >= 5*time.Second {
				health, healthErr := m.invoke(active, "status")
				if healthErr != nil {
					return fmt.Errorf("day/night runtime health: %w", healthErr)
				}
				if !health.Installed {
					return errors.New("day/night runtime is no longer installed")
				}
				lastHealth = time.Now()
			}
			next, configErr := readThemeSettings(m.config)
			if configErr != nil {
				if configErr.Error() != lastConfigError {
					fmt.Fprintln(os.Stderr, "DAYNIGHT_CONFIG", configErr)
					lastConfigError = configErr.Error()
				}
				continue
			}
			lastConfigError = ""
			if next != m.settings {
				m.settings = next
				if _, err := m.invoke(active, "configure"); err != nil {
					return fmt.Errorf("apply day/night settings: %w", err)
				}
			}
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	m := &manager{root: os.Getenv("PLUGIN_DIR"), data: os.Getenv("PLUGIN_DATA_DIR"), tmp: os.Getenv("PLUGIN_TMP_DIR"), proc: "/proc"}
	m.config = os.Getenv("PLUGIN_CONFIG")
	if m.root == "" || m.data == "" || m.tmp == "" {
		return errors.New("PLUGIN_DIR, PLUGIN_DATA_DIR and PLUGIN_TMP_DIR are required")
	}
	for _, dir := range []string{m.data, m.tmp} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(filepath.Join(m.root, "firmware.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &m.firmware); err != nil {
		return err
	}
	m.invoke = m.patch
	if len(os.Args) != 2 {
		return errors.New("use daynight-manager serve|cleanup")
	}
	switch os.Args[1] {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return m.serve(ctx)
	case "cleanup":
		return m.cleanup()
	default:
		return errors.New("use daynight-manager serve|cleanup")
	}
}
