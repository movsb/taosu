package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"taosu/core"
)

func TestCrossDevice(t *testing.T) {
	s, err := newServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.registry.Close()
	server := httptest.NewServer(s)
	defer server.Close()
	admin := func(args ...string) string {
		result, err := s.manage(args)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	admin("create", "tao")
	admin("create", "other")
	token := func(tenant, label string) core.SyncConfig {
		return core.SyncConfig{Server: server.URL, Token: admin("token", tenant, label)}
	}
	a, b, c := token("tao", "mac"), token("tao", "ios"), token("other", "mac")
	store := func(dir string) *core.UserStore {
		u, err := core.NewUserStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	mac, ios, other := store(t.TempDir()), store(t.TempDir()), store(t.TempDir())
	sync := func(u *core.UserStore, cfg core.SyncConfig) *core.UserSnapshot {
		if _, err := u.SyncOnce(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
		result, err := core.LoadUser(u.Directory)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	mac.Record("桃酥")
	mac.Record("桃酥")
	if err := mac.Exclude("八", "w"); err != nil {
		t.Fatal(err)
	}
	if err := mac.Exclude("坏", ""); err != nil {
		t.Fatal(err)
	}
	sync(mac, a)
	ios.Record("桃酥")
	got := sync(ios, b)
	if got.Counts["桃酥"] != 3 || !got.Excluded("八", "w") || got.Excluded("八", "ww") || !got.Excluded("坏", "") {
		t.Fatal(got)
	}
	if got := sync(other, c); len(got.Counts) != 0 || got.Excluded("坏", "") {
		t.Fatal(got)
	}
	// A stale device must not resurrect a tombstone.
	if err := os.WriteFile(filepath.Join(mac.Directory, "excluded.txt"), []byte("# keep\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sync(mac, a)
	stale := store(t.TempDir())
	if err := stale.Exclude("八", "w"); err != nil {
		t.Fatal(err)
	}
	if got := sync(stale, b); got.Excluded("八", "w") {
		t.Fatal(got)
	}
	if got := sync(ios, b); got.Excluded("八", "w") || got.Excluded("坏", "") {
		t.Fatal(got)
	}
	if _, err := mac.SyncOnce(context.Background(), c); err == nil {
		t.Fatal("tenant switch accepted")
	}
	admin("revoke", "tao", "ios")
	if _, err := ios.SyncOnce(context.Background(), b); err == nil {
		t.Fatal("revoked token accepted")
	}
}

func TestLostResponse(t *testing.T) {
	s, err := newServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.registry.Close()
	if _, err = s.manage([]string{"create", "a"}); err != nil {
		t.Fatal(err)
	}
	token, err := s.manage([]string{"token", "a", "test"})
	if err != nil {
		t.Fatal(err)
	}
	first := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if first {
			first = false
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Error(rec.Code)
			}
			w.WriteHeader(503)
			return
		}
		s.ServeHTTP(w, r)
	}))
	defer server.Close()
	cfg := core.SyncConfig{Server: server.URL, Token: token}
	dir := t.TempDir()
	u, _ := core.NewUserStore(dir)
	u.Record("桃")
	if _, err := u.SyncOnce(context.Background(), cfg); err == nil {
		t.Fatal("expected lost reply")
	}
	u, _ = core.NewUserStore(dir)
	u.Record("桃")
	for range 2 {
		if _, err := u.SyncOnce(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
	}
	other, _ := core.NewUserStore(t.TempDir())
	if _, err := other.SyncOnce(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	snap, _ := core.LoadUser(other.Directory)
	if snap.Counts["桃"] != 2 {
		t.Fatal(snap.Counts)
	}
}

func TestConcurrentUploads(t *testing.T) {
	s, err := newServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.registry.Close()
	if _, err := s.manage([]string{"create", "family"}); err != nil {
		t.Fatal(err)
	}
	token, err := s.manage([]string{"token", "family", "test"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s)
	defer server.Close()
	cfg := core.SyncConfig{Server: server.URL, Token: token}
	results := make(chan error, 6)
	for range cap(results) {
		u, err := core.NewUserStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		u.Record("词")
		go func() {
			_, err := u.SyncOnce(context.Background(), cfg)
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	reader, _ := core.NewUserStore(t.TempDir())
	if _, err := reader.SyncOnce(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	got, _ := core.LoadUser(reader.Directory)
	if got.Counts["词"] != 6 {
		t.Fatal(got.Counts)
	}
}

// Exercise the actual desktop and keyboard workers, including publication of
// new Wubi candidates and application of a remote exclusion without restart.
func TestDesktopToKeyboard(t *testing.T) {
	s, err := newServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.registry.Close()
	if _, err = s.manage([]string{"create", "test"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s)
	defer server.Close()
	config := func(label string) string {
		token, err := s.manage([]string{"token", "test", label})
		if err != nil {
			t.Fatal(err)
		}
		return `{"server":"` + server.URL + `","token":"` + token + `"}`
	}
	dir := t.TempDir()
	wubi := filepath.Join(dir, "wubi.txt")
	pinyin := filepath.Join(dir, "pinyin.txt")
	for path, data := range map[string]string{wubi: "你\twq\n好\tvbg\n", pinyin: "你\tni\n好\thao\n"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	base, err := core.LoadDictionary(wubi, pinyin)
	if err != nil {
		t.Fatal(err)
	}
	r, err := core.NewRuntime(t.TempDir(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.AddPhrase("你好", "ni hao"); err != nil {
		t.Fatal(err)
	}
	if err = r.Exclude("好", "vbg"); err != nil {
		t.Fatal(err)
	}
	if err = r.Usage.ConfigureSync(config("desktop")); err != nil {
		t.Fatal(err)
	}
	r.Usage.RequestSync()
	await := func(test func() bool) {
		deadline := time.Now().Add(5 * time.Second)
		for !test() {
			if time.Now().After(deadline) {
				t.Fatal("sync timed out")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	await(func() bool { _, err := os.Stat(filepath.Join(dir, "tmp/sync-status.txt")); return err == nil })
	k, err := core.NewKeyboard(base, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = k.Usage.ConfigureSync(config("ios")); err != nil {
		t.Fatal(err)
	}
	k.Worker.Start()
	defer k.Worker.Stop()
	await(func() bool { return len(k.Lookup(core.Wubi, "wqvb")) == 1 })
	if len(k.Lookup(core.Wubi, "vbg")) > 0 {
		t.Fatal("excluded code returned")
	}
}
