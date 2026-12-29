// Whale Library - local ebook catalog and document exporter
// Copyright (c) 2026 BGV
// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
// See LICENSE and NOTICE for license and attribution.

package catalog

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestOpenatFallbackKeepsRootBoundary(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "book.pdf"), []byte("public"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "book.pdf"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	rootFD, err := unix.Open(root, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(rootFD)
	original := openat2Syscall
	openat2Syscall = func(int, string, *unix.OpenHow) (int, error) { return -1, unix.ENOSYS }
	defer func() { openat2Syscall = original }()
	fd, err := openBeneath(rootFD, "sub/book.pdf")
	if err != nil {
		t.Fatal(err)
	}
	file := os.NewFile(uintptr(fd), "book.pdf")
	content, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(content) != "public" {
		t.Fatalf("fallback regular file: %q, %v", content, err)
	}
	if fd, err := openBeneath(rootFD, "escape/book.pdf"); err == nil {
		unix.Close(fd)
		t.Fatal("fallback followed a symlink outside the configured root")
	}
}
