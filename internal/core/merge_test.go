package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMergeProtectsShortCodesAndRoots(t *testing.T) {
	base, err := ReadDictionary(strings.NewReader("你\twq\t1\n你\twqiy\t5\n好\tvb\n好\tvbg\n好\tzvbg\t100\n旧词\twqvb\t20\n短码\twq\t10\n"), strings.NewReader("你好\tni hao\t100\n旧词\tjiu ci\t2\n你龘\tni da\n你龘\tni ta\n"))
	if err != nil {
		t.Fatal(err)
	}
	user, _ := LoadUser(t.TempDir())
	d, report := MergeDictionary(base, user, true)
	if report.AddedPhrases != 1 || report.SkippedPhrases != 1 || report.Added[0].Code != "wqvb" || report.Added[0].Roots["好"] != "vbg" {
		t.Fatalf("%+v", report)
	}
	if d.Lookup(Wubi, "wq")[0].Text != "短码" || d.Lookup(Wubi, "wqvb")[0].Text != "你好" {
		t.Fatal("short code protection or frequency ranking")
	}
	if len(report.Changes) != 1 || report.Changes[0].Before != "旧词" || report.Changes[0].After != "你好" {
		t.Fatal(report.Changes)
	}
	if base.Contains("你好") {
		t.Fatal("mutated base snapshot")
	}
	disabled, _ := MergeDictionary(base, user, false)
	if disabled.Contains("你好") || disabled.Lookup(Wubi, "wqvb")[0].Text != "旧词" {
		t.Fatal("disabled merge")
	}
	user.ExcludedCodes["你好\twqvb"] = true
	d, _ = MergeDictionary(base, user, true)
	if d.Contains("你好") {
		t.Fatal("ignored code exclusion")
	}
	delete(user.ExcludedCodes, "你好\twqvb")
	user.ExcludedWords["你好"] = true
	d, _ = MergeDictionary(base, user, true)
	if d.Contains("你好") || len(d.Lookup(Pinyin, "nihao")) != 0 {
		t.Fatal("ignored word exclusion")
	}
	dir := t.TempDir()
	if err := report.Write(dir); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "dictionary-merge-report.json"))
	var parsed MergeReport
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.AddedPhrases != 1 || parsed.Skipped[0].Missing[0] != "龘" {
		t.Fatal(string(data), err)
	}
}
func TestPhraseCode(t *testing.T) {
	roots := map[rune]string{'你': "wqiy", '好': "vbg", '世': "anv", '界': "lwj"}
	for word, want := range map[string]string{"你好": "wqvb", "你好世": "wvan", "你好世界": "wval", "你": "", "你A": "", "你龘": ""} {
		if got := PhraseCode(word, roots); got != want {
			t.Errorf("%s: %s, want %s", word, got, want)
		}
	}
}
func TestRealDictionaryMerge(t *testing.T) {
	resources := realDictionaryDirectory()
	if _, err := os.Stat(filepath.Join(resources, "wubi86_jidian.txt")); os.IsNotExist(err) {
		t.Skip("未下载实际词库")
	}
	base, err := LoadDictionary(filepath.Join(resources, "wubi86_jidian.txt"), filepath.Join(resources, "pinyin_simp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	user, _ := LoadUser(t.TempDir())
	d, report := MergeDictionary(base, user, true)
	if report.AddedPhrases < 10000 || report.ProtectedShortCodes < 1000 || len(d.Lookup(Wubi, "wq")) == 0 || len(d.Lookup(Pinyin, "nihao")) == 0 {
		t.Fatal(report.Summary())
	}
	t.Logf("原词条 %d，新增 %d，简码组 %d", report.OriginalEntries, report.AddedPhrases, report.ProtectedShortCodes)
}

func TestRealDictionaryPreservesAllShortCodes(t *testing.T) {
	resources := realDictionaryDirectory()
	if _, err := os.Stat(filepath.Join(resources, "wubi86_jidian.txt")); os.IsNotExist(err) {
		t.Skip("未下载实际词库")
	}
	base, err := LoadDictionary(filepath.Join(resources, "wubi86_jidian.txt"), filepath.Join(resources, "pinyin_simp.txt"))
	if err != nil {
		t.Fatal(err)
	}
	user, _ := LoadUser(t.TempDir())
	original, _ := MergeDictionary(base, user, false)
	merged, _ := MergeDictionary(base, user, true)
	codes := make(map[string]bool)
	for _, row := range original.wubi {
		if !merged.Contains(row.text) {
			t.Fatalf("合并丢失原词条：%s", row.text)
		}
		if len(row.code) < 4 {
			codes[row.code] = true
		}
	}
	exact := func(values []Candidate) string {
		var words []string
		for _, c := range values {
			if c.Exact {
				words = append(words, c.Text)
			}
		}
		return strings.Join(words, "\t")
	}
	for code := range codes {
		if before, after := exact(original.Lookup(Wubi, code)), exact(merged.Lookup(Wubi, code)); before != after {
			t.Fatalf("简码 %s 顺序改变：%s -> %s", code, before, after)
		}
	}
	t.Logf("验证所有 %d 个简码组与原词条保留", len(codes))
}

func realDictionaryDirectory() string {
	if directory := os.Getenv("TAOSU_RESOURCE_DIRECTORY"); directory != "" {
		return directory
	}
	return filepath.Join("..", "..")
}

func TestResidentMergeMatchesImmutableMerge(t *testing.T) {
	resources := realDictionaryDirectory()
	wubi, pinyin := filepath.Join(resources, "wubi86_jidian.txt"), filepath.Join(resources, "pinyin_simp.txt")
	if _, err := os.Stat(wubi); os.IsNotExist(err) {
		t.Skip("未下载实际词库")
	}
	base, err := LoadDictionary(wubi, pinyin)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := LoadUser(t.TempDir())
	want, _ := MergeDictionary(base, user, true)
	w, p, err := loadDictionaryRows(wubi, pinyin)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := mergeDictionaryRows(w, p, user, true)
	for mode, rows := range map[Mode][]dictionaryRow{Wubi: want.wubi, Pinyin: want.pinyin} {
		seen := make(map[string]bool)
		for _, row := range rows {
			if seen[row.code] {
				continue
			}
			seen[row.code] = true
			if !reflect.DeepEqual(got.Lookup(mode, row.code), want.Lookup(mode, row.code)) {
				t.Fatalf("resident merge changed candidate order for mode %d code %s", mode, row.code)
			}
		}
	}
}
