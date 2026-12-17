package externaldicts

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
	u := Updater{Directory: directory, Client: server.Client(), Sources: []Source{{Name: "fixture", URL: server.URL, LicenseURL: server.URL + "/LICENSE", Pinyin: true}}}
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
	if delay := check(now, false); delay != week {
		t.Fatalf("initial delay=%v", delay)
	}
	assertBody(original)
	notes, _ := os.ReadFile(filepath.Join(directory, "fixture.md"))
	if !strings.Contains(string(notes), "copyright") || !strings.Contains(string(notes), "fixture license") {
		t.Fatalf("missing attribution/license: %s", notes)
	}
	check(now.Add(week-time.Second), false)
	if requests != 1 {
		t.Fatal("restart or early timer made an unnecessary request")
	}
	check(now.Add(week), false)
	if requests != 2 || licenses != 1 || lastCondition != `"v1"` {
		t.Fatalf("conditional check: requests=%d licenses=%d header=%s", requests, licenses, lastCondition)
	}
	assertBody(original)
	// HTTP failure and invalid body must both retain the complete usable file.
	status = http.StatusBadGateway
	at := now.Add(2 * week)
	if delay := check(at, true); delay != retry {
		t.Fatalf("failure retry=%v", delay)
	}
	check(at.Add(time.Minute), false)
	if requests != 3 {
		t.Fatal("failed requests retried too early")
	}
	assertBody(original)
	status, etag, body = http.StatusOK, `"v2"`, "<html>bad gateway</html>"
	check(at.Add(retry), true)
	assertBody(original)
	body = "---\n...\n你好啊\tni hao a\t1\n女\tnv\t1\n"
	check(at.Add(2*retry), false)
	assertBody("你好啊\tni hao a\n女\tnv\n")
	// Missing managed dictionaries are restored immediately, without validators.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(at.Add(2*retry+time.Second), false)
	if lastCondition != "" {
		t.Fatal("sent validators for a missing local dictionary")
	}
	assertBody("你好啊\tni hao a\n女\tnv\n")
	// A user edit is retained and never sent as a matching cached version.
	if err := os.WriteFile(path, []byte("个人修改\t\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := requests
	check(at.Add(week+3*retry), true)
	assertBody("个人修改\t\n")
	if requests != before {
		t.Fatal("contacted upstream for a user-modified file")
	}
	stateData, _ := os.ReadFile(filepath.Join(directory, ".updates.json"))
	var state map[string]record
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
	u := Updater{Directory: directory, Client: server.Client(), Sources: []Source{{Name: "custom", URL: server.URL}}}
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
	u := Updater{Directory: directory, Client: server.Client(), Sources: []Source{{Name: "fixture", URL: server.URL}}}
	now := time.Now()
	for _, at := range []time.Time{now, now.Add(week)} {
		if _, err := u.Check(context.Background(), at); err != nil {
			t.Fatal(err)
		}
	}
	editDuringRequest = true
	if _, err := u.Check(context.Background(), now.Add(2*week)); err == nil {
		t.Fatal("overwrote edit during request")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "用户编辑\t\n" {
		t.Fatal("lost concurrent edit")
	}
}

func TestNormalizeRejectsInvalidAndEmptyDownloads(t *testing.T) {
	for _, input := range []string{"", "<html>error</html>", "---\n...\n", "---\n...\n<html>error</html>\n", "---\n...\n甲\tni\n\x00bad\tx\n"} {
		if _, _, err := normalize([]byte(input), true); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	input := "\ufeff# copyright\r\n---\r\n...\r\n甲\tjiǎ\t1\r\n甲\tjiǎ\t2\r\n女\tnǚ\t1\n\tcokg\t10\n\u3000\tcokg\n两个火\n<kbd></kbd>\tkbd"
	for pinyin, want := range map[bool]string{true: "甲\tjia\n女\tnv\n两个火\t\n<kbd></kbd>\tkbd\n", false: "甲\t\n女\t\n两个火\t\n<kbd></kbd>\t\n"} {
		got, notes, err := normalize([]byte(input), pinyin)
		if err != nil || string(got) != want || !strings.Contains(string(notes), "copyright") {
			t.Fatalf("normalize=%q, %s, %v", got, notes, err)
		}
	}
}

func TestRunCancelsActiveDownloadAndReleasesLock(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	u := Updater{Directory: t.TempDir(), Client: server.Client(), Sources: []Source{{Name: "fixture", URL: server.URL}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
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
