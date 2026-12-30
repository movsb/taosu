package core

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"taosu/core/filelock"
	"taosu/core/protocol"
)

type SyncConfig struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

func localSyncHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && !ip.Is4In6() && (ip.IsPrivate() || ip.IsLoopback())
}

func (c SyncConfig) identity() (string, error) {
	u, err := url.Parse(c.Server)
	tenant, secret, ok := strings.Cut(c.Token, ".")
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !ok || tenant == "" || secret == "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && localSyncHost(u.Hostname()))) {
		return "", errors.New("请检查同步地址和令牌")
	}
	return strings.TrimRight(c.Server, "/") + "#" + tenant, nil
}

type syncState struct {
	Identity string
	Version  int64
	Counts   map[string]uint64
	Rules    map[string]protocol.SyncRule
	Pending  *protocol.SyncRequest
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}
func writeJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return AtomicWrite(path, data)
}
func (s *UserStore) syncState(c SyncConfig) (*syncState, error) {
	id, err := c.identity()
	if err != nil {
		return nil, err
	}
	st := &syncState{Identity: id, Counts: map[string]uint64{}, Rules: map[string]protocol.SyncRule{}}
	err = readJSON(filepath.Join(s.Directory, "sync-state.json"), st)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if st.Identity != id || st.Counts == nil || st.Rules == nil {
		return nil, errors.New("同步数据与服务器或租户不匹配")
	}
	return st, nil
}

// ConfigureSync is also used by the keyboard, whose sandbox is private.
func (s *UserStore) ConfigureSync(data string) error {
	path := filepath.Join(s.Directory, "sync.json")
	if data == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var c SyncConfig
	if err := json.Unmarshal([]byte(data), &c); err != nil {
		return err
	}
	if _, err := s.syncState(c); err != nil {
		return err
	}
	return writeJSON(path, c)
}

func localRules(u *UserSnapshot) map[string]bool {
	m := map[string]bool{}
	for w := range u.ExcludedWords {
		m[w+"\t"] = true
	}
	for k := range u.ExcludedCodes {
		m[k] = true
	}
	return m
}

func (st *syncState) prepare(u *UserSnapshot) *protocol.SyncRequest {
	req := &protocol.SyncRequest{Batch: rand.Text(), SyncChanges: protocol.SyncChanges{Version: st.Version, Frequencies: map[string]uint64{}}}
	for w, n := range u.Counts {
		if n > st.Counts[w] {
			req.Frequencies[w] = n - st.Counts[w]
		}
	}
	active := localRules(u)
	for k, r := range st.Rules {
		if !active[k] && r.Excluded {
			r.Excluded = false
			req.Exclusions = append(req.Exclusions, r)
		}
	}
	for k := range active {
		r := st.Rules[k]
		if !r.Excluded {
			r.Word, r.Code, _ = strings.Cut(k, "\t")
			r.Excluded = true
			req.Exclusions = append(req.Exclusions, r)
		}
	}
	return req
}

func exchange(ctx context.Context, c SyncConfig, req *protocol.SyncRequest) (protocol.SyncChanges, error) {
	var out protocol.SyncChanges
	body, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.Server, "/")+"/api/v1/sync", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+c.Token)
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(r)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return out, fmt.Errorf("同步 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return out, err
	}
	if json.Unmarshal(raw, &out) != nil || out.Frequencies == nil || !out.Valid() || out.Version < req.Version {
		return out, errors.New("同步响应无效")
	}
	for w, n := range req.Frequencies {
		if out.Frequencies[w] < n {
			return out, errors.New("词频未确认")
		}
	}
	return out, nil
}

// Replay staged replacements before any later disk mutation. A rename consumes
// each staged file, so a crash between renames cannot replay a completed write.
func finishSync(dir string) error {
	stage := filepath.Join(dir, ".sync-commit")
	if _, err := os.Stat(stage); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	for _, name := range []string{"frequencies.txt", "excluded.txt", "sync-state.json"} {
		src := filepath.Join(stage, name)
		if _, err := os.Stat(src); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if err := os.Rename(src, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return os.Remove(stage)
}

func (s *UserStore) withSyncFiles(fn func(*UserSnapshot) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for _, name := range []string{"frequencies", "excluded"} {
		lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp", name+".lock"))
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	if err := finishSync(s.Directory); err != nil {
		return err
	}
	u, err := LoadUser(s.Directory)
	if err != nil {
		return err
	}
	return fn(u)
}

// SyncOnce reports whether the dictionary needs rebuilding. Only the single-sync
// lock is held across the HTTP request. Local input and saves can proceed.
// The durable batch is reused even when the previous response was lost.
func (s *UserStore) SyncOnce(ctx context.Context, c SyncConfig) (bool, error) {
	lock, err := filelock.Acquire(filepath.Join(s.Directory, "tmp/sync.lock"))
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err = s.Save(); err != nil {
		return false, err
	}
	var st *syncState
	replay := false
	err = s.withSyncFiles(func(u *UserSnapshot) error {
		var err error
		st, err = s.syncState(c)
		if err != nil {
			return err
		}
		if st.Pending != nil {
			replay = true
			return nil
		}
		st.Pending = st.prepare(u)
		if len(st.Pending.Frequencies)+len(st.Pending.Exclusions) == 0 {
			return nil
		}
		return writeJSON(filepath.Join(s.Directory, "sync-state.json"), st)
	})
	if err != nil {
		return false, err
	}
	out, err := exchange(ctx, c, st.Pending)
	if err != nil {
		return false, err
	}
	if out.Version == st.Version {
		if len(st.Pending.Frequencies)+len(st.Pending.Exclusions) > 0 {
			return false, errors.New("同步版本未推进")
		}
		return false, nil
	}
	needsReload := len(out.Exclusions) > 0
	err = s.withSyncFiles(func(u *UserSnapshot) error {
		for w, n := range out.Frequencies {
			if u.Counts[w] == 0 {
				needsReload = true
			}
			// Preserve selections saved while the network request was in flight.
			base := saturatingAdd(st.Counts[w], st.Pending.Frequencies[w])
			total := n
			if u.Counts[w] > base {
				total = saturatingAdd(n, u.Counts[w]-base)
			}
			u.Counts[w], st.Counts[w] = total, n
		}
		active := localRules(u)
		sent := map[string]bool{}
		for _, r := range st.Pending.Exclusions {
			sent[r.Key()] = r.Excluded
		}
		for _, r := range out.Exclusions {
			k := r.Key()
			before, ok := sent[k]
			if !ok {
				before = st.Rules[k].Excluded
			}
			if active[k] == before {
				active[k] = r.Excluded
			}
			st.Rules[k] = r
		}
		st.Version, st.Pending = out.Version, nil
		dir := s.Directory
		stage := filepath.Join(dir, ".sync-stage")
		if err := writeJSON(filepath.Join(stage, "sync-state.json"), st); err != nil {
			return err
		}
		if err := AtomicWrite(filepath.Join(stage, "frequencies.txt"), frequencyData(u, true)); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, "excluded.txt"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := AtomicWrite(filepath.Join(stage, "excluded.txt"), ruleData(string(data), active)); err != nil {
			return err
		}
		if err := os.Rename(stage, filepath.Join(dir, ".sync-commit")); err != nil {
			return err
		}
		if err := finishSync(dir); err != nil {
			return err
		}
		s.mu.Lock()
		s.refreshCounts(u.Counts)
		s.mu.Unlock()
		return nil
	})
	if replay && err == nil {
		// A previous batch may predate an entire offline session.
		s.RequestSync()
	}
	return needsReload && err == nil, err
}

// Retain comments and original formatting on unaffected rules.
func ruleData(data string, active map[string]bool) []byte {
	var b strings.Builder
	for _, line := range strings.SplitAfter(data, "\n") {
		body, comment, hasComment := strings.Cut(strings.TrimPrefix(line, "\ufeff"), "#")
		w, code, _ := strings.Cut(strings.TrimSpace(body), "\t")
		key := strings.TrimSpace(w) + "\t" + strings.TrimSpace(code)
		if w == "" || active[key] {
			b.WriteString(line)
			delete(active, key)
		} else if hasComment {
			b.WriteString("#" + comment)
		}
	}
	var added []string
	for k, v := range active {
		if v {
			added = append(added, strings.TrimSuffix(k, "\t"))
		}
	}
	sort.Strings(added)
	if len(added) > 0 {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(strings.Join(added, "\n") + "\n")
	}
	return []byte(b.String())
}
