package lexicon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"taosu/core/externaldicts/engine"
)

func TestIndex(t *testing.T) {
	dir := t.TempDir()
	src := engine.Source{Name: "sample", URL: "fixture"}
	path := filepath.Join(dir, "index")
	cache := filepath.Join(dir, "sample.txt")
	data := []byte("你好\tni hao\n你好\tni hao\n你你\t\n您好\t\n你\t\n无根\t\n𠀀好\t\n")
	state, err := json.Marshal(map[string]engine.Record{src.Name: {URL: src.URL, Digest: engine.Digest(data)}})
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(cache, data)
	write(filepath.Join(dir, ".updates.json"), state)
	rebuild := func() error {
		return build(dir, path, []engine.Source{src}, map[rune]string{'你': "wqiy", '好': "vbg", '您': "wqin", '𠀀': "waaa"}, func(s string) bool { return s == "你你" }, func(string) {})
	}
	if err := rebuild(); err != nil {
		t.Fatal(err)
	}
	accept := func(string, string) bool { return true }
	check := func(code string, want ...string) {
		t.Helper()
		if got := Lookup(path, code, accept); !slices.Equal(got, want) {
			t.Fatalf("%s: %v", code, got)
		}
	}
	check("wqvb", "你好", "您好")
	check("w", "𠀀好", "你好", "您好")
	check("wa", "𠀀好")
	for _, bad := range []string{"", "!", "wqvbz", "wqwq", "zzzz"} {
		check(bad)
	}
	if got := Lookup(path, "wq", func(w, c string) bool { return c == "wq" && w != "你好" }); !slices.Equal(got, []string{"您好"}) {
		t.Fatal(got)
	}
	write(cache, []byte("broken"))
	if rebuild() == nil {
		t.Fatal("accepted modified table")
	}
	check("wqvb", "你好", "您好")
	if err := os.Truncate(path, int64(dataStart+2)); err != nil {
		t.Fatal(err)
	}
	check("w")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("w")
}
