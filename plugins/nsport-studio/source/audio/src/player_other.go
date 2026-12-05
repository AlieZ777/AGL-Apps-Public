//go:build windows

// ALSA playback is Linux-only. On Windows this stub keeps the non-playback
// code paths (monitor, offline render, timbre comparison) buildable so the
// synthesis can be rendered to WAV on a desktop machine for A/B listening.
// No implementation, buffer or priority behaviour differs on the target.

package main

import (
	"context"
	"errors"
	"io"
)

var errNoALSA = errors.New("ALSA playback is Linux-only; use -mode timbre-render or demo-wav to render a file")

func withPlayer(ctx context.Context, fn func(io.Writer) error) error { return errNoALSA }

func withPlayerBuffer(ctx context.Context, fn func(io.Writer) error, buffer, period string) error {
	return errNoALSA
}

func withPlayerBufferMode(ctx context.Context, fn func(io.Writer) error, buffer, period string, lowQueue bool) error {
	return errNoALSA
}
