package externaldicts

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taosu/internal/externaldicts/engine"
)

type redirectTransport func(*http.Request) (*http.Response, error)

func (f redirectTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDefaultWanxiangUpdaterPublishesOnlyCompleteBundle(t *testing.T) {
	requests := 0
	fail, updated := false, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if strings.HasSuffix(r.URL.Path, "/LICENSE") {
			fmt.Fprint(w, "CC BY 4.0 fixture license")
			return
		}
		if fail && strings.HasSuffix(r.URL.Path, "/jichu.dict.yaml") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		word, reading := "原词", "yuán cí"
		if updated {
			word, reading = "新词", "xīn cí"
		}
		fmt.Fprintf(w, "---\n...\n%s\t%s\t10\n", word, reading)
	}))
	defer server.Close()
	client := server.Client()
	transport := client.Transport
	client.Transport = redirectTransport(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		redirect, err := http.NewRequestWithContext(r.Context(), r.Method, server.URL+r.URL.Path, nil)
		if err != nil {
			return nil, err
		}
		copy.URL = redirect.URL
		return transport.RoundTrip(copy)
	})
	u := Updater{Directory: filepath.Join(t.TempDir(), "dicts"), Client: client}
	now := time.Now()
	if _, err := u.Check(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(u.Directory, "wanxiang.tsv")
	original, err := os.ReadFile(path)
	if err != nil || string(original) != "原词\tyuan ci\n" {
		t.Fatalf("bundle=%q, %v", original, err)
	}
	files, _ := filepath.Glob(filepath.Join(u.Directory, "*.txt"))
	if len(files) != 0 {
		t.Fatalf("individual tables leaked into the query directory: %v", files)
	}
	before := requests
	if _, err := u.Check(context.Background(), now.Add(time.Second)); err != nil || requests != before {
		t.Fatalf("restart re-downloaded data: %v, requests=%d/%d", err, requests, before)
	}
	fail, updated = true, true
	if _, err := u.Check(context.Background(), now.Add(engine.CheckInterval)); err == nil {
		t.Fatal("accepted partial update")
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, original) {
		t.Fatal("failed update replaced the complete bundle")
	}
	fail = false
	if _, err := u.Check(context.Background(), now.Add(engine.CheckInterval+engine.RetryInterval)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "新词\txin ci\n" {
		t.Fatalf("retry did not publish completed update: %q", got)
	}
}

type testProvider struct {
	name  string
	delay time.Duration
	err   error
	calls int
}

func (p *testProvider) Name() string { return p.name }
func (p *testProvider) Check(ctx context.Context, now time.Time, directory string, client *http.Client) (time.Duration, error) {
	p.calls++
	if p.err == nil {
		// Providers control their own output format and merging policy.
		if err := os.WriteFile(filepath.Join(directory, p.name+".custom"), []byte(p.name), 0600); err != nil {
			return p.delay, err
		}
	}
	return p.delay, p.err
}

func TestProvidersHaveIndependentRulesAndFailures(t *testing.T) {
	alpha := &testProvider{name: "alpha", delay: engine.RetryInterval, err: fmt.Errorf("download failed")}
	beta := &testProvider{name: "beta", delay: engine.CheckInterval}
	u := Updater{Directory: t.TempDir(), Providers: []Provider{alpha, beta}}
	if delay, err := u.Check(context.Background(), time.Now()); err == nil || delay != engine.RetryInterval {
		t.Fatalf("retry schedule: %v, %v", delay, err)
	}
	if alpha.calls != 1 || beta.calls != 1 {
		t.Fatal("one provider blocked another")
	}
	if data, _ := os.ReadFile(filepath.Join(u.Directory, "beta.custom")); string(data) != "beta" {
		t.Fatal("provider-specific publication did not run")
	}
}
