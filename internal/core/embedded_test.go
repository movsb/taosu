package core

import (
	"path/filepath"
	"testing"

	"taosu/dicts"
)

func TestEmbeddedDictionariesWithoutResourceDirectory(t *testing.T) {
	if dicts.Files == nil {
		t.Skip("fixture build omits embedded resources")
	}
	resources, directory := t.TempDir(), t.TempDir()
	r, err := NewRuntimeWithDictionaries(resources, directory, dicts.Files)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for mode, code := range map[Mode]string{Wubi: "khlg", Pinyin: "zhong'guo"} {
		got := r.Lookup(mode, code)
		if len(got) == 0 || got[0].Text != "中国" {
			t.Fatalf("embedded dictionary lookup: %+v", got)
		}
	}
	if len(r.Snapshot().Dictionary.standardLevels) != 22423 {
		t.Fatal("embedded character metadata was not loaded")
	}
	// Installation leftovers must not replace immutable bundled data.
	writeFixture(t, filepath.Join(resources, "dicts/metadata/hanzi.tsv"), "invalid metadata")
	writeFixture(t, filepath.Join(resources, "dicts/internal/characters/wubi.txt"), "不应加载\tzzzz\n")
	writeFixture(t, filepath.Join(directory, "manual.txt"), "你好\tni hao\n")
	before := r.Snapshot()
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if r.Error() != "" || r.Snapshot().Dictionary.Contains("不应加载") {
		t.Fatal("loose installation dictionaries affected bundled data")
	}
	roots, readings, err := LoadInternalCharactersFS(dicts.Files)
	if err != nil || roots['你'] != "wqiy" || len(readings["你"]) == 0 {
		t.Fatalf("on-demand embedded character data: %q %+v %v", roots['你'], readings["你"], err)
	}
}
