// taosu-core hosts the shared input engine for the current user's native hosts.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"taosu/dicts"
	"taosu/internal/core"
	"taosu/internal/coreservice"
	"taosu/internal/externaldicts"
)

func run() error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	name := "Taosu"
	if runtime.GOOS == "darwin" {
		name = "桃酥"
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	queryName := "TaosuQuery"
	if runtime.GOOS == "windows" {
		queryName += ".exe"
	}
	resources := flag.String("resources", ".", "基础词库目录")
	directory := flag.String("data", filepath.Join(config, name), "用户词库目录")
	query := flag.String("query", filepath.Join(filepath.Dir(executable), queryName), "扩展查询程序")
	replace := flag.Bool("replace", false, "停止当前核心，持有固定锁后切换到此版本")
	activate := flag.Bool("activate", false, "切换到此版本，等待后台核心就绪后返回")
	printEndpoint := flag.Bool("print-endpoint", false, "向父进程私有标准输出打印启动记录")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	program := coreservice.Program{Executable: executable, Resources: *resources, Query: *query}
	if *activate {
		readyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return program.Activate(readyCtx, *directory)
	}
	options := coreservice.DaemonOptions{
		Dictionaries: dicts.Files, Resources: *resources, Directory: *directory, Executable: executable, Replace: *replace,
		Queries: core.ProcessQueries{Executable: *query, Resources: *resources, Directory: *directory},
	}
	if dicts.Files != nil && os.Getenv("TAOSU_DISABLE_DICT_UPDATES") != "1" {
		options.Background = (externaldicts.Updater{Directory: filepath.Join(*directory, "dicts")}).Run
	}
	if *printEndpoint {
		options.Ready = func(record coreservice.Endpoint) error { return json.NewEncoder(os.Stdout).Encode(record) }
	}
	return coreservice.RunDaemon(ctx, options)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
