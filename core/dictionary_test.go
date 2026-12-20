package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taosu/dicts"
)

func TestDictionaryOrdering(t *testing.T) {
	d, err := ReadDictionary(strings.NewReader("\ufeff#词库\r\n工\ta\t10\n式\taa\t2\n花\taw\t50\n工\ta\t0\n你\twq\n你\twqiy\n你\tzq\n坏\tA!\n坏\tabcde\n"), strings.NewReader("你\tni\t5\n西安\txi an\t2\n先\txian\t10\n你好\tni hao\t100\n你\tni\t1\n"))
	if err != nil {
		t.Fatal(err)
	}
	w := d.Lookup(Wubi, "a")
	if len(w) != 3 || w[0].Text != "工" || w[1].Text != "花" || w[2].Text != "式" || !w[0].Exact || w[1].Exact || w[1].Hint != "w" {
		t.Fatalf("%+v", w)
	}
	p := d.Lookup(Pinyin, "ni")
	if len(p) != 2 || p[0].Text != "你" || p[0].Hint != "wq" || !p[0].Exact || p[1].Text != "你好" || p[1].Exact {
		t.Fatalf("%+v", p)
	}
	p = d.Lookup(Pinyin, "xi'a")
	if len(p) != 1 || p[0].Text != "西安" || p[0].Exact {
		t.Fatalf("syllable separation: %+v", p)
	}
	if trailing := d.Lookup(Pinyin, "xi'"); len(trailing) != 1 || trailing[0].Text != "西安" {
		t.Fatal("trailing syllable boundary", trailing)
	}
	if len(d.Lookup(Pinyin, "xi'an")) != 1 {
		t.Fatal("exact syllable match")
	}
	if len(d.Lookup(Wubi, "A")) != 0 || len(d.Lookup(English, "a")) != 0 || len(d.Lookup(Wubi, "abcde")) != 0 {
		t.Fatal("invalid input")
	}
	if !d.Contains("你") || strings.Join(d.Readings('你'), ",") != "ni" {
		t.Fatal("reverse indices")
	}
}

func TestTextDictionaryCompatibility(t *testing.T) {
	d, err := ReadDictionary(strings.NewReader("甲\tAAAA\t2%\n乙\taaaa\t10%\n"), strings.NewReader("甲\tjia\t2%\n乙\tyi\t10%\n"))
	if err != nil {
		t.Fatal(err)
	}
	values := d.Lookup(Wubi, "aaaa")
	if len(values) != 2 || values[0].Text != "乙" || values[1].Text != "甲" {
		t.Fatal(values)
	}
}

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
	writeFixture(t, filepath.Join(resources, "dicts", "wubi86", "wubi.txt"), wubi)
	writeFixture(t, filepath.Join(resources, "dicts", "wubi86", "pinyin.txt"), pinyin)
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

func TestIndependentCharacterReadings(t *testing.T) {
	w, p, err := loadInternalRows("..")
	if err != nil {
		t.Fatal(err)
	}
	d := newDictionary(w, p)
	for char, readings := range map[rune][]string{'重': {"zhong", "chong"}, '行': {"xing", "hang"}, '乐': {"le", "yue"}, '女': {"nv"}} {
		for _, reading := range readings {
			if !contains(d.Readings(char), reading) {
				t.Fatalf("missing %c reading %s", char, reading)
			}
		}
	}
	// A new word needs character readings, not an existing phrase-table entry.
	options, err := makeReadings("㐀重", d.Readings)
	if err != nil || options.count < 2 {
		t.Fatalf("new polyphonic phrase: %+v %v", options, err)
	}
}

func TestPersonalPhraseWithoutExternalDictionaries(t *testing.T) {
	// The runtime only loads internal data; no external query provider is needed.
	r, err := NewRuntime("..", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.AddPhrase("㐀重", "qiu chong"); err != nil {
		t.Fatal(err)
	}
	awaitRuntime(t, func() bool { return r.Snapshot().Dictionary.Contains("㐀重") })
	if values := r.Lookup(Pinyin, "qiuchong"); len(values) == 0 || values[0].Text != "㐀重" {
		t.Fatalf("independent Pinyin phrase: %+v", values)
	}
	code := r.Snapshot().Dictionary.reverse["㐀重"]
	if code == "" {
		t.Fatal("new phrase has no generated Wubi code")
	}
	found := false
	for _, value := range r.Lookup(Wubi, code) {
		found = found || value.Text == "㐀重"
	}
	if !found {
		t.Fatal("new phrase cannot be entered with Wubi")
	}
}

func TestHanziMetadataReadings(t *testing.T) {
	levels, rows, err := readHanziMetadata(strings.NewReader("hanzi\tstandard_level\tpinyin\n重\t1\tzhong,chong,zhong\n㐂\t9\t\n"))
	if err != nil || len(levels) != 2 || len(rows) != 2 || rows[0].code != "zhong" || rows[1].code != "chong" {
		t.Fatalf("deduplicated readings and empty reading: %v %+v %v", levels, rows, err)
	}
	for _, value := range []string{"重\t1\tzhòng", "重\t1\tzhong,,chong", "重\t1\tzhong\textra"} {
		if _, _, err := readHanziMetadata(strings.NewReader(value)); err == nil {
			t.Fatalf("accepted invalid reading metadata: %q", value)
		}
	}
}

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
	writeFixture(t, filepath.Join(resources, "dicts/wubi86/wubi.txt"), "不应加载\tzzzz\n")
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
