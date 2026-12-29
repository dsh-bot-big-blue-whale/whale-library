// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

//go:build desktop

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCopyAtomic(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.pdf")
	destination := filepath.Join(dir, "destination.pdf")
	if err := os.WriteFile(source, []byte("pdf-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if err := copyAtomic(input, destination); err == nil {
		t.Fatal("copyAtomic overwrote an existing destination")
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "old" {
		t.Fatalf("copy = %q, %v", got, err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".whale-library-*.part"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary files remain: %v, %v", matches, err)
	}
}

func TestCopyAtomicNewDestination(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.pdf")
	destination := filepath.Join(dir, "new.pdf")
	if err := os.WriteFile(source, []byte("pdf-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if err := copyAtomic(input, destination); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "pdf-content" {
		t.Fatalf("copy = %q, %v", got, err)
	}
}

func TestCopyAtomicFailedReadLeavesNoPartial(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "destination.pdf")
	if err := copyAtomic(errorReader{}, destination); err == nil {
		t.Fatal("failed source accepted")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("unexpected destination: %v", err)
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, os.ErrInvalid }

func TestCopyAtomicDoesNotFollowDestinationSymlink(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.pdf")
	if err := os.WriteFile(secret, []byte("unchanged"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "destination.pdf")
	if err := os.Symlink(secret, destination); err != nil {
		t.Fatal(err)
	}
	if err := copyAtomic(strings.NewReader("new"), destination); err == nil {
		t.Fatal("destination symlink was replaced or followed")
	}
	got, err := os.ReadFile(secret)
	if err != nil || string(got) != "unchanged" {
		t.Fatalf("symlink target changed: %q, %v", got, err)
	}
	if info, err := os.Lstat(destination); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("destination is no longer the original symlink: %v, %v", info, err)
	}
}

type oneByteReader struct {
	started chan struct{}
	once    sync.Once
}

func (r *oneByteReader) Read(p []byte) (int, error) {
	p[0] = 'x'
	if r.started != nil {
		r.once.Do(func() { close(r.started) })
	}
	return 1, nil
}

func TestCopyAtomicCancellationCleansTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "cancelled.pdf")
	ctx, cancel := context.WithCancel(context.Background())
	input := &oneByteReader{started: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- copyAtomicContext(ctx, input, destination) }()
	<-input.started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("cancelled destination exists: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".whale-library-*.part"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("cancelled temporary files remain: %v, %v", matches, err)
	}
}
