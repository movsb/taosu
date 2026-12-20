package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExternalIndexInvalidation(t *testing.T) {
	resources, data := t.TempDir(), t.TempDir()
	internal := filepath.Join(resources, "dicts", "wubi86")
	writeFixture(t, internal, "chars.txt", "中\tkhkk\n国\tlgyi\n")
	writeFixture(t, filepath.Join(data, "dicts"), "words.tsv", "中国\tzhong guo\n")
	check := func(code string, pinyin bool, want []string) {
		t.Helper()
		got, err := queryByMode(resources, data, code, pinyin)
		if err != nil || !reflect.DeepEqual(got.Words, want) {
			t.Fatalf("%s: %+v %v; want %v", code, got, err, want)
		}
	}
	check("zhongguo", true, []string{"中国"})
	path := filepath.Join(data, "tmp", "external.index")
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	check("khlg", false, []string{"中国"})
	writeFixture(t, data, "excluded.txt", "中国\n")
	check("khlg", false, []string{})
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(original, after) {
		t.Fatal("unchanged sources or exclusions rebuilt cache", err)
	}
	writeFixture(t, data, "excluded.txt", "")
	// Same-sized edits with restored timestamps must still invalidate the cache.
	source := filepath.Join(data, "dicts", "words.tsv")
	info, _ := os.Stat(source)
	writeFixture(t, filepath.Join(data, "dicts"), "words.tsv", "中国\tchong guo\n")
	if err := os.Chtimes(source, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	check("zhongguo", true, []string{})
	check("chongguo", true, []string{"中国"})
	writeFixture(t, internal, "chars.txt", "中\tabcd\n国\tlgyi\n")
	check("khlg", false, []string{})
	check("ablg", false, []string{"中国"})
	// Corrupt/truncated cache is disposable and rebuilt automatically.
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	check("chongguo", true, []string{"中国"})
	writeFixture(t, filepath.Join(data, "external"), "custom.txt", "新词\txin ci\n")
	check("xinci", true, []string{"新词"})
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	check("chongguo", true, []string{})
}
