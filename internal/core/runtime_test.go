package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	resources, dir := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(resources, "wubi86_jidian.txt"), "你\twq\n好\tvbg\n")
	writeFixture(t, filepath.Join(resources, "pinyin_simp.txt"), "你\tni\n好\thao\n")
	r, err := NewRuntime(resources, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}
func awaitRuntime(t *testing.T, predicate func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for !predicate() {
		if time.Now().After(deadline) {
			t.Fatal("runtime change timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func TestRuntimeReloadAndFailure(t *testing.T) {
	r := testRuntime(t)
	if err := r.AddPhrase("你好", "ni hao"); err != nil {
		t.Fatal(err)
	}
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "nihao")) == 1 })
	if r.Lookup(Wubi, "wqvb")[0].Text != "你好" {
		t.Fatal("manual phrase not merged")
	}
	if err := r.Exclude("你", "wq"); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range r.Lookup(Wubi, "wq") {
		if candidate.Text == "你" {
			t.Fatal("exclusion was not immediate")
		}
	}
	// An unreadable exclusion file must not replace the usable snapshot.
	path := filepath.Join(r.Directory, "excluded.txt")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	old := r.Snapshot().Dictionary
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Error() != "" })
	if r.Snapshot().Dictionary != old {
		t.Fatal("failed reload replaced snapshot")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, path, "")
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Error() == "" && r.Snapshot().Dictionary != old })
	if len(r.Lookup(Wubi, "wq")) == 0 {
		t.Fatal("reload did not recover")
	}
}
func TestRuntimeAutomaticallyWatchesFiles(t *testing.T) {
	r := testRuntime(t)
	writeFixture(t, filepath.Join(r.Directory, "manual.txt"), "你好\tni hao\n")
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "nihao")) == 1 })
	writeFixture(t, filepath.Join(r.Directory, "settings.json"), "{\"mergePinyinIntoWubi\":false}")
	awaitRuntime(t, func() bool { return !r.Snapshot().Report.Enabled })
	if len(r.Lookup(Wubi, "wqvb")) != 0 || len(r.Lookup(Pinyin, "nihao")) != 1 {
		t.Fatal("settings disabled wrong dictionaries")
	}
}
