package core

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestIndependentCharacterReadings(t *testing.T) {
	w, p, err := loadInternalRows(filepath.Join("..", ".."))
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
	r, err := NewRuntime(filepath.Join("..", ".."), t.TempDir())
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
