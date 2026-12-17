// taosu-profile measures the shared Go runtime in isolated temporary user data.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"time"

	"taosu/dicts"
	"taosu/internal/core"
)

func memory(label string) {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	fmt.Printf("%s heap_alloc_mib=%.2f heap_sys_mib=%.2f heap_released_mib=%.2f runtime_ready_mib=%.2f\n", label, float64(stats.HeapAlloc)/(1024*1024), float64(stats.HeapSys)/(1024*1024), float64(stats.HeapReleased)/(1024*1024), float64(stats.Sys-stats.HeapReleased)/(1024*1024))
}
func wait(session *core.Session) error {
	deadline := time.Now().Add(35 * time.Second)
	for session.View().Busy {
		if time.Now().After(deadline) {
			return fmt.Errorf("后台任务超时")
		}
		session.Poll()
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}
func run() error {
	resources := flag.String("resources", ".", "基础词库目录")
	query := flag.String("query", "", "扩展查询程序")
	heapProfile := flag.String("heap-profile", "", "输出最终存活堆 profile")
	external := flag.Bool("external", false, "测量扩展查询、翻页和取消")
	flag.Parse()
	directory, err := os.MkdirTemp("", "taosu-profile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	started := time.Now()
	shared, err := core.NewRuntimeWithDictionaries(*resources, directory, dicts.Files)
	if err != nil {
		return err
	}
	defer shared.Close()
	fmt.Printf("load_ms=%.2f original=%d added=%d\n", float64(time.Since(started).Microseconds())/1000, shared.Snapshot().Report.OriginalEntries, shared.Snapshot().Report.AddedPhrases)
	session := core.NewSession(shared, nil, core.ProcessQueries{Executable: *query, Resources: *resources, Directory: directory})
	defer session.Close()
	memory("loaded")
	started = time.Now()
	session.Handle(core.Event{Key: core.Text, Text: "a"})
	fmt.Printf("prefix_ms=%.2f candidates=%d\n", float64(time.Since(started).Microseconds())/1000, session.View().Total)
	memory("prefix")
	session.Close()
	if *external {
		if *query == "" {
			return fmt.Errorf("测量扩展查询需要 --query")
		}
		for pass := 1; pass <= 3; pass++ {
			session.Handle(core.Event{Key: core.Text, Text: "w"})
			session.Handle(core.Event{Key: core.Text, Text: "*"})
			if err := wait(session); err != nil {
				return err
			}
			if session.Phase() != core.ExternalWords {
				return fmt.Errorf("扩展查询失败：%s", session.View().Notice)
			}
			fmt.Printf("external_pass=%d candidates=%d\n", pass, session.View().Total)
			memory("expanded")
			for i := 0; i < 5; i++ {
				session.Handle(core.Event{Key: core.Text, Text: "."})
			}
			memory("browsed")
			session.Close()
			memory("cancelled")
		}
	}
	shared.RequestReload()
	if err := wait(session); err != nil {
		return err
	}
	if message := shared.Error(); message != "" {
		return fmt.Errorf("%s", message)
	}
	memory("reloaded")
	if *heapProfile != "" {
		file, err := os.Create(*heapProfile)
		if err != nil {
			return err
		}
		if err := pprof.WriteHeapProfile(file); err != nil {
			file.Close()
			return err
		}
		return file.Close()
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
