package watch

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func waitForCount(t *testing.T, got *atomic.Int64, want int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if got.Load() >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d events, got %d", want, got.Load())
}

func TestWatchDetectsMarkdownChange(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "a.md")
	if err := os.WriteFile(md, []byte("# a"), 0o644); err != nil {
		t.Fatal(err)
	}

	var count atomic.Int64
	w, err := New(dir, func() { count.Add(1) }, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	time.Sleep(150 * time.Millisecond)

	// atomic rename-write to avoid partial-event noise
	if err := os.WriteFile(md+".tmp", []byte("# a v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(md+".tmp", md); err != nil {
		t.Fatal(err)
	}

	waitForCount(t, &count, 1, 5*time.Second)
}

func TestWatchIgnoresNonMarkdown(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "a.md")
	if err := os.WriteFile(md, []byte("# a"), 0o644); err != nil {
		t.Fatal(err)
	}

	var count atomic.Int64
	w, err := New(dir, func() { count.Add(1) }, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	time.Sleep(150 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	time.Sleep(1200 * time.Millisecond)
	if count.Load() != 0 {
		t.Fatalf("non-md file triggered %d events, want 0", count.Load())
	}
}

func TestWatchNewSubdirectory(t *testing.T) {
	dir := t.TempDir()

	var count atomic.Int64
	w, err := New(dir, func() { count.Add(1) }, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	time.Sleep(150 * time.Millisecond)

	sub := filepath.Join(dir, "newdir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // let the watcher register the new dir

	if err := os.WriteFile(filepath.Join(sub, "page.md"), []byte("# page"), 0o644); err != nil {
		t.Fatal(err)
	}

	waitForCount(t, &count, 1, 5*time.Second)
}

func TestDebounceCoalesces(t *testing.T) {
	dir := t.TempDir()

	var count atomic.Int64
	w, err := New(dir, func() { count.Add(1) }, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	time.Sleep(150 * time.Millisecond)

	// rapid-fire writes within the 100ms debounce window
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# x"), 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	waitForCount(t, &count, 1, 5*time.Second)
	time.Sleep(800 * time.Millisecond)
	if count.Load() != 1 {
		t.Fatalf("debounce failed: got %d events, want 1", count.Load())
	}
}
