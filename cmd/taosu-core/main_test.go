package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"taosu/internal/core"
	"taosu/internal/coreservice"
	"taosu/internal/filelock"
	wire "taosu/internal/protocol"
)

func TestMain(m *testing.M) {
	if os.Getenv("TAOSU_TEST_CORE_PROCESS") == "1" {
		flag.CommandLine = flag.NewFlagSet("TaosuCore", flag.ExitOnError)
		main()
		return
	}
	os.Exit(m.Run())
}
func TestActivationReplacesCoreAndClosesOldConnections(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "用户 空格")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	makeProgram := func(name string) coreservice.Program {
		dir := filepath.Join(root, name)
		resources := filepath.Join(dir, "resources")
		if err := os.MkdirAll(resources, 0700); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"wubi86_jidian.txt": "你\twq\n", "pinyin_simp.txt": "你\tni\n"} {
			if err := os.WriteFile(filepath.Join(resources, name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		executable := filepath.Join(dir, "TaosuCore.exe")
		if err := os.WriteFile(executable, binary, 0700); err != nil {
			t.Fatal(err)
		}
		return coreservice.Program{Executable: executable, Resources: resources, Query: filepath.Join(dir, "TaosuQuery.exe")}
	}
	old, next := makeProgram("版本 A"), makeProgram("版本 B")
	command := func(program coreservice.Program, activate bool) *exec.Cmd {
		args := []string{"--resources", program.Resources, "--data", data, "--query", program.Query}
		if activate {
			args = append(args, "--activate")
		}
		cmd := exec.Command(program.Executable, args...)
		cmd.Env = append(os.Environ(), "TAOSU_TEST_CORE_PROCESS=1")
		return cmd
	}
	readEndpoint := func() (coreservice.Endpoint, error) {
		var e coreservice.Endpoint
		bytes, err := os.ReadFile(coreservice.EndpointPath(data))
		if err == nil {
			err = json.Unmarshal(bytes, &e)
		}
		return e, err
	}
	await := func(predicate func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !predicate() {
			if time.Now().After(deadline) {
				t.Fatal("core transition timed out")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	shutdown := func() {
		if e, err := readEndpoint(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if client, err := coreservice.Connect(ctx, e.Address, e.Token); err == nil {
				_, _ = client.Do(ctx, &wire.Request{Operation: wire.Shutdown})
				client.Close()
			}
		}
		await(func() bool {
			lock, err := filelock.Acquire(coreservice.LockPath(data))
			if err != nil {
				return false
			}
			lock.Close()
			_, err = os.Stat(coreservice.EndpointPath(data))
			return os.IsNotExist(err)
		})
		// Windows releases the executable image immediately after the service lock.
		time.Sleep(50 * time.Millisecond)
	}
	t.Cleanup(shutdown)
	activate := func(program coreservice.Program) coreservice.Endpoint {
		t.Helper()
		if output, err := command(program, true).CombinedOutput(); err != nil {
			t.Fatalf("activate: %v\n%s", err, output)
		}
		e, err := readEndpoint()
		if err != nil || e.Executable != program.Executable {
			t.Fatalf("wrong selected core: %+v %v", e, err)
		}
		return e
	}
	first := activate(old)
	client, err := coreservice.Connect(context.Background(), first.Address, first.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	opened, err := client.Do(context.Background(), &wire.Request{Operation: wire.Open})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []wire.KeyEvent{{Key: wire.Text, Text: "w"}, {Key: wire.Text, Text: "q"}, {Key: wire.Space}} {
		if _, err := client.Do(context.Background(), &wire.Request{Session: opened.Session, Operation: wire.Handle, Event: &event}); err != nil {
			t.Fatal(err)
		}
	}
	second := activate(next)
	if first.PID == second.PID {
		t.Fatal("replacement kept the old process")
	}
	if _, err := client.Do(context.Background(), &wire.Request{Session: opened.Session, Operation: wire.Poll}); err == nil {
		t.Fatal("old connection survived replacement")
	}
	user, err := core.LoadUser(data)
	if err != nil || user.Counts["你"] != 1 {
		t.Fatalf("old core did not flush usage: %v", err)
	}
	// Concurrent stale and current hosts must keep using the selected service.
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		program := old
		if i%2 == 0 {
			program = next
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			if output, err := command(program, false).CombinedOutput(); err != nil {
				t.Errorf("contending launch: %v %s", err, output)
			}
		}()
	}
	workers.Wait()
	if e, err := readEndpoint(); err != nil || e.PID != second.PID {
		t.Fatalf("contending host replaced selected core: %+v %v", e, err)
	}
}
