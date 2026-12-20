package wanxiang

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taosu/internal/core"
	"taosu/internal/externaldicts/engine"
)

func TestWanxiangSourcesExcludeNonFullPinyinData(t *testing.T) {
	for _, source := range sources() {
		for _, excluded := range []string{"abbrev", "t9_abbrev", "en", "mixed", "cuoyin"} {
			if strings.HasSuffix(source.URL, "/"+excluded+".dict.yaml") {
				t.Fatalf("unexpected dictionary: %s", source.URL)
			}
		}
		if source.Convert == nil || !strings.Contains(source.URL, "amzxyz/rime-wanxiang-data/wanxiang/dicts/") || source.LicenseURL == "" {
			t.Fatalf("not licensed Wanxiang full-Pinyin data: %+v", source)
		}
	}
}

func TestNormalizeRejectsInvalidAndEmptyDownloads(t *testing.T) {
	for _, input := range []string{"", "<html>error</html>", "---\n...\n", "---\n...\n<html>error</html>\n", "---\n...\n甲\tni\n\x00bad\tx\n"} {
		if _, _, err := Convert([]byte(input)); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	input := "\ufeff# copyright\r\n---\r\n...\r\n甲\tjiǎ\t1\r\n甲\tjiǎ\t2\r\n女\tnǚ\t1\n\tcokg\t10\n\u3000\tcokg\n两个火\n<kbd></kbd>\tkbd"
	want := "甲\tjia\n女\tnv\n两个火\t\n<kbd></kbd>\tkbd\n"
	got, notes, err := Convert([]byte(input))
	if err != nil || string(got) != want || !strings.Contains(string(notes), "copyright") {
		t.Fatalf("normalize=%q, %s, %v", got, notes, err)
	}
}

func TestBundleAndRetiredSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/LICENSE" {
			fmt.Fprint(w, "CC BY 4.0 fixture disclaimer")
			return
		}
		if r.URL.Path == "/one" {
			fmt.Fprint(w, "# author\n---\n...\n在调\tzài tiáo\t12\n女\tnǚ\t1\n嗯\tń\t1\n呒\tḿ\t1\n")
		} else {
			fmt.Fprint(w, "---\n...\n在调\tzài tiáo\t99\n在调\tzài diào\t3\n呒\tm̀\t1\n")
		}
	}))
	defer server.Close()
	directory := filepath.Join(t.TempDir(), "dicts")
	cacheDirectory := filepath.Join(directory, "..", "tmp", "fixture")
	sources := []engine.Source{
		{Name: "one", URL: server.URL + "/one", LicenseURL: server.URL + "/LICENSE", Convert: Convert},
		{Name: "two", URL: server.URL + "/two", LicenseURL: server.URL + "/LICENSE", Convert: Convert},
	}
	cache := engine.Downloader{Directory: cacheDirectory, Client: server.Client(), Sources: sources}
	now := time.Now()
	if _, err := cache.Check(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	old := "旧词\tjiu ci\n"
	state := map[string]engine.Record{}
	for _, name := range []string{"base", "ext"} {
		url := "https://raw.githubusercontent.com/iDvel/rime-ice/main/cn_dicts/" + name + ".dict.yaml"
		state[name] = engine.Record{URL: url, Digest: engine.Digest([]byte(old))}
		core.AtomicWrite(filepath.Join(directory, name+".txt"), []byte(old))
		core.AtomicWrite(filepath.Join(directory, name+".md"), []byte("old attribution"))
	}
	// A locally edited old dictionary must survive automatic migration.
	core.AtomicWrite(filepath.Join(directory, "ext.txt"), []byte("用户修改\t\n"))
	data, _ := json.Marshal(state)
	core.AtomicWrite(filepath.Join(directory, ".updates.json"), data)
	u := updater{Directory: directory}
	dictionary := dictionary{Name: "fixture", URL: "https://example.com/data", Notice: "作者：fixture，来源：https://example.com/data，CC BY 4.0，去除声调。\n", Sources: sources,
		RetiredSources: []engine.Source{
			{Name: "base", URL: "https://raw.githubusercontent.com/iDvel/rime-ice/main/cn_dicts/base.dict.yaml"},
			{Name: "ext", URL: "https://raw.githubusercontent.com/iDvel/rime-ice/main/cn_dicts/ext.dict.yaml"},
		},
	}
	if err := u.publish(cacheDirectory, dictionary, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "fixture.tsv")
	got, err := os.ReadFile(path)
	want := "在调\tzai tiao\n女\tnv\n嗯\tn\n呒\tm\n在调\tzai diao\n"
	if err != nil || string(got) != want {
		t.Fatalf("bundle=%q, %v", got, err)
	}
	for _, name := range []string{"base.txt", "base.md"} {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Fatalf("retired file remains: %s", name)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(directory, "ext.txt")); string(data) != "用户修改\t\n" {
		t.Fatal("deleted a user edit")
	}
	notes, _ := os.ReadFile(filepath.Join(directory, "fixture.md"))
	for _, required := range []string{"fixture", dictionary.URL, "CC BY 4.0", "fixture disclaimer", "去除声调"} {
		if !strings.Contains(string(notes), required) {
			t.Fatalf("missing attribution: %s", required)
		}
	}
	// Missing/incomplete cache must not replace the last complete publication.
	os.Remove(filepath.Join(cacheDirectory, "two.txt"))
	if err := u.publish(cacheDirectory, dictionary, now); err == nil {
		t.Fatal("published an incomplete dictionary")
	}
	if data, _ := os.ReadFile(path); string(data) != want {
		t.Fatal("lost the complete bundle after a failed update")
	}
	core.AtomicWrite(path, []byte("自定义\tzi ding yi\n"))
	if err := u.publish(cacheDirectory, dictionary, now); err == nil {
		t.Fatal("overwrote user-modified bundle")
	}
}
