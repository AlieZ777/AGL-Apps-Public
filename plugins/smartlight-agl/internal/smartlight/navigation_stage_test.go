package smartlight

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newStageSource(t *testing.T) *NavigationSource {
	t.Helper()
	client, err := NewClient("http://[fd53:7cb8:383:3::73]:49520/simplenavigation/", "", "", time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &NavigationSource{Client: client, FollowMeters: 150}
}

func stageRow(distance any, unit string) Object {
	row := Object{
		"uri": "/simplenavigation/maneuvers/m", "id": "m",
		"name": "maneuvers", "type": "direction",
		"mainType": 13, "directionType": 64, "stage": "",
	}
	if distance != nil {
		row["distance"] = distance
		row["distanceUnit"] = unit
	}
	return row
}

func TestMissingStageSkipsSnapshotRegardlessOfDistance(t *testing.T) {
	source := newStageSource(t)
	contextURI := "http://[fd53:7cb8:383:3::73]:49520/simplenavigation/drivingContexts/c"
	maneuverURI := "http://[fd53:7cb8:383:3::73]:49520/simplenavigation/maneuvers/m"
	for _, tc := range []struct {
		name   string
		update func(Object)
	}{
		{name: "omitted-stage", update: func(row Object) {
			delete(row, "stage")
		}},
		{name: "null-stage", update: func(row Object) {
			row["stage"] = nil
		}},
		{name: "empty-stage", update: func(row Object) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, distance := range []struct {
				name  string
				value float64
				unit  string
			}{
				{"at-turn", 0, "m"},
				{"near-turn", 20, "m"},
				{"old-boundary", 50, "m"},
				{"past-old-boundary", 50.5, "m"},
				{"far-turn", 1.2, "km"},
			} {
				t.Run(distance.name, func(t *testing.T) {
					row := stageRow(distance.value, distance.unit)
					tc.update(row)
					event, err := source.event(row, contextURI, maneuverURI)
					if event != nil || !errors.Is(err, ErrSnapshotChanged) {
						t.Fatalf("missing stage must skip the snapshot: event=%v err=%v", event, err)
					}
				})
			}
		})
	}
}

func TestUnusableStageSnapshotIsTransient(t *testing.T) {
	source := newStageSource(t)
	for _, tc := range []struct {
		name     string
		distance any
		unit     string
		stage    any
	}{
		{"missing-distance", nil, "", ""},
		{"missing-unit", 20, "", ""},
		{"invalid-distance", -1, "m", ""},
		{"unknown-stage", 20, "m", "futureStage"},
		{"boolean-stage", 20, "m", false},
		{"numeric-stage", 20, "m", json.Number("0")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := stageRow(tc.distance, tc.unit)
			row["stage"] = tc.stage
			event, err := source.event(row,
				"http://[fd53:7cb8:383:3::73]:49520/simplenavigation/drivingContexts/c",
				"http://[fd53:7cb8:383:3::73]:49520/simplenavigation/maneuvers/m")
			if event != nil || !errors.Is(err, ErrSnapshotChanged) {
				t.Fatalf("expected a skipped snapshot, got event=%v err=%v", event, err)
			}
		})
	}
}

func TestProvidedStageIsUsedRegardlessOfDistance(t *testing.T) {
	source := newStageSource(t)
	for _, tc := range []struct {
		stage    string
		distance float64
	}{
		{"execute", 1200},
		{"follow", 10},
		{"prepare", 10},
		{"instruction", 10},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			row := stageRow(tc.distance, "m")
			row["stage"] = tc.stage
			event, err := source.event(row,
				"http://[fd53:7cb8:383:3::73]:49520/simplenavigation/drivingContexts/c",
				"http://[fd53:7cb8:383:3::73]:49520/simplenavigation/maneuvers/m")
			if err != nil {
				t.Fatal(err)
			}
			if event.Stage != tc.stage {
				t.Fatalf("stage=%q; want %q", event.Stage, tc.stage)
			}
		})
	}
}

func TestMissingStageNeverPosts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update func(Object)
	}{
		{"omitted-stage", func(row Object) { delete(row, "stage") }},
		{"null-stage", func(row Object) { row["stage"] = nil }},
		{"empty-stage", func(row Object) { row["stage"] = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			var reads atomic.Int32
			nav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/simplenavigation/maneuvers/current" {
					f.serve(w, r)
					return
				}
				reads.Add(1)
				row := stageRow(0, "m")
				row["id"], row["uri"] = "current", r.URL.Path
				tc.update(row)
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(Object{"status": "success", "data": []Object{row}})
			}))
			defer nav.Close()

			args := []string{"carplay", "--base", f.server.URL + "/smartlight/",
				"--nav-base", nav.URL + "/simplenavigation/", "--state-dir", t.TempDir(),
				"--adaptive-follow=false", "--iterations", "3", "--interval", "0.1", "--apply"}
			var out, stderr bytes.Buffer
			code := Run(context.Background(), args, &out, &stderr)
			if code != 0 || reads.Load() != 3 || len(f.snapshot().writes) != 0 || !bytes.Contains(out.Bytes(), []byte("navigation_snapshot_changed")) {
				t.Fatalf("exit=%d reads=%d writes=%v stderr=%s log=%s", code, reads.Load(), f.snapshot().writes, &stderr, &out)
			}
			f.assertBaseline(t)
		})
	}
}

func TestManeuverSnapshotSkipAllowsLaterPost(t *testing.T) {
	for _, tc := range []struct {
		name      string
		badRead   int32
		oneShot   bool
		distance  any
		stage     any
		omitStage bool
		reason    string
	}{
		{"omitted-stage-during-poll", 1, false, 0, nil, true, "navigation_snapshot_changed"},
		{"null-stage-during-poll", 1, false, 20, nil, false, "navigation_snapshot_changed"},
		{"empty-stage-during-poll", 1, false, 50, "", false, "navigation_snapshot_changed"},
		{"omitted-stage-before-post", 2, false, 20, nil, true, "navigation_changed_during_preflight"},
		{"null-stage-before-post", 2, false, 20, nil, false, "navigation_changed_during_preflight"},
		{"empty-stage-before-post", 2, false, 0, "", false, "navigation_changed_during_preflight"},
		{"omitted-stage-before-one-shot", 2, true, 20, nil, true, "navigation_changed_during_preflight"},
		{"null-stage-before-one-shot", 2, true, 20, nil, false, "navigation_changed_during_preflight"},
		{"empty-stage-before-one-shot", 2, true, 0, "", false, "navigation_changed_during_preflight"},
		{"unknown-stage-before-one-shot", 2, true, 20, "futureStage", false, "navigation_changed_during_preflight"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.configure(func(f *fixture) { f.stage, f.distance = "execute", 20 })
			var reads atomic.Int32
			nav := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/simplenavigation/maneuvers/current" || reads.Add(1) != tc.badRead {
					f.serve(w, r)
					return
				}
				row := stageRow(tc.distance, "m")
				row["id"], row["uri"], row["stage"] = "current", r.URL.Path, tc.stage
				if tc.omitStage {
					delete(row, "stage")
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(Object{"status": "success", "data": []Object{row}})
			}))
			defer nav.Close()

			args := []string{"carplay", "--base", f.server.URL + "/smartlight/",
				"--nav-base", nav.URL + "/simplenavigation/", "--state-dir", t.TempDir(),
				"--adaptive-follow=false", "--iterations", "3", "--interval", "0.1", "--hold", "0.1", "--apply"}
			if tc.oneShot {
				args = append(args, "--one-shot")
			}
			var out, stderr bytes.Buffer
			code := Run(context.Background(), args, &out, &stderr)
			if code != 0 || f.snapshot().count != 1 || !bytes.Contains(out.Bytes(), []byte(tc.reason)) {
				t.Fatalf("exit=%d POSTs=%d, stderr=%s, log=%s", code, f.snapshot().count, &stderr, &out)
			}
			f.assertBaseline(t)
		})
	}
}
