package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"taosu/core"
	"taosu/core/filelock"
)

// Change the version whenever normalization, code generation or ordering changes.
const externalIndexVersion = "TAOSext1"

type externalMetadata struct {
	Fingerprint string
	Readings    map[string][]string
	Unannotated []string
	Counts      [3]uint64
	BlobSize    uint64
}

type externalDiskIndex struct {
	file     *os.File
	metadata externalMetadata
	starts   [3]int64
	blob     int64
	size     int64
}

type externalEntry struct {
	word, code string
	order      uint64
}

// Hash source bytes rather than trusting downloader state: custom dictionaries
// and manual edits must also invalidate the index, even with unchanged mtimes.
func externalFingerprint(sources []dictionaryPath, internal fs.FS) (string, error) {
	h := sha256.New()
	fmt.Fprintln(h, externalIndexVersion)
	consume := func(source dictionaryPath) error {
		f, err := source.files.Open(source.name)
		if err != nil {
			return err
		}
		defer f.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, f); err != nil {
			return err
		}
		fmt.Fprintf(h, "%q:%x\n", source.name, digest.Sum(nil))
		return nil
	}
	if internal != nil {
		for _, root := range []string{"wubi86", "metadata/hanzi.tsv"} {
			err := fs.WalkDir(internal, root, func(name string, entry fs.DirEntry, err error) error {
				if os.IsNotExist(err) && name == root {
					return nil
				}
				if err != nil {
					return err
				}
				if !entry.IsDir() {
					return consume(dictionaryPath{internal, name})
				}
				return nil
			})
			if err != nil {
				return "", err
			}
		}
	}
	fmt.Fprintln(h, "external")
	for _, source := range sources {
		if err := consume(source); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func openExternalIndex(path, fingerprint string) (*externalDiskIndex, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*externalDiskIndex, error) { f.Close(); return nil, err }
	info, err := f.Stat()
	if err != nil {
		return fail(err)
	}
	var header [16]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return fail(err)
	}
	length := binary.LittleEndian.Uint64(header[8:])
	if string(header[:8]) != externalIndexVersion || length > 64<<20 || length > uint64(info.Size()-16) {
		return fail(fmt.Errorf("外部词库索引头无效"))
	}
	data := make([]byte, int(length))
	if _, err := io.ReadFull(f, data); err != nil {
		return fail(err)
	}
	index := &externalDiskIndex{file: f, size: info.Size()}
	if err := json.Unmarshal(data, &index.metadata); err != nil {
		return fail(err)
	}
	if index.metadata.Fingerprint != fingerprint {
		return fail(fmt.Errorf("外部词库索引已过期"))
	}
	offset := int64(16 + length)
	for i, count := range index.metadata.Counts {
		index.starts[i] = offset
		if count > uint64((info.Size()-offset)/24) {
			return fail(fmt.Errorf("外部词库索引记录不完整"))
		}
		offset += int64(count) * 24
	}
	index.blob = offset
	if index.metadata.BlobSize != uint64(info.Size()-offset) {
		return fail(fmt.Errorf("外部词库索引数据不完整"))
	}
	return index, nil
}

func externalIndex(directory string, sources []dictionaryPath, internal fs.FS, roots map[rune]string, readings map[string][]string) (*externalDiskIndex, error) {
	fingerprint, err := externalFingerprint(sources, internal)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(directory, "tmp", "external.index")
	if index, err := openExternalIndex(path, fingerprint); err == nil {
		return index, nil
	}
	// Other query processes may be building the same cache. Never publish a
	// partial file, and release the OS lock automatically when a process exits.
	var lock *filelock.Lock
	deadline := time.Now().Add(25 * time.Second)
	for {
		lock, err = filelock.Acquire(path + ".lock")
		if err != filelock.ErrBusy || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if index, err := openExternalIndex(path, fingerprint); err == nil {
		return index, nil
	}
	metadata := externalMetadata{Fingerprint: fingerprint, Readings: readings}
	// Count first to avoid retaining successively grown multi-million-row slices.
	capacity := 0
	for _, source := range sources {
		if err := source.scan(func(line string) {
			_, reading, ok := externalRow(line)
			if ok && reading != "" {
				capacity += 1 + strings.Count(reading, "、")
			}
		}); err != nil {
			return nil, err
		}
	}
	var lists [3][]externalEntry
	for i := range lists {
		lists[i] = make([]externalEntry, 0, capacity)
	}
	var order uint64
	for _, source := range sources {
		err := source.scan(func(line string) {
			word, reading, ok := externalRow(line)
			if !ok {
				return
			}
			if reading == "" {
				metadata.Unannotated = append(metadata.Unannotated, word)
				return
			}
			for _, variant := range strings.Split(reading, "、") {
				normal, ok := core.NormalizePinyinReading(variant)
				if !ok {
					continue
				}
				syllables := strings.Fields(normal)
				chars := []rune(word)
				if len(syllables) == len(chars) {
					for i, char := range chars {
						key := string(char)
						if !slices.Contains(readings[key], syllables[i]) {
							readings[key] = append(readings[key], syllables[i])
						}
					}
				}
				if spelling := phraseCode(word, roots); spelling != "" {
					lists[0] = append(lists[0], externalEntry{word, spelling, order})
				}
				lists[1] = append(lists[1], externalEntry{word, strings.Join(syllables, ""), order})
				lists[2] = append(lists[2], externalEntry{word, strings.Join(syllables, "'"), order})
				order++
			}
		})
		if err != nil {
			return nil, err
		}
	}
	for i := range lists {
		sort.SliceStable(lists[i], func(a, b int) bool { return lists[i][a].code < lists[i][b].code })
		metadata.Counts[i] = uint64(len(lists[i]))
	}
	// Reject a build if a source changed during parsing. The next query retries.
	current, err := externalFingerprint(sources, internal)
	if err != nil {
		return nil, err
	}
	if current != fingerprint {
		return nil, fmt.Errorf("词库在索引构建期间发生变化，请重试")
	}
	if err := publishExternalIndex(path, metadata, lists); err != nil {
		return nil, err
	}
	return openExternalIndex(path, fingerprint)
}

func publishExternalIndex(path string, metadata externalMetadata, lists [3][]externalEntry) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".external-index-*")
	if err != nil {
		return err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	writer := bufio.NewWriterSize(f, 256*1024)
	for _, list := range lists {
		for _, entry := range list {
			metadata.BlobSize += uint64(len(entry.word) + len(entry.code))
		}
	}
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	if _, err = writer.WriteString(externalIndexVersion); err != nil {
		return err
	}
	if err = binary.Write(writer, binary.LittleEndian, uint64(len(data))); err != nil {
		return err
	}
	if _, err = writer.Write(data); err != nil {
		return err
	}
	var offset uint64
	for _, list := range lists {
		for _, entry := range list {
			if offset+uint64(len(entry.word)+len(entry.code)) > 1<<32-1 {
				return fmt.Errorf("外部词库索引超过 4 GiB")
			}
			var record [24]byte
			binary.LittleEndian.PutUint32(record[0:], uint32(offset))
			binary.LittleEndian.PutUint32(record[4:], uint32(len(entry.word)))
			binary.LittleEndian.PutUint32(record[8:], uint32(len(entry.code)))
			binary.LittleEndian.PutUint64(record[16:], entry.order)
			if _, err = writer.Write(record[:]); err != nil {
				return err
			}
			offset += uint64(len(entry.word) + len(entry.code))
		}
	}
	for _, list := range lists {
		for _, entry := range list {
			if _, err = writer.WriteString(entry.word); err != nil {
				return err
			}
			if _, err = writer.WriteString(entry.code); err != nil {
				return err
			}
		}
	}
	if err = writer.Flush(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (index *externalDiskIndex) entry(section int, row int) (externalEntry, error) {
	var record [24]byte
	if _, err := index.file.ReadAt(record[:], index.starts[section]+int64(row)*24); err != nil {
		return externalEntry{}, err
	}
	offset := int64(binary.LittleEndian.Uint32(record[:]))
	wordLength, codeLength := int64(binary.LittleEndian.Uint32(record[4:])), int64(binary.LittleEndian.Uint32(record[8:]))
	if offset+wordLength+codeLength > index.size-index.blob {
		return externalEntry{}, fmt.Errorf("外部词库索引偏移无效")
	}
	data := make([]byte, wordLength+codeLength)
	if _, err := index.file.ReadAt(data, index.blob+offset); err != nil {
		return externalEntry{}, err
	}
	return externalEntry{string(data[:wordLength]), string(data[wordLength:]), binary.LittleEndian.Uint64(record[16:])}, nil
}

func (index *externalDiskIndex) lookup(code string, pinyin bool, separator string) ([]externalEntry, error) {
	section := 0
	if pinyin {
		section = 1
		if separator != "" {
			section = 2
		}
	}
	count := int(index.metadata.Counts[section])
	var readErr error
	start := sort.Search(count, func(i int) bool {
		entry, err := index.entry(section, i)
		if err != nil {
			readErr = err
			return true
		}
		return entry.code >= code
	})
	if readErr != nil {
		return nil, readErr
	}
	entries := []externalEntry{}
	for i := start; i < count; i++ {
		entry, err := index.entry(section, i)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(entry.code, code) {
			break
		}
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].order < entries[j].order })
	return entries, nil
}
