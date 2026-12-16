package filewatch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNotificationsAndIdleClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manual.txt")
	watcher, err := New([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	select {
	case <-watcher.Events:
		t.Fatal("idle watcher generated a change")
	case err := <-watcher.Errors:
		t.Fatal(err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(path, []byte("你好"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-watcher.Events:
	case err := <-watcher.Errors:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("no creation notification")
	}
	done := make(chan struct{})
	go func() { watcher.Close(); watcher.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close did not interrupt native wait")
	}
}
