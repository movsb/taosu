package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"taosu/dicts"
)

func writeFixture(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestQueryIndices(t *testing.T) {
	directory := t.TempDir()
	response := queryResponse{Words: []string{"甲乙", "新词"}, Readings: map[string][]string{"乙": {"yi"}, "甲": {"jia", "ga"}}}
	if err := writeQueryIndices(directory, response); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]indexItem{
		"words.index":    {{text: "甲乙"}, {text: "新词"}},
		"readings.index": {{text: "yi", code: "乙"}, {text: "jia", code: "甲"}, {text: "ga", code: "甲"}},
	} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		count := binary.LittleEndian.Uint64(data[8:16])
		size := binary.LittleEndian.Uint64(data[16:24])
		if string(data[:8]) != "TAOSIDX1" || count != uint64(len(want)) || uint64(len(data)) != 24+count*24+size {
			t.Fatalf("invalid index header for %s", name)
		}
		blob := data[24+count*24:]
		for i, expected := range want {
			row := data[24+i*24:]
			textStart, textLength := binary.LittleEndian.Uint32(row), binary.LittleEndian.Uint32(row[4:])
			codeStart, codeLength := binary.LittleEndian.Uint32(row[8:]), binary.LittleEndian.Uint32(row[12:])
			got := indexItem{string(blob[textStart : textStart+textLength]), string(blob[codeStart : codeStart+codeLength])}
			if got != expected {
				t.Fatalf("%s row %d: %+v; want %+v", name, i, got, expected)
			}
		}
	}
	if err := writeQueryIndices(directory, queryResponse{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(directory, "words.index"))
	if len(data) != 24 {
		t.Fatal("empty query must produce a valid empty index")
	}
}

func TestNormalizedExternalQuery(t *testing.T) {
	resources, data := t.TempDir(), t.TempDir()
	internal := filepath.Join(resources, "dicts", "internal", "characters")
	writeFixture(t, internal, "wubi.txt", "重\ttg\n重\ttgjf\n中\tkhkk\n国\tlgyi\n人\twwww\n山\tmmmm\n")
	writeFixture(t, internal, "pinyin.txt", "重\tzhong\n重\tchong\n中\tzhong\n国\tguo\n人\tren\n山\tshan\n")
	writeFixture(t, filepath.Join(data, "dicts"), "words.txt", "重中\tchóng zhōng\n重中国\t\n重中国人\t\n重中国中人\t\n重山\t\n外部未知\twai bu wei zhi\n")
	writeFixture(t, filepath.Join(data, "external"), "words.txt", "重中\tzhong zhong\n中重\tzhong chong\n")
	// Legacy roots outside internal must never affect generated codes.
	writeFixture(t, resources, "wubi.txt", "重\tabcd\n")
	for code, want := range map[string][]string{
		"tgkh": {"重中"}, "tklg": {"重中国"}, "tklw": {"重中国人", "重中国中人"}, "khtg": {"中重"}, "tgmm": {"重山"},
	} {
		got, err := queryDetailed(resources, data, code)
		if err != nil || !reflect.DeepEqual(got.Words, want) {
			t.Fatalf("%s: %+v, %v; want %v", code, got, err, want)
		}
		if len(got.Readings["重"]) != 2 {
			t.Fatalf("missing readings: %+v", got.Readings)
		}
	}
	for _, code := range []string{"chong'zhong", "zhongzhong", "chongshan"} {
		got, err := queryByMode(resources, data, code, true)
		if err != nil || len(got.Words) == 0 {
			t.Fatalf("Pinyin %s: %+v %v", code, got, err)
		}
	}
	if got, err := queryByMode(resources, data, "waibuweizhi", true); err != nil || !reflect.DeepEqual(got.Words, []string{"外部未知"}) {
		t.Fatalf("Pinyin without Wubi roots: %+v %v", got, err)
	}
	writeFixture(t, data, "excluded.txt", "重中\ttgkh\n中重\n")
	if got, err := query(resources, data, "tgkh"); err != nil || len(got) != 0 {
		t.Fatalf("code exclusion: %v %v", got, err)
	}
	if got, err := queryByMode(resources, data, "chongzhong", true); err != nil || len(got.Words) == 0 || got.Words[0] != "重中" {
		t.Fatalf("Wubi exclusion affected Pinyin: %+v %v", got, err)
	}
	for _, code := range []string{"", "abcde", "a?", "AB", "../"} {
		if _, err := query(resources, data, code); err == nil {
			t.Fatalf("accepted invalid code %q", code)
		}
	}
}

func TestPinyinExpansion(t *testing.T) {
	resources, data := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(data, "dicts"), "words.txt", "西安市\txi an shi\n先\txian\n西安\txi an\n")
	writeFixture(t, filepath.Join(data, "external"), "words.txt", "西安\txi an\n西岸\txi an\n")
	writeFixture(t, data, "excluded.txt", "西岸\n")
	for code, want := range map[string][]string{
		"xi'an": {"西安", "西安市"}, "xian": {"先", "西安", "西安市"},
	} {
		got, err := queryByMode(resources, data, code, true)
		if err != nil || !reflect.DeepEqual(got.Words, want) {
			t.Fatalf("%s: %+v %v", code, got, err)
		}
	}
}

func TestMissingOptionalDirectories(t *testing.T) {
	resources := t.TempDir()
	got, err := query(resources, filepath.Join(t.TempDir(), "absent"), "a")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := query(filepath.Join(resources, "absent"), t.TempDir(), "a"); err == nil {
		t.Fatal("missing resources should fail")
	}
}

func TestEmbeddedQueryWithoutLooseDictionaries(t *testing.T) {
	if dicts.Files == nil {
		t.Skip("fixture build")
	}
	resources, data := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(data, "external"), "words.txt", "中国\tzhong guo\n")
	for mode, code := range map[bool]string{false: "khlg", true: "zhong'guo"} {
		got, err := queryByModeFS(resources, data, code, mode, dicts.Files)
		if err != nil || !reflect.DeepEqual(got.Words, []string{"中国"}) {
			t.Fatalf("embedded external query: %+v %v", got, err)
		}
	}
}

func TestResourceDirectory(t *testing.T) {
	for _, test := range []struct{ executable, platform, want string }{
		{"/Applications/桃酥.app/Contents/MacOS/TaosuQuery", "darwin", "/Applications/桃酥.app/Contents/Resources"},
		{"/tmp/TaosuQuery", "darwin", "/tmp"},
		{"/package/TaosuQuery.exe", "windows", "/package/resources"},
		{"/tmp/TaosuQuery", "linux", "/tmp"},
	} {
		if got := resourceDirectory(filepath.FromSlash(test.executable), test.platform); got != filepath.FromSlash(test.want) {
			t.Fatalf("%s: %s, want %s", test.platform, got, test.want)
		}
	}
}

func TestInstallationExternalDictionariesAreIgnored(t *testing.T) {
	if dicts.Files == nil {
		t.Skip("fixture build")
	}
	resources, data := t.TempDir(), t.TempDir()
	for _, directory := range []string{"external", "dicts/external/bundle"} {
		writeFixture(t, filepath.Join(resources, directory), "legacy.txt", "中国\tzhong guo\n")
	}
	got, err := queryByModeFS(resources, data, "zhongguo", true, dicts.Files)
	if err != nil || len(got.Words) != 0 {
		t.Fatalf("loaded an installation external dictionary: %+v %v", got, err)
	}
	writeFixture(t, filepath.Join(data, "dicts"), "downloaded.txt", "中国\tzhong guo\n")
	got, err = queryByModeFS(resources, data, "zhongguo", true, dicts.Files)
	if err != nil || !reflect.DeepEqual(got.Words, []string{"中国"}) {
		t.Fatalf("did not load user downloaded dictionary: %+v %v", got, err)
	}
}
