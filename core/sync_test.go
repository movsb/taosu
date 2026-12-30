package core

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"taosu/core/protocol"

	"os"
	"path/filepath"
	"testing"
)

func TestFrequencySupplementAndRecovery(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, ".sync-commit")
	writeFixture(t, filepath.Join(stage, "frequencies.txt"), "你好\t3\n你你\t1\n好好\t2\n")
	writeFixture(t, filepath.Join(stage, "excluded.txt"), "你你\twqwq\n好好\n")
	base := newDictionary([]dictionaryRow{{text: "你", code: "wq"}, {text: "好", code: "vbg"}}, nil)
	k, err := NewKeyboard(base, dir)
	if err != nil {
		t.Fatal(err)
	}
	u, err := LoadUser(dir)
	if err != nil {
		t.Fatal(err)
	}
	desktop, _ := MergeDictionary(base, u, false)
	for _, lookup := range []Lookup{k.Lookup, desktop.Lookup} {
		if got := lookup(Wubi, "wqvb"); len(got) != 1 || got[0].Text != "你好" {
			t.Fatal(got)
		}
		if len(lookup(Pinyin, "nihao"))+len(lookup(Wubi, "wqwq"))+len(lookup(Wubi, "vbvb")) != 0 {
			t.Fatal("unexpected generated candidate")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "manual.txt")); !os.IsNotExist(err) {
		t.Fatal("wrote manual.txt")
	}
}

func TestSyncHTTPHosts(t *testing.T) {
	for host, allowed := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "[::1]": true,
		"10.1.2.3": true, "172.16.0.1": true, "172.31.255.254": true,
		"192.168.1.2": true, "[fd12::1]": true, "[fc00::1]": true,
		"172.15.255.255": false, "172.32.0.1": false, "192.169.0.1": false,
		"192.168.1.2.example.com": false, "10.0.0.1@localhost": false,
		"8.8.8.8": false, "[2001:db8::1]": false, "169.254.1.1": false,
	} {
		_, err := (SyncConfig{Server: "http://" + host + ":8080", Token: "foo.bar"}).identity()
		if (err == nil) != allowed {
			t.Errorf("host %s: allowed=%v, err=%v", host, allowed, err)
		}
	}
}

func TestSyncConfigAndRuleComments(t *testing.T) {
	s, _ := NewUserStore(t.TempDir())
	if err := s.ConfigureSync(`{"server":"http://example.com","token":"foo.bar"}`); err == nil {
		t.Fatal("accepted plaintext remote")
	}
	if err := s.ConfigureSync(`{"server":"https://example.com","token":"foo.bar"}`); err != nil {
		t.Fatal(err)
	}
	got := ruleData("# note\n八\tw\n你 # comment\n", map[string]bool{"八\tw": true, "好\t": true})
	if string(got) != "# note\n八\tw\n# comment\n好\n" {
		t.Fatal(string(got))
	}
}

func TestKeyboardKeychainSyncAndSingleReset(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "frequencies.txt"), "桃酥\t4\n")
	writeFixture(t, filepath.Join(dir, "excluded.txt"), "八\tw\n")
	writeFixture(t, filepath.Join(dir, "sync-state.json"), `{"Identity":"old"}`)
	k, err := NewKeyboard(newDictionary(nil, nil), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Worker.Stop()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req protocol.SyncRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Header.Get("Authorization") != "Bearer tenant.test" {
			t.Error("bad request", err)
			w.WriteHeader(400)
			return
		}
		if req.Version == 0 {
			if req.Frequencies["桃酥"] != 4 || len(req.Exclusions) != 1 {
				t.Error("missing local data")
			}
			io.WriteString(w, `{"version":1,"frequencies":{"桃酥":4},"exclusions":[{"word":"八","code":"w","excluded":true,"version":1}]}`)
		} else {
			if len(req.Frequencies)+len(req.Exclusions) > 0 {
				t.Error("duplicate upload")
			}
			io.WriteString(w, `{"version":1,"frequencies":{}}`)
		}
	}))
	defer server.Close()
	req := `{"server":"` + server.URL + `","token":"tenant.test","revision":"test","force":true`
	result := make(chan bool, 2)
	notify := func(id string, ok bool) { result <- id == "test" && ok }
	if err := k.StartSync(req+"}", notify); err == nil {
		t.Fatal("accepted changed tenant")
	}
	reset := "0123456789abcdef0123456789abcdef"
	for range 2 {
		if err := k.StartSync(req+`,"reset":"`+reset+`"}`, notify); err != nil {
			t.Fatal(err)
		}
		select {
		case ok := <-result:
			if !ok {
				t.Fatal("sync failed")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no receipt")
		}
		k.Worker.Stop()
	}
	if data, err := os.ReadFile(filepath.Join(dir, "sync-state."+reset+".bak")); err != nil || string(data) != `{"Identity":"old"}` {
		t.Fatal("reset replayed", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sync.json")); !os.IsNotExist(err) {
		t.Fatal("persisted plaintext config")
	}
}
