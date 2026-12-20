package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ProcessQueries reuses the existing cross-platform Go query helper. The core
// service owns subprocesses, cancellation and decoding; native hosts only render.
type ProcessQueries struct{ Executable, Resources, Directory string }
type boundedOutput struct {
	data  []byte
	limit int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-len(b.data) {
		return 0, fmt.Errorf("查询结果过大")
	}
	b.data = append(b.data, p...)
	return len(p), nil
}
func (q ProcessQueries) run(ctx context.Context, args []string, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, q.Executable, args...)
	configureQueryProcess(cmd)
	output, diagnostic := &boundedOutput{limit: 64 * 1024 * 1024}, &boundedOutput{limit: 64 * 1024}
	cmd.Stdout, cmd.Stderr = output, diagnostic
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("查询失败：%w %s", err, strings.TrimSpace(string(diagnostic.data)))
	}
	return json.Unmarshal(output.data, result)
}
func (q ProcessQueries) Unicode(ctx context.Context, query string) ([]Candidate, error) {
	var entries []struct {
		Text       string   `json:"text"`
		CodePoints []string `json:"codePoints"`
		Name       string   `json:"name"`
	}
	if err := q.run(ctx, []string{"unicode", query}, &entries); err != nil {
		return nil, err
	}
	var candidates []Candidate
	for _, entry := range entries {
		candidates = append(candidates, Candidate{Text: entry.Text, Hint: strings.Join(entry.CodePoints, " ") + "\t" + entry.Name, Exact: true})
	}
	return candidates, nil
}
func (q ProcessQueries) External(ctx context.Context, mode Mode, code string) (ExternalResult, error) {
	var result ExternalResult
	command := "wubi"
	if mode == Pinyin {
		command = "pinyin"
	}
	args := []string{command, "--resources", q.Resources, "--data", q.Directory, code}
	err := q.run(ctx, args, &result)
	return result, err
}
