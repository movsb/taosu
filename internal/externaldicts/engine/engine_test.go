package engine_test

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

	"taosu/internal/externaldicts/engine"
	"taosu/internal/externaldicts/wanxiang"
	"taosu/internal/filelock"
)

func TestDownloadWeeklyValidationAndRecovery(t *testing.T) {
	body, etag := "# copyright\n---\nname: fixture\n...\n你好\tnǐ hǎo\t100\n女\tnǚ\t2\n", `"v1"`
	status, requests, licenses := http.StatusOK, 0, 0
	lastCondition := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/LICENSE" {
			licenses++
			fmt.Fprint(w, "fixture license")
			return
		}
		requests++
		lastCondition = r.Header.Get("If-None-Match")
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Last-Modified", "Wed, 01 Jan 2025 00:00:00 GMT")
		if lastCondition == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	directory := t.TempDir()
	u := engine.Downloader{Directory: directory, Client: server.Client(), Sources: []engine.Source{{Name: "fixture", URL: server.URL, LicenseURL: server.URL + "/LICENSE", Convert: wanxiang.Convert}}}
	now := time.Now()
	check := func(at time.Time, wantError bool) time.Duration {
		t.Helper()
		delay, err := u.Check(context.Background(), at)
		if (err != nil) != wantError {
			t.Fatalf("check error=%v, wantError=%v", err, wantError)
		}
		return delay
	}
	path := filepath.Join(directory, "fixture.txt")
	assertBody := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("dictionary=%q %v; want %q", got, err, want)
		}
	}
	original := "你好\tni hao\n女\tnv\n"
	if delay := check(now, false); delay != engine.CheckInterval {
		t.Fatalf("initial delay=%v", delay)
	}
	assertBody(original)
	notes, _ := os.ReadFile(filepath.Join(directory, "fixture.md"))
	if !strings.Contains(string(notes), "copyright") || !strings.Contains(string(notes), "fixture license") {
		t.Fatalf("missing attribution/license: %s", notes)
	}
	check(now.Add(engine.CheckInterval-time.Second), false)
	if requests != 1 {
		t.Fatal("restart or early timer made an unnecessary request")
	}
	check(now.Add(engine.CheckInterval), false)
	if requests != 2 || licenses != 1 || lastCondition != `"v1"` {
		t.Fatalf("conditional check: requests=%d licenses=%d header=%s", requests, licenses, lastCondition)
	}
	assertBody(original)
	// HTTP failure and invalid body must both retain the complete usable file.
	status = http.StatusBadGateway
	at := now.Add(2 * engine.CheckInterval)
	if delay := check(at, true); delay != engine.RetryInterval {
		t.Fatalf("failure engine.RetryInterval=%v", delay)
	}
	check(at.Add(time.Minute), false)
	if requests != 3 {
		t.Fatal("failed requests retried too early")
	}
	assertBody(original)
	status, etag, body = http.StatusOK, `"v2"`, "<html>bad gateway</html>"
	check(at.Add(engine.RetryInterval), true)
	assertBody(original)
	body = "---\n...\n你好啊\tni hao a\t1\n女\tnv\t1\n"
	check(at.Add(2*engine.RetryInterval), false)
	assertBody("你好啊\tni hao a\n女\tnv\n")
	// Missing managed dictionaries are restored immediately, without validators.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(at.Add(2*engine.RetryInterval+time.Second), false)
	if lastCondition != "" {
		t.Fatal("sent validators for a missing local dictionary")
	}
	assertBody("你好啊\tni hao a\n女\tnv\n")
	// A user edit is retained and never sent as a matching cached version.
	if err := os.WriteFile(path, []byte("个人修改\t\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := requests
	check(at.Add(engine.CheckInterval+3*engine.RetryInterval), true)
	assertBody("个人修改\t\n")
	if requests != before {
		t.Fatal("contacted upstream for a user-modified file")
	}
	stateData, _ := os.ReadFile(filepath.Join(directory, ".updates.json"))
	var state map[string]engine.Record
	if err := json.Unmarshal(stateData, &state); err != nil || state["fixture"].ETag != `"v2"` || state["fixture"].Modified == "" {
		t.Fatalf("missing persisted validators: %s %v", stateData, err)
	}
}

func TestExistingFilesLockCancellationAndCorruptState(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		t.Error("should not contact upstream")
	}))
	defer server.Close()
	directory := t.TempDir()
	u := engine.Downloader{Directory: directory, Client: server.Client(), Sources: []engine.Source{{Name: "custom", URL: server.URL, Convert: wanxiang.Convert}}}
	path := filepath.Join(directory, "custom.txt")
	os.WriteFile(path, []byte("用户词库\t\n"), 0600)
	if _, err := u.Check(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if requests != 0 {
		t.Fatal("adopted an unmanaged file")
	}
	lock, err := filelock.Acquire(filepath.Join(directory, ".update.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Check(context.Background(), time.Now()); err == nil {
		t.Fatal("parallel writer was not excluded")
	}
	lock.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := u.Check(ctx, time.Now()); err == nil {
		t.Fatal("cancelled check succeeded")
	}
	os.WriteFile(filepath.Join(directory, ".updates.json"), []byte("invalid"), 0600)
	if _, err := u.Check(context.Background(), time.Now()); err == nil {
		t.Fatal("accepted corrupt state")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "用户词库\t\n" {
		t.Fatal("modified an existing file")
	}
}

func TestLastModifiedAndConcurrentEdit(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "fixture.txt")
	modified := "Wed, 01 Jan 2025 00:00:00 GMT"
	editDuringRequest := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if editDuringRequest {
			os.WriteFile(path, []byte("用户编辑\t\n"), 0600)
		} else if r.Header.Get("If-Modified-Since") == modified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", modified)
		fmt.Fprint(w, "---\n...\n你好\twqvb\n")
	}))
	defer server.Close()
	u := engine.Downloader{Directory: directory, Client: server.Client(), Sources: []engine.Source{{Name: "fixture", URL: server.URL, Convert: wanxiang.Convert}}}
	now := time.Now()
	for _, at := range []time.Time{now, now.Add(engine.CheckInterval)} {
		if _, err := u.Check(context.Background(), at); err != nil {
			t.Fatal(err)
		}
	}
	editDuringRequest = true
	if _, err := u.Check(context.Background(), now.Add(2*engine.CheckInterval)); err == nil {
		t.Fatal("overwrote edit during request")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "用户编辑\t\n" {
		t.Fatal("lost concurrent edit")
	}
}

func TestRunCancelsActiveDownloadAndReleasesLock(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	u := engine.Downloader{Directory: t.TempDir(), Client: server.Client(), Sources: []engine.Source{{Name: "fixture", URL: server.URL, Convert: wanxiang.Convert}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { engine.Run(ctx, u.Check); close(done) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("download was not started")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("download ignored cancellation")
	}
	lock, err := filelock.Acquire(filepath.Join(u.Directory, ".update.lock"))
	if err != nil {
		t.Fatal("worker retained the update lock", err)
	}
	lock.Close()
}

func TestProviderSuppliesItsOwnConversion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "词,拼音")
	}))
	defer server.Close()
	u := engine.Downloader{Directory: t.TempDir(), Client: server.Client(), Sources: []engine.Source{{
		Name: "custom", URL: server.URL,
		Convert: func(raw []byte) ([]byte, []byte, error) {
			return []byte(strings.ReplaceAll(string(raw), ",", "\t") + "\n"), []byte("custom attribution"), nil
		},
	}}}
	if _, err := u.Check(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(u.Directory, "custom.txt")); string(data) != "词\t拼音\n" {
		t.Fatalf("engine imposed provider-specific conversion: %q", data)
	}
}
