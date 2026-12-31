// Package engine provides shared downloads, cache state and update scheduling.
package engine

import (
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

	"taosu/core"
	"taosu/core/filelock"
)

const (
	CheckInterval = 7 * 24 * time.Hour
	RetryInterval = time.Hour
	week          = CheckInterval
	retry         = RetryInterval
	maxDownload   = 128 << 20
)

type Source struct {
	Name, URL, LicenseURL string
	// Convert is supplied by the provider; the engine does not interpret rows.
	Convert func([]byte) ([]byte, []byte, error)
}

type Downloader struct {
	Directory string
	Client    *http.Client
	Sources   []Source
	Force     bool // User-initiated refresh still uses conditional requests.
	Progress  func(current, total int)
}

func (u Downloader) Check(ctx context.Context, now time.Time) (time.Duration, error) {
	lock, err := filelock.Acquire(filepath.Join(u.Directory, ".update.lock"))
	if err != nil {
		return retry, err
	}
	defer lock.Close()
	statePath := filepath.Join(u.Directory, ".updates.json")
	state, err := ReadState(u.Directory)
	if err != nil {
		return retry, err
	}

	sources := u.Sources
	delay := week
	var failures []error
	for i, source := range sources {
		if u.Progress != nil {
			u.Progress(i+1, len(sources))
		}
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
		if !u.Force && old.Next.After(now) && (exists || old.Failed) {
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
		data, err := json.MarshalIndent(state, "", "\t")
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

func (u Downloader) fetch(ctx context.Context, url string, old Record, conditional bool) ([]byte, http.Header, bool, error) {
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

func (u Downloader) update(ctx context.Context, source Source, path string, old Record, exists bool) (Record, error) {
	var before []byte
	var err error
	if exists {
		before, err = os.ReadFile(path)
		if err != nil {
			return old, err
		}
		if Digest(before) != old.Digest {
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
	if source.Convert == nil {
		return old, fmt.Errorf("词库未配置转换规则：%s", source.Name)
	}
	normalized, notes, err := source.Convert(data)
	if err != nil {
		return old, err
	}
	if exists && len(normalized) < len(before)/2 {
		return old, fmt.Errorf("词库异常缩小，保留旧文件")
	}
	if source.LicenseURL != "" {
		license, _, _, err := u.fetch(ctx, source.LicenseURL, Record{}, false)
		if err != nil {
			return old, fmt.Errorf("下载许可：%w", err)
		}
		notes = append(notes, []byte("\n\n许可："+source.LicenseURL+"\n\n")...)
		notes = append(notes, license...)
	} else {
		notes = append(notes, []byte("\n\n上游未确认独立许可。\n")...)
	}
	notes = append([]byte("来源："+source.URL+"\n\n"), notes...)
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
	return Record{URL: source.URL, ETag: headers.Get("ETag"), Modified: headers.Get("Last-Modified"), Digest: Digest(normalized)}, nil
}

type Record struct {
	URL      string    `json:"url"`
	ETag     string    `json:"etag,omitempty"`
	Modified string    `json:"last_modified,omitempty"`
	Digest   string    `json:"local_sha256,omitempty"`
	Checked  time.Time `json:"checked,omitempty"`
	Next     time.Time `json:"next_check"`
	Failed   bool      `json:"failed,omitempty"`
}

func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func ReadState(directory string) (map[string]Record, error) {
	state := map[string]Record{}
	data, err := os.ReadFile(filepath.Join(directory, ".updates.json"))
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &state); err != nil || state == nil {
		return nil, fmt.Errorf("更新记录损坏，保留现有文件：%s", directory)
	}
	return state, nil
}

func Run(ctx context.Context, check func(context.Context, time.Time) (time.Duration, error)) {
	for {
		delay, err := check(ctx, time.Now())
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
