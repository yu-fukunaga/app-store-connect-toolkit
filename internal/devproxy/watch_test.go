package devproxy

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchReportsASettledChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asc")
	if err := os.WriteFile(path, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := Watch(ctx, path, 10*time.Millisecond)

	select {
	case <-changed:
		t.Fatal("reported a change before the file changed")
	case <-time.After(100 * time.Millisecond):
	}

	if err := os.WriteFile(path, []byte("version 2"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("no change reported")
	}

	select {
	case <-changed:
		t.Fatal("one change was reported twice")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestWatchIgnoresAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asc")
	if err := os.WriteFile(path, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := Watch(ctx, path, 10*time.Millisecond)

	// go install removes the old file before writing the new one.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
		t.Fatal("a missing file was reported as a change")
	case <-time.After(100 * time.Millisecond):
	}
}
