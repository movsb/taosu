// Package externaldicts maintains loose, on-demand external dictionaries.
package externaldicts

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"taosu/internal/core"
	"taosu/internal/filelock"
)

const (
	week        = 7 * 24 * time.Hour
	retry       = time.Hour
	maxDownload = 128 << 20
)

type Source struct {
	Name, URL, LicenseURL string
	Pinyin                bool
}

func Sources() []Source {
	wubi := "https://raw.githubusercontent.com/KyleBing/rime-wubi86-jidian/master/"
	pinyin := "https://raw.githubusercontent.com/rime/rime-pinyin-simp/master/"
	ice := "https://raw.githubusercontent.com/iDvel/rime-ice/main/"
	var sources []Source
	for _, name := range []string{"wubi86_jidian", "wubi86_jidian_extra", "wubi86_jidian_extra_district"} {
		sources = append(sources, Source{Name: name, URL: wubi + name + ".dict.yaml"})
	}
	sources = append(sources, Source{Name: "pinyin_simp", URL: pinyin + "pinyin_simp.dict.yaml", LicenseURL: pinyin + "LICENSE", Pinyin: true})
	for _, name := range []string{"41448", "8105", "base", "ext", "others", "tencent"} {
		sources = append(sources, Source{Name: name, URL: ice + "cn_dicts/" + name + ".dict.yaml", LicenseURL: ice + "LICENSE", Pinyin: true})
	}
	return sources
}

type record struct {
	URL      string    `json:"url"`
	ETag     string    `json:"etag,omitempty"`
	Modified string    `json:"last_modified,omitempty"`
	Digest   string    `json:"local_sha256,omitempty"`
	Checked  time.Time `json:"checked,omitempty"`
	Next     time.Time `json:"next_check"`
	Failed   bool      `json:"failed,omitempty"`
}

type Updater struct {
	Directory string
	Client    *http.Client
	Sources   []Source
}

// Run persists deadlines so restarting the core does not cause extra downloads.
// The owner cancels and joins this worker before releasing its service lock.
func (u Updater) Run(ctx context.Context) {
	for {
		delay, err := u.Check(ctx, time.Now())
		// Return large download/conversion buffers before sleeping for a week.
		debug.FreeOSMemory()
		if err != nil && ctx.Err() == nil {
			log.Printf("外部词库更新：%v", err)
		}
		if ctx.Err() != nil {
			return
		}
		if delay <= 0 {
			delay = retry
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (u Updater) Check(ctx context.Context, now time.Time) (time.Duration, error) {
	lock, err := filelock.Acquire(filepath.Join(u.Directory, ".update.lock"))
	if err != nil {
		return retry, err
	}
	defer lock.Close()
	statePath := filepath.Join(u.Directory, ".updates.json")
	state := map[string]record{}
	data, err := os.ReadFile(statePath)
	if err == nil {
		if err := json.Unmarshal(data, &state); err != nil || state == nil {
			return retry, fmt.Errorf("更新记录损坏，保留现有文件：%s", statePath)
		}
	} else if !os.IsNotExist(err) {
		return retry, err
	}
	sources := u.Sources
	if sources == nil {
		sources = Sources()
	}
	delay := week
	var failures []error
	for _, source := range sources {
		if ctx.Err() != nil {
			return retry, ctx.Err()
		}
		old := state[source.Name]
		path := filepath.Join(u.Directory, source.Name+".txt")
		info, statErr := os.Lstat(path)
		exists := statErr == nil
		if statErr != nil && !os.IsNotExist(statErr) {
			failures = append(failures, statErr)
			delay = min(delay, retry)
			continue
		}
		if old.Next.After(now) && (exists || old.Failed) {
			delay = min(delay, old.Next.Sub(now))
			continue
		}
		next := old
		next.Next, next.Failed = now.Add(retry), true
		// Never adopt or overwrite a user file, directory or symlink.
		if exists && (!info.Mode().IsRegular() || old.Digest == "" || old.URL != source.URL) {
			next.Next, next.Failed = now.Add(week), false
		} else {
			updated, err := u.update(ctx, source, path, old, exists)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", source.Name, err))
			} else {
				next = updated
				next.Checked, next.Next = now, now.Add(week)
			}
		}
		state[source.Name] = next
		data, err = json.MarshalIndent(state, "", "\t")
		if err == nil {
			err = core.AtomicWrite(statePath, data)
		}
		if err != nil {
			return retry, err
		}
		delay = min(delay, next.Next.Sub(now))
	}
	return delay, errors.Join(failures...)
}

func (u Updater) fetch(ctx context.Context, url string, old record, conditional bool) ([]byte, http.Header, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, false, err
	}
	req.Header.Set("User-Agent", "Taosu-Dictionaries")
	if conditional {
		if old.ETag != "" {
			req.Header.Set("If-None-Match", old.ETag)
		} else if old.Modified != "" {
			req.Header.Set("If-Modified-Since", old.Modified)
		}
	}
	client := u.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, nil, false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && conditional {
		return nil, response.Header, true, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, nil, false, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDownload+1))
	if err != nil {
		return nil, nil, false, err
	}
	if len(data) == 0 || len(data) > maxDownload || !utf8.Valid(data) {
		return nil, nil, false, fmt.Errorf("下载内容为空、过大或不是 UTF-8")
	}
	if response.ContentLength >= 0 && int64(len(data)) != response.ContentLength {
		return nil, nil, false, io.ErrUnexpectedEOF
	}
	return data, response.Header, false, nil
}

func (u Updater) update(ctx context.Context, source Source, path string, old record, exists bool) (record, error) {
	var before []byte
	var err error
	if exists {
		before, err = os.ReadFile(path)
		if err != nil {
			return old, err
		}
		if digest(before) != old.Digest {
			return old, fmt.Errorf("本地词库已修改，保留用户文件")
		}
	}
	data, headers, unchanged, err := u.fetch(ctx, source.URL, old, exists && old.URL == source.URL)
	if err != nil {
		return old, err
	}
	if unchanged {
		old.Failed = false
		return old, nil
	}
	normalized, notes, err := normalize(data, source.Pinyin)
	if err != nil {
		return old, err
	}
	if exists && len(normalized) < len(before)/2 {
		return old, fmt.Errorf("词库异常缩小，保留旧文件")
	}
	if source.LicenseURL != "" {
		license, _, _, err := u.fetch(ctx, source.LicenseURL, record{}, false)
		if err != nil {
			return old, fmt.Errorf("下载许可：%w", err)
		}
		notes = append(notes, []byte("\n\n许可："+source.LicenseURL+"\n\n")...)
		notes = append(notes, license...)
	} else {
		notes = append(notes, []byte("\n\n上游未确认独立许可。\n")...)
	}
	notes = append([]byte("来源："+source.URL+"\n修改：仅保留词条及可选拼音，移除编码、权重与重复行。\n\n"), notes...)
	// Stage attribution before publishing data. No partially written dictionary is visible.
	if err := core.AtomicWrite(strings.TrimSuffix(path, ".txt")+".md", notes); err != nil {
		return old, err
	}
	// Detect edits made during the network request before replacing an owned file.
	current, readErr := os.ReadFile(path)
	if exists && (readErr != nil || !bytes.Equal(current, before)) {
		return old, fmt.Errorf("下载期间本地词库已变化，保留原文件")
	}
	if !exists && !os.IsNotExist(readErr) {
		return old, fmt.Errorf("下载期间目标文件已出现或不可读取，保留原文件")
	}
	if err := ctx.Err(); err != nil {
		return old, err
	}
	if err := core.AtomicWrite(path, normalized); err != nil {
		return old, err
	}
	return record{URL: source.URL, ETag: headers.Get("ETag"), Modified: headers.Get("Last-Modified"), Digest: digest(normalized)}, nil
}

func normalize(data []byte, pinyin bool) ([]byte, []byte, error) {
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	started := false
	var output, notes bytes.Buffer
	seen := map[string]bool{}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if !started {
			notes.WriteString(line + "\n")
			if strings.TrimSpace(line) == "..." {
				started = true
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			if strings.HasPrefix(line, "#") {
				notes.WriteString(line + "\n")
			}
			continue
		}
		fields := strings.Split(line, "\t")
		word := strings.TrimSpace(fields[0])
		// Upstream includes blank entries, literal markup and word-only rows.
		if word == "" {
			continue
		}
		lower := strings.ToLower(word)
		if strings.ContainsRune(word, '\x00') || strings.HasPrefix(lower, "<html") || strings.HasPrefix(lower, "<!doctype") {
			return nil, nil, fmt.Errorf("无效的 Rime 词库行")
		}
		reading := ""
		if pinyin && len(fields) > 1 {
			var variants []string
			for _, variant := range strings.Split(fields[1], "、") {
				variant = strings.ReplaceAll(variant, "'", " ")
				if normalized, ok := core.NormalizePinyinReading(variant); ok {
					variants = append(variants, normalized)
				}
			}
			reading = strings.Join(variants, "、")
		}
		row := word + "\t" + reading + "\n"
		if !seen[row] {
			seen[row] = true
			output.WriteString(row)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	if !started || output.Len() == 0 {
		return nil, nil, fmt.Errorf("词库缺少 Rime 分隔符或有效词条")
	}
	return output.Bytes(), notes.Bytes(), nil
}
