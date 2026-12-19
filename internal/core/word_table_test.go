package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWordTableRuntimeRankingAndReload(t *testing.T) {
	for _, merge := range []string{"true", "false"} {
		t.Run(merge, func(t *testing.T) {
			resources, directory := t.TempDir(), t.TempDir()
			writeFixture(t, filepath.Join(directory, "settings.json"), `{"mergePinyinIntoWubi":`+merge+`}`)
			writeFixture(t, filepath.Join(resources, "dicts", "internal", "characters", "wubi.txt"), "你\twq\n你\twqiy\n泥\tinxn\n拟\trnyw\n好\tvbg\n号\tkgnb\n她\tvbn\n")
			path := filepath.Join(resources, "dicts", "internal", "words", "words_2.tsv")
			// Full codes, not the short code for 你, must determine phrase codes.
			writeFixture(t, path, "word\tpinyin\tfrequency_rank\tvariants\n泥号\tní hào\t100\t\n你好\tnǐ hǎo\t50\t\n拟好\tnǐ hǎo\t10\t\n你号\tnǐ hào、nǐ háo\t20\t\n你她\tnǐ tā\t5\t\n")
			r, err := NewRuntime(resources, directory)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if got := r.Lookup(Pinyin, "nihao"); len(got) != 4 || got[0].Text != "拟好" || got[1].Text != "你号" {
				t.Fatalf("frequency rank or multiple-reading deduplication: %+v", got)
			}
			if got := r.Lookup(Pinyin, "ni'hao"); len(got) != 4 {
				t.Fatalf("syllable boundaries lost: %+v", got)
			}
			if got := r.Lookup(Wubi, "wqvb"); len(got) != 2 || got[0].Text != "你她" {
				t.Fatalf("default Wubi rank: %+v", got)
			}
			r.Usage.Record("你好")
			for mode, code := range map[Mode]string{Wubi: "wqvb", Pinyin: "nihao"} {
				if got := r.Lookup(mode, code); len(got) == 0 || got[0].Text != "你好" {
					t.Fatalf("personal usage must override frequency rank: %+v", got)
				}
			}
			// Replacing the source must remove old words and regenerate new codes.
			writeFixture(t, path, "word\tpinyin\tfrequency_rank\tvariants\n你好\tnǐ hǎo\t50\t\n你好好\tnǐ hǎo hǎo\t10\t\n")
			before := r.Snapshot()
			r.RequestReload()
			awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
			if got := r.Lookup(Wubi, "wqvb"); len(got) != 1 || got[0].Text != "你好" {
				t.Fatalf("generated Wubi code: %+v", got)
			}
			// Personal frequency overrides the default rank for Pinyin completions.
			r.Usage.Record("你好")
			if got := r.Lookup(Pinyin, "nihao"); len(got) != 2 || got[0].Text != "你好" {
				t.Fatalf("personal usage: %+v", got)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			before = r.Snapshot()
			r.RequestReload()
			awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
			if len(r.Lookup(Pinyin, "nihao")) != 0 || len(r.Lookup(Wubi, "wqvb")) != 0 {
				t.Fatal("removed word table remained loaded")
			}
		})
	}
}

func TestWordTableReadings(t *testing.T) {
	for input, want := range map[string]string{"lǜ sè": "lv se", "nǚ'ér": "nv er", "Q1 O4 K": "q o k"} {
		if got, ok := NormalizePinyinReading(input); !ok || got != want {
			t.Fatalf("%q: %q %v", input, got, ok)
		}
	}
	if _, ok := NormalizePinyinReading("未知"); ok {
		t.Fatal("invalid reading accepted")
	}
}

func TestBundledWordTables(t *testing.T) {
	w, p, err := loadInternalRows(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	d := newDictionary(w, p)
	if got := d.Lookup(Wubi, "khlg"); len(got) == 0 {
		t.Fatal("中国 was not generated")
	}
	if got := d.Lookup(Pinyin, "zhong'guo"); len(got) == 0 || got[0].Text != "中国" {
		t.Fatalf("bundled Pinyin: %+v", got)
	}
}

func TestSingleCharacterFrequencyForAllWubiCodeLengths(t *testing.T) {
	for _, merge := range []string{"true", "false"} {
		t.Run(merge, func(t *testing.T) {
			resources, directory := t.TempDir(), t.TempDir()
			writeFixture(t, filepath.Join(directory, "settings.json"), `{"mergePinyinIntoWubi":`+merge+`}`)
			writeFixture(t, filepath.Join(resources, "dicts/internal/characters/wubi.txt"), "云\tf\n去\tf\n云\tfc\n去\tfc\n云\tfcu\n去\tfcu\n云\tfcuu\n去\tfcuu\n")
			writeFixture(t, filepath.Join(resources, "dicts/internal/words/words_1.tsv"), "word\tpinyin\tfrequency_rank\tvariants\n云\tyún\t521\t\n去\tqù\t62\t\n")
			writeFixture(t, filepath.Join(resources, "dicts/metadata/hanzi.tsv"), "云\t1\n去\t1\n")
			r, err := NewRuntime(resources, directory)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			check := func(want string) {
				t.Helper()
				for _, code := range []string{"f", "fc", "fcu", "fcuu"} {
					if got := r.Lookup(Wubi, code); len(got) != 2 || got[0].Text != want {
						t.Fatalf("%s: want %s first, got %+v", code, want, got)
					}
				}
			}
			check("去")
			r.Usage.Record("云")
			check("云")
			r.Usage.Record("去")
			check("去")
			r.Usage.Record("去")
			check("去")
		})
	}
}
