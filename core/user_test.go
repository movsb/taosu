package core

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"taosu/core/filelock"
)

func writeFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := AtomicWrite(path, []byte(text)); err != nil {
		t.Fatal(err)
	}
}
func TestUserFormatsAndValidation(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "excluded.txt"), "\ufeff#注释\r\n坏\n你\twq\n")
	writeFixture(t, filepath.Join(dir, "manual.txt"), "桃酥\tTAO ' su # 读音\n")
	writeFixture(t, filepath.Join(dir, "frequencies.txt"), "你\t3\n你\t2\n好\t-1\n")
	u, err := LoadUser(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Excluded("坏", "") || !u.Excluded("你", "wq") || u.Excluded("你", "wqiy") || u.Manual["桃酥"] != "tao su" || u.Counts["你"] != 3 || u.Counts["好"] != 0 {
		t.Fatalf("%+v", u)
	}
	writeFixture(t, filepath.Join(dir, "manual.txt"), "桃酥\ttao su\n错误\n")
	u, err = LoadUser(dir)
	if err != nil || len(u.Manual) != 0 || len(u.Issues) != 1 {
		t.Fatal(u, err)
	}
	store, err := NewUserStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddPhrase("你好", "ni hao"); err == nil {
		t.Fatal("overwrote invalid existing manual file")
	}
	os.Remove(filepath.Join(dir, "manual.txt"))
	if err := store.AddPhrase("你好", "NI'hao"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddPhrase("你好", "ni hao"); err == nil {
		t.Fatal("duplicate manual word")
	}
	for _, pair := range [][2]string{{"ABC", "a b c"}, {"你好", "ni"}, {"你\n好", "ni hao"}, {"你好", "ni3 hao3"}} {
		if err := store.AddPhrase(pair[0], pair[1]); err == nil {
			t.Fatal("accepted invalid phrase", pair)
		}
	}
	if err := store.Exclude("你好", "abcd"); err != nil {
		t.Fatal(err)
	}
	if err := store.Exclude("你好", "abcde"); err == nil {
		t.Fatal("accepted invalid exclusion")
	}
}
func TestFrequencyMergeAndFailureRecovery(t *testing.T) {
	dir := t.TempDir()
	a, _ := NewUserStore(dir)
	b, _ := NewUserStore(dir)
	a.Record("你")
	a.Record("你")
	b.Record("你")
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	u, err := LoadUser(dir)
	if err != nil || u.Counts["你"] != 3 {
		t.Fatal(u, err)
	}
	a.Record("好")
	lock, err := filelock.Acquire(filepath.Join(dir, "tmp/frequencies.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Save(); err == nil {
		t.Fatal("ignored held OS lock")
	}
	lock.Close()
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	u, _ = LoadUser(dir)
	if u.Counts["你"] != 3 || u.Counts["好"] != 1 {
		t.Fatal(u.Counts)
	}
	if err := a.Exclude("你", ""); err != nil {
		t.Fatal(err)
	}
	a.Record("你")
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "frequencies.txt"))
	if strings.Contains(string(data), "你") {
		t.Fatal(string(data))
	}
	if saturatingAdd(math.MaxUint64, 1) != math.MaxUint64 {
		t.Fatal("overflow")
	}
}
func TestUsageRankingAndIdleSave(t *testing.T) {
	store, _ := NewUserStore(t.TempDir())
	store.Record("你好")
	store.Record("你好")
	store.Record("拟")
	values := []Candidate{{"你", "wq", true}, {"拟", "rn", true}, {"你好", "", false}}
	store.Rank(values, Pinyin, "ni")
	if values[0].Text != "拟" || values[2].Text != "你好" {
		t.Fatal(values)
	}
	original := []Candidate{{"工", "", true}, {"拟", "", true}}
	store.Rank(original, Wubi, "a")
	if original[0].Text != "拟" {
		t.Fatal("short code ignored personal usage")
	}
	if err := store.SaveIfDue(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Directory, "frequencies.txt")); !os.IsNotExist(err) {
		t.Fatal("saved before idle deadline")
	}
	if err := store.SaveIfDue(time.Now().Add(11 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 100; j++ {
				store.Record("并发")
			}
		}()
	}
	workers.Wait()
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	u, _ := LoadUser(store.Directory)
	if u.Counts["并发"] != 400 {
		t.Fatal(u.Counts)
	}
}

func TestTypingDoesNotWaitForBackgroundIO(t *testing.T) {
	store, err := NewUserStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Record("你")
	store.writeMu.Lock()
	defer store.writeMu.Unlock()
	completed := make(chan struct{})
	go func() {
		store.Record("拟")
		values := []Candidate{{Text: "你", Exact: true}, {Text: "拟", Exact: true}}
		store.Rank(values, Pinyin, "ni")
		close(completed)
	}()
	select {
	case <-completed:
	case <-time.After(time.Second):
		t.Fatal("input blocked behind background disk I/O")
	}
}
func TestRecordsDuringSaveAreNotLost(t *testing.T) {
	store, err := NewUserStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Record("并发")
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 1000; j++ {
				store.Record("并发")
			}
		}()
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	workers.Wait()
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	user, err := LoadUser(store.Directory)
	if err != nil || user.Counts["并发"] != 4001 {
		t.Fatal(user, err)
	}
}

func TestStartupCleansPersonalDictionaryFiles(t *testing.T) {
	resources, directory := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(resources, "dicts/wubi86/wubi.txt"), "甲\taaaa\n乙\tbbbb\n八\twty\n")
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
