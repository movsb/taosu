package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	resources, dir := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(dir, "wubi.txt"), "你\twq\n好\tvbg\n")
	writeFixture(t, filepath.Join(dir, "pinyin.txt"), "你\tni\n好\thao\n")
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
func TestRuntimeExternalChangesRequireManualReload(t *testing.T) {
	r := testRuntime(t)
	before := r.Snapshot()
	writeFixture(t, filepath.Join(r.Directory, "manual.txt"), "你好\tni hao\n")
	writeFixture(t, filepath.Join(r.Directory, "frequencies.txt"), "你\t100\n")
	writeFixture(t, filepath.Join(r.Directory, "settings.json"), "{\"mergePinyinIntoWubi\":false}")
	// Let the idle worker run: external edits must not publish a new snapshot.
	time.Sleep(150 * time.Millisecond)
	if r.Snapshot() != before || len(r.Lookup(Pinyin, "nihao")) != 0 || r.Busy() {
		t.Fatal("external edit was loaded without an explicit request")
	}
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if r.Snapshot().Report.Enabled || r.Snapshot().User.Counts["你"] != 100 || len(r.Lookup(Pinyin, "nihao")) != 1 || len(r.Lookup(Wubi, "wqvb")) != 0 {
		t.Fatal("manual reload did not apply dictionary, frequencies and settings")
	}
}

func TestRuntimeManualReloadAfterReplacementAndRecreation(t *testing.T) {
	r := testRuntime(t)
	path := filepath.Join(r.Directory, "manual.txt")
	for _, record := range []string{"你好\tni hao\n", "你你\tni ni\n"} {
		if err := AtomicWrite(path, []byte(record)); err != nil {
			t.Fatal(err)
		}
		code := "nihao"
		if record == "你你\tni ni\n" {
			code = "nini"
		}
		r.RequestReload()
		awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, code)) == 1 })
	}
	// Manual reload must reopen replaced, appended and recreated files.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("好好\thao hao\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()
	r.RequestReload()
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "haohao")) == 1 })
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	r.RequestReload()
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "haohao")) == 0 })
	if err := AtomicWrite(path, []byte("好你\thao ni\n")); err != nil {
		t.Fatal(err)
	}
	r.RequestReload()
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "haoni")) == 1 })
}

func TestRuntimeScheduledUsageSave(t *testing.T) {
	r := testRuntime(t)
	r.Usage.Record("你")
	// Bring the actual one-shot deadline forward; the worker must save without
	// relying on a manual reload or a periodic ticker.
	r.Usage.mu.Lock()
	r.Usage.lastRecord = time.Now().Add(-10*time.Minute + 50*time.Millisecond)
	r.Usage.mu.Unlock()
	select {
	case r.Usage.changed <- struct{}{}:
	default:
	}
	awaitRuntime(t, func() bool {
		user, err := LoadUser(r.Directory)
		return err == nil && user.Counts["你"] == 1
	})
}

func TestIdleSessionDoesNotRetainReplacedSnapshot(t *testing.T) {
	r := testRuntime(t)
	session := NewSession(r, nil, nil)
	defer session.Close()
	before := r.Snapshot().revision
	released := make(chan struct{})
	func() {
		snapshot := r.Snapshot()
		runtime.SetFinalizer(snapshot, func(*Snapshot) { close(released) })
	}()
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot().revision != before && !r.Busy() })
	runtime.GC()
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("idle input context retained the previous dictionary snapshot")
	}
	if !session.Poll() {
		t.Fatal("session did not refresh after dictionary replacement")
	}
	runtime.KeepAlive(session)
}

func TestRuntimeDoesNotLoadExternalDictionaries(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(resources, "wubi86_jidian.txt"), "你\twq\n")
	writeFixture(t, filepath.Join(resources, "pinyin_simp.txt"), "你\tni\n")
	writeFixture(t, filepath.Join(resources, "external/wubi.txt"), "好\tvbg\n")
	r, err := NewRuntime(resources, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	check := func() {
		t.Helper()
		d := r.Snapshot().Dictionary
		if len(d.wubi) != 0 || len(d.pinyin) != 0 || len(d.readings) != 0 || len(d.reverse) != 0 {
			t.Fatal("bundled dictionaries entered the resident snapshot")
		}
	}
	check()
	before := r.Snapshot()
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	check()
	if err := r.AddPhrase("你好", "ni hao"); err != nil {
		t.Fatal(err)
	}
	awaitRuntime(t, func() bool { return len(r.Lookup(Pinyin, "nihao")) == 1 })
	if len(r.Lookup(Wubi, "wqvb")) != 0 {
		t.Fatal("external roots were loaded implicitly")
	}
}

func TestRuntimeLoadsInternalDictionariesAndUserRows(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	internal := filepath.Join(resources, "dicts", "internal", "characters")
	writeFixture(t, filepath.Join(internal, "wubi_a.txt"), "# first source\n式\taa\n你\twqiy\n")
	writeFixture(t, filepath.Join(internal, "wubi_b.txt"), "戒\taa\n好\tvbg\n")
	writeFixture(t, filepath.Join(internal, "pinyin.txt"), "你\tni\n好\thao\n")
	writeFixture(t, filepath.Join(internal, "ignored.md"), "忽略\tzz\n")
	writeFixture(t, filepath.Join(directory, "wubi.txt"), "式\taa\n你\twq\n")
	writeFixture(t, filepath.Join(directory, "manual.txt"), "你好\tni hao\n")
	writeFixture(t, filepath.Join(resources, "dicts", "external", "bundle", "wubi.txt"), "外部\tzz\n")
	writeFixture(t, filepath.Join(resources, "dicts", "internal", "other", "words_2.tsv"), "词条\tpinyin\n外部\tzz\n")
	r, err := NewRuntime(resources, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got := r.Lookup(Wubi, "aa")
	if len(got) != 2 || got[0].Text != "式" || got[1].Text != "戒" {
		t.Fatalf("multiple internal files lost source order or deduplication: %+v", got)
	}
	if len(r.Lookup(Wubi, "wqvb")) != 1 || len(r.Lookup(Pinyin, "nihao")) != 1 {
		t.Fatal("manual phrase did not use internal roots and readings")
	}
	if got := r.Lookup(Wubi, "wq"); len(got) == 0 || got[0].Text != "你" || !got[0].Exact || len(r.Lookup(Wubi, "zz")) != 0 {
		t.Fatal("user rows were lost or external/non-TXT files loaded by default")
	}
	before := r.Snapshot()
	writeFixture(t, filepath.Join(internal, "wubi_added.txt"), "新\tusrh\n")
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if len(r.Lookup(Wubi, "usrh")) != 1 {
		t.Fatal("reload did not discover an added internal file")
	}
	if err := os.Remove(filepath.Join(internal, "wubi_added.txt")); err != nil {
		t.Fatal(err)
	}
	before = r.Snapshot()
	writeFixture(t, filepath.Join(internal, "wubi_b.txt"), "工\ta\n")
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if len(r.Lookup(Wubi, "usrh")) != 0 || r.Snapshot().Dictionary.Contains("好") {
		t.Fatal("reload kept removed or replaced internal entries")
	}
	if got := r.Lookup(Wubi, "a"); len(got) == 0 || got[0].Text != "工" {
		t.Fatalf("reload lost the replacement internal entry: %+v", got)
	}
	if err := r.Exclude("工", "a"); err != nil {
		t.Fatal(err)
	}
	if got := r.Lookup(Wubi, "a"); len(got) != 1 || got[0].Text != "式" {
		t.Fatal("exclusion did not apply to an internal entry")
	}
}

func TestRuntimeInternalSourceStampTracksFiles(t *testing.T) {
	resources := t.TempDir()
	r := &Runtime{Resources: resources, Directory: t.TempDir()}
	before, err := r.sourceStamp()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(resources, "dicts", "internal", "wubi.txt")
	writeFixture(t, file, "工\ta\n")
	after, err := r.sourceStamp()
	if err != nil || before == after {
		t.Fatalf("added internal file was not tracked: %v", err)
	}
	writeFixture(t, file, "工\ta\n式\taa\n")
	changed, err := r.sourceStamp()
	if err != nil || changed == after {
		t.Fatalf("internal content change was not tracked: %v", err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	removed, err := r.sourceStamp()
	if err != nil || removed == changed {
		t.Fatalf("removed internal file was not tracked: %v", err)
	}
}
