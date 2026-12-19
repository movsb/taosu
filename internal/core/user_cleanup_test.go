package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartupCleansPersonalDictionaryFiles(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(resources, "dicts/internal/wubi.txt"), "甲\taaaa\n乙\tbbbb\n八\twty\n")
	manual := filepath.Join(directory, "manual.txt")
	excluded := filepath.Join(directory, "excluded.txt")
	writeFixture(t, manual, "# personal\n甲\tjia\n乙甲\tyi jia\n")
	writeFixture(t, excluded, "# hidden\n甲\n乙\tbbbb\n八\tw\n八\twty\n八\n甲\tbbbb\n旧词\n旧词\taaaa\n乙甲\n")
	r, err := NewRuntime(resources, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, want := range map[string]string{
		manual:   "# personal\n乙甲\tyi jia\n",
		excluded: "# hidden\n甲\n乙\tbbbb\n八\twty\n八\n",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
	if r.Snapshot().User.Manual["甲"] != "" || r.Snapshot().User.Excluded("乙甲", "") || len(r.Lookup(Pinyin, "yijia")) != 1 {
		t.Fatal("startup snapshot did not reflect cleanup")
	}
	if r.Snapshot().User.ExcludedCodes["八\tw"] || !r.Snapshot().User.ExcludedCodes["八\twty"] || r.Snapshot().User.ExcludedCodes["甲\tbbbb"] {
		t.Fatal("code exclusions were not checked against exact internal word/code pairs")
	}
	writeFixture(t, manual, "甲\tjia\n乙甲\tyi jia\n")
	before := r.Snapshot()
	r.RequestReload()
	awaitRuntime(t, func() bool { return r.Snapshot() != before && !r.Busy() })
	if r.Snapshot().User.Manual["甲"] == "" {
		t.Fatal("ordinary reload unexpectedly cleaned manual entries")
	}
}

func TestCleanupPreservesMalformedFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "manual.txt")
	original := "甲\tjia\n错误行\n"
	writeFixture(t, path, original)
	store, err := NewUserStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := store.cleanDictionaryFiles(map[string]bool{"甲": true}, nil); changed || err == nil {
		t.Fatalf("changed=%v, err=%v", changed, err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Fatal("malformed file was modified")
	}
}
