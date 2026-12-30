// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Yannic Bastian Rieger

package tarhelper_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/spacechunks/image/internal/tarhelper"
)

func TestTarDirFilesAndDirs(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "hello.txt"), "world")
	mustMkdir(t, filepath.Join(dir, "dir1"))
	mustWriteFile(t, filepath.Join(dir, "dir1", "somefile.txt"), "hello")
	mustMkdir(t, filepath.Join(dir, "dir1", "sub"))
	mustWriteFile(t, filepath.Join(dir, "dir1", "sub", "subfile.txt"), "nested")

	names, _, contents := buildTar(t, dir)

	if want := []string{
		"dir1/",
		"dir1/somefile.txt",
		"dir1/sub/",
		"dir1/sub/subfile.txt",
		"hello.txt",
	}; !equalSlices(names, want) {
		t.Fatalf("entry order/names = %v, want %v", names, want)
	}

	if got := string(contents["hello.txt"]); got != "world" {
		t.Fatalf("hello.txt content = %q, want %q", got, "world")
	}

	if got := string(contents["dir1/somefile.txt"]); got != "hello" {
		t.Fatalf("dir1/somefile.txt content = %q, want %q", got, "hello")
	}

	if got := string(contents["dir1/sub/subfile.txt"]); got != "nested" {
		t.Fatalf("dir1/sub/subfile.txt content = %q, want %q", got, "nested")
	}
}

func TestTarDirSymlinkResolvesToTargetContent(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "target.txt"), "actual content")

	if err := os.Symlink(filepath.Join(dir, "target.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	names, headers, contents := buildTar(t, dir)

	if want := []string{"link.txt", "target.txt"}; !equalSlices(names, want) {
		t.Fatalf("entry names = %v, want %v", names, want)
	}

	if got := string(contents["link.txt"]); got != "actual content" {
		t.Fatalf("link.txt content = %q, want %q", got, "actual content")
	}

	if typ := headers["link.txt"].Typeflag; typ != tar.TypeReg {
		t.Fatalf("link.txt typeflag = %v, want TypeReg", typ)
	}
}

func TestTarDirSymlinkCycleIsSkipped(t *testing.T) {
	dir := t.TempDir()

	mustMkdir(t, filepath.Join(dir, "sub"))

	if err := os.Symlink(dir, filepath.Join(dir, "sub", "loop")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	names, _, _ := buildTar(t, dir)

	if want := []string{"sub/"}; !equalSlices(names, want) {
		t.Fatalf("entry names = %v, want %v", names, want)
	}
}

func TestTarDirHeaderNormalization(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, filepath.Join(dir, "file.txt"), "x")
	mustMkdir(t, filepath.Join(dir, "sub"))

	someTime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "file.txt"), someTime, someTime); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	_, headers, _ := buildTar(t, dir)

	fileHdr := headers["file.txt"]
	if !fileHdr.ModTime.Equal(time.Unix(0, 0)) {
		t.Fatalf("file.txt ModTime = %v, want %v", fileHdr.ModTime, time.Unix(0, 0))
	}
	if fileHdr.Uid != 0 || fileHdr.Gid != 0 || fileHdr.Uname != "" || fileHdr.Gname != "" {
		t.Fatalf("file.txt ownership not normalized: %+v", fileHdr)
	}
	if fileHdr.Mode != 0o666 {
		t.Fatalf("file.txt mode = %o, want %o", fileHdr.Mode, 0o666)
	}

	dirHdr := headers["sub/"]
	if dirHdr.Mode != 0o777 {
		t.Fatalf("sub/ mode = %o, want %o", dirHdr.Mode, 0o777)
	}
}

func TestTarDirUnsupportedFileType(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("named pipes are not supported on windows")
	}

	dir := t.TempDir()
	fifoPath := filepath.Join(dir, "fifo")

	if err := syscall.Mkfifo(fifoPath, 0o666); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	err := tarhelper.TarDir(tw, dir)
	if err == nil {
		t.Fatal("expected error for unsupported file type, got nil")
	}
}

func TestTarDirNonexistentSrcDir(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	err := tarhelper.TarDir(tw, filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil {
		t.Fatal("expected error for nonexistent src dir, got nil")
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func buildTar(t *testing.T, dir string) ([]string, map[string]*tar.Header, map[string][]byte) {
	t.Helper()

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	if err := tarhelper.TarDir(tw, dir); err != nil {
		t.Fatalf("tar dir: %v", err)
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer: %v", err)
	}

	var (
		names    []string
		headers  = map[string]*tar.Header{}
		contents = map[string][]byte{}
	)

	tr := tar.NewReader(&buf)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("tar next: %v", err)
		}

		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("read content %s: %v", hdr.Name, err)
		}

		names = append(names, hdr.Name)
		headers[hdr.Name] = hdr
		contents[hdr.Name] = content
	}

	return names, headers, contents
}

func equalSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
