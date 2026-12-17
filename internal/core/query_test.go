package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRealQueryProcess(t *testing.T) {
	path := os.Getenv("TAOSU_QUERY_EXECUTABLE")
	if path == "" {
		name := "query"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path = filepath.Join(t.TempDir(), name)
		cmd := exec.Command("go", "build", "-tags", "testdicts", "-o", path, "../../cmd/taosu-query")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build helper: %v\n%s", err, output)
		}
	}
	resources, directory := t.TempDir(), t.TempDir()
	writeFixture(t, filepath.Join(resources, "dicts/internal/characters/wubi.txt"), "你\twqiy\n好\tvbg\n")
	writeFixture(t, filepath.Join(resources, "dicts/internal/characters/pinyin.txt"), "你\tni\n好\thao\n")
	writeFixture(t, filepath.Join(directory, "external/test.txt"), "你好\tni hao\n")
	q := ProcessQueries{path, resources, directory}
	words, err := q.External(context.Background(), Wubi, "wq")
	if err != nil || !contains(words.Words, "你好") {
		t.Fatal(words, err)
	}
	words, err = q.External(context.Background(), Pinyin, "nihao")
	if err != nil || !contains(words.Words, "你好") {
		t.Fatal("Pinyin query flag", words, err)
	}
	characters, err := q.Unicode(context.Background(), "grinning face")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range characters {
		if c.Text == "😀" && strings.Contains(c.Hint, "U+1F600") {
			found = true
		}
	}
	if !found {
		t.Fatal(characters)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Unicode(ctx, "face"); err == nil {
		t.Fatal("ignored cancellation")
	}
}
