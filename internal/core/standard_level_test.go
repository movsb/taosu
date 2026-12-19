package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadStandardLevels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hanzi.tsv")
	if levels, err := loadStandardLevels(path); err != nil || len(levels) != 0 {
		t.Fatalf("missing metadata: %v %v", levels, err)
	}
	writeFixture(t, path, "\ufeff# levels\r\nhanzi\tstandard_level\r\n甲\t1\r\n乙\t2\n丙\t3\n㐂\t9\n𠮷\t9\n")
	levels, err := loadStandardLevels(path)
	if err != nil || len(levels) != 5 || levels['甲'] != 1 || levels['𠮷'] != 9 {
		t.Fatalf("valid metadata: %v %v", levels, err)
	}
	for _, content := range []string{"甲\t0\n", "甲\t4\n", "甲乙\t1\n", "甲\t规范一级\n", "甲\t1\n甲\t2\n"} {
		writeFixture(t, path, content)
		if _, err := loadStandardLevels(path); err == nil {
			t.Fatalf("accepted invalid metadata %q", content)
		}
	}
}

func TestStandardLevelsKeepExactGroupsPhrasesAndStableTies(t *testing.T) {
	d := &Dictionary{standardLevels: map[rune]uint8{'甲': 1, '乙': 1, '丙': 2, '丁': 3, '㐂': 9}}
	values := []Candidate{
		{Text: "㐂", Exact: true}, {Text: "词语", Exact: true},
		{Text: "丁", Exact: true}, {Text: "乙", Exact: true},
		{Text: "甲", Exact: true}, {Text: "㐃", Exact: true}, {Text: "丙", Exact: true},
		{Text: "㐂", Hint: "bc"}, {Text: "甲", Hint: "de"},
		{Text: "词语", Hint: "fg"}, {Text: "丙", Hint: "hi"},
	}
	d.rankStandardLevels(values)
	want := []string{"乙", "词语", "甲", "丙", "丁", "㐂", "㐃", "甲", "丙", "词语", "㐂"}
	for i, value := range values {
		if value.Text != want[i] || value.Exact != (i < 7) {
			t.Fatalf("ranked candidates: %+v", values)
		}
	}
	if values[10].Hint != "bc" || values[7].Hint != "de" || values[8].Hint != "hi" {
		t.Fatal("completion hints did not move with the candidate")
	}
}

func TestRuntimeUsageOverridesStandardLevelsAndReload(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	metadata := filepath.Join(resources, "dicts", "metadata", "hanzi.tsv")
	writeFixture(t, metadata, "hanzi\tstandard_level\n甲\t1\n乙\t1\n丙\t2\n丁\t3\n㐂\t9\n")
	wubi, pinyin := "", ""
	for i, char := range []string{"㐂", "丁", "㐃", "丙", "甲", "乙"} {
		wubi += char + "\taaaa\t" + strings.Repeat("1", 6-i) + "\n"
		pinyin += char + "\tni\t" + strings.Repeat("1", 6-i) + "\n"
	}
	writeFixture(t, filepath.Join(resources, "dicts", "internal", "wubi.txt"), wubi)
	writeFixture(t, filepath.Join(resources, "dicts", "internal", "pinyin.txt"), pinyin)
	writeFixture(t, filepath.Join(directory, "frequencies.txt"), "㐂\t999\n丁\t99\n乙\t10\n")
	r, err := NewRuntime(resources, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, mode := range []Mode{Wubi, Pinyin} {
		code := "aaaa"
		if mode == Pinyin {
			code = "ni"
		}
		values := r.Lookup(mode, code)
		want := []string{"㐂", "丁", "乙", "甲", "丙", "㐃"}
		if len(values) != len(want) {
			t.Fatalf("wrong candidate count: %+v", values)
		}
		for i, value := range values {
			if value.Text != want[i] {
				t.Fatalf("mode %v: %+v", mode, values)
			}
		}
	}
	before := r.Snapshot()
	writeFixture(t, metadata, "甲\t2\n乙\t1\n丙\t1\n丁\t3\n㐂\t9\n")
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if got := r.Lookup(Wubi, "aaaa"); got[0].Text != "㐂" || got[3].Text != "丙" || got[4].Text != "甲" {
		t.Fatal("metadata reload did not change ranking")
	}
	before = r.Snapshot()
	writeFixture(t, metadata, "甲\t4\n")
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Error() != "" && !r.Busy() })
	if r.Snapshot() != before {
		t.Fatal("invalid metadata replaced the working snapshot")
	}
	if err := os.Remove(metadata); err != nil {
		t.Fatal(err)
	}
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if r.Error() != "" || len(r.Snapshot().Dictionary.standardLevels) != 0 {
		t.Fatal("missing metadata should restore the previous ranking rules")
	}
}
