// Package wanxiang maintains the Wanxiang external dictionary.
package wanxiang

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"taosu/core"
	"taosu/core/externaldicts/engine"
	"taosu/core/filelock"
)

// Provider owns Wanxiang data selection, conversion, deduplication and publication.
type Provider struct{}

func (Provider) Name() string { return "wanxiang" }

func (Provider) Check(ctx context.Context, now time.Time, directory string, client *http.Client) (time.Duration, error) {
	return (updater{Directory: directory, Client: client}).Check(ctx, now, definition())
}

const repositoryURL = "https://github.com/amzxyz/rime-wanxiang-data"

func definition() dictionary {
	return dictionary{
		Name: "wanxiang", URL: repositoryURL,
		Notice:  "# 万象外部词库\n\n作者：amzxyz 及 rime-wanxiang-data 项目贡献者。\n来源：" + repositoryURL + "\n\n许可：CC BY 4.0，https://creativecommons.org/licenses/by/4.0/ 。\n修改：合并中文全拼词库，去除声调、ü 转为 v，移除权重，按词条与拼音组合去重；不同读音分别保留。五笔码由桃酥内置单字生成。未使用上游原创程序代码。\n\n",
		Sources: Sources(), RetiredSources: retiredSources(),
	}
}

// Sources returns the ordered tables used by desktop and mobile builds.
func Sources() []engine.Source {
	const upstream = "https://raw.githubusercontent.com/amzxyz/rime-wanxiang-data/wanxiang/"
	var sources []engine.Source
	// Full-Pinyin Chinese data only: no English, mixed input, abbreviations or
	// intentionally incorrect pronunciation/spelling compatibility dictionaries.
	for _, name := range []string{"zi", "jichu", "duoyin", "diming", "yiren", "mingren", "shici", "wuzhong", "huaxue", "yaopin", "yixue", "fangyan", "taifeng"} {
		sources = append(sources, engine.Source{Name: "wanxiang_" + name, URL: upstream + "dicts/" + name + ".dict.yaml", LicenseURL: upstream + "LICENSE", Convert: Convert})
	}
	return sources
}

func retiredSources() []engine.Source {
	groups := map[string][]string{
		"https://raw.githubusercontent.com/KyleBing/rime-wubi86-jidian/master/": {"wubi86_jidian", "wubi86_jidian_extra", "wubi86_jidian_extra_district"},
		"https://raw.githubusercontent.com/rime/rime-pinyin-simp/master/":       {"pinyin_simp"},
		"https://raw.githubusercontent.com/iDvel/rime-ice/main/cn_dicts/":       {"41448", "8105", "base", "ext", "others", "tencent"},
	}
	var sources []engine.Source
	for prefix, names := range groups {
		for _, name := range names {
			sources = append(sources, engine.Source{Name: name, URL: prefix + name + ".dict.yaml"})
		}
	}
	return sources
}

func Convert(data []byte) ([]byte, []byte, error) {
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
		if len(fields) > 1 {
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

type dictionary struct {
	Name, URL, Notice string
	Sources           []engine.Source
	RetiredSources    []engine.Source
}

type updater struct {
	Directory string
	Client    *http.Client
}

// Update individual tables outside the query directory, then publish one complete
// dictionary. Failed downloads keep the previously published bundle usable.
func (u updater) Check(ctx context.Context, now time.Time, dictionary dictionary) (time.Duration, error) {
	lock, err := filelock.Acquire(filepath.Join(u.Directory, ".update.lock"))
	if err != nil {
		return engine.RetryInterval, err
	}
	defer lock.Close()
	cache := engine.Downloader{
		Directory: filepath.Join(u.Directory, "..", "tmp", dictionary.Name),
		Client:    u.Client, Sources: dictionary.Sources,
	}
	delay, err := cache.Check(ctx, now)
	if err != nil {
		return min(delay, engine.RetryInterval), err
	}
	if err := ctx.Err(); err != nil {
		return engine.RetryInterval, err
	}
	if err := u.publish(cache.Directory, dictionary, now); err != nil {
		return engine.RetryInterval, err
	}
	return delay, nil
}

func (u updater) publish(cacheDirectory string, dictionary dictionary, now time.Time) error {
	cached, err := engine.ReadState(cacheDirectory)
	if err != nil {
		return err
	}
	state, err := engine.ReadState(u.Directory)
	if err != nil {
		return err
	}
	path := filepath.Join(u.Directory, dictionary.Name+".tsv")
	before, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if exists && (state[dictionary.Name].URL != dictionary.URL || state[dictionary.Name].Digest != engine.Digest(before)) {
		return fmt.Errorf("外部词库未托管或已被修改，保留用户文件")
	}
	var fingerprint strings.Builder
	for _, source := range dictionary.Sources {
		fingerprint.WriteString(source.URL + "\t" + cached[source.Name].Digest + "\n")
	}
	signature := engine.Digest([]byte(fingerprint.String()))
	retired := false
	for name, old := range state {
		retired = retired || dictionary.retiredSource(name, old.URL)
	}
	if exists && state[dictionary.Name].ETag == signature && !retired {
		return nil
	}
	var output, notes bytes.Buffer
	notes.WriteString(dictionary.Notice)
	seen := map[string]bool{}
	for _, source := range dictionary.Sources {
		data, err := os.ReadFile(filepath.Join(cacheDirectory, source.Name+".txt"))
		if err != nil {
			return err
		}
		if cached[source.Name].URL != source.URL || cached[source.Name].Digest != engine.Digest(data) {
			return fmt.Errorf("外部分表缓存未托管或已修改：%s", source.Name)
		}
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if line != "" && !seen[line] {
				seen[line] = true
				output.WriteString(line + "\n")
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
		attribution, err := os.ReadFile(filepath.Join(cacheDirectory, source.Name+".md"))
		if err != nil {
			return err
		}
		notes.WriteString("\n\n## " + source.Name + "\n\n")
		notes.Write(attribution)
	}
	if output.Len() == 0 {
		return fmt.Errorf("外部合并词库为空")
	}
	current, readErr := os.ReadFile(path)
	if (exists && (readErr != nil || !bytes.Equal(current, before))) || (!exists && !os.IsNotExist(readErr)) {
		return fmt.Errorf("合并期间外部词库已变化，保留用户文件")
	}
	if err := core.AtomicWrite(filepath.Join(u.Directory, dictionary.Name+".md"), notes.Bytes()); err != nil {
		return err
	}
	if !bytes.Equal(before, output.Bytes()) {
		if err := core.AtomicWrite(path, output.Bytes()); err != nil {
			return err
		}
	}
	state[dictionary.Name] = engine.Record{URL: dictionary.URL, ETag: signature, Digest: engine.Digest(output.Bytes()), Checked: now, Next: now.Add(engine.CheckInterval)}
	stateData, err := json.MarshalIndent(state, "", "\t")
	if err != nil {
		return err
	}
	if err := core.AtomicWrite(filepath.Join(u.Directory, ".updates.json"), stateData); err != nil {
		return err
	}
	// Retire only known, unmodified files owned by the previous updater. Custom
	// dictionaries and edits are never deleted as part of automatic migration.
	for name, old := range state {
		if !dictionary.retiredSource(name, old.URL) || old.Digest == "" {
			continue
		}
		oldPath := filepath.Join(u.Directory, name+".txt")
		data, err := os.ReadFile(oldPath)
		if os.IsNotExist(err) {
			delete(state, name)
			continue
		}
		if err != nil || engine.Digest(data) != old.Digest {
			continue
		}
		if err := os.Remove(oldPath); err != nil {
			return err
		}
		if err := os.Remove(filepath.Join(u.Directory, name+".md")); err != nil && !os.IsNotExist(err) {
			return err
		}
		delete(state, name)
	}
	data, err := json.MarshalIndent(state, "", "\t")
	if err != nil {
		return err
	}
	return core.AtomicWrite(filepath.Join(u.Directory, ".updates.json"), data)
}

func (d dictionary) retiredSource(name, url string) bool {
	for _, source := range d.RetiredSources {
		if name == source.Name && url == source.URL {
			return true
		}
	}
	return false
}

// Run persists deadlines so restarting the core does not cause extra downloads.
// The owner cancels and joins this worker before releasing its service lock.
