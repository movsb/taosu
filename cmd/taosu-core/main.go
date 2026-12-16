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

	"wubi/internal/core"
	"wubi/internal/coreservice"
)

func run() error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	name := "Taosu"
	if runtime.GOOS == "darwin" {
		name = "Wubi"
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	queryName := "WubiExternalQuery"
	if runtime.GOOS == "windows" {
		queryName += ".exe"
	}
	resources := flag.String("resources", ".", "基础词库目录")
	directory := flag.String("data", filepath.Join(config, name), "用户词库目录")
	query := flag.String("query", filepath.Join(filepath.Dir(executable), queryName), "扩展查询程序")
	endpoint := flag.String("endpoint", "", "私有端点文件；默认按可执行文件内容区分")
	printEndpoint := flag.Bool("print-endpoint", false, "向父进程私有标准输出打印启动记录")
	flag.Parse()
	if *endpoint == "" {
		*endpoint, err = coreservice.EndpointPath(*directory, executable)
		if err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	options := coreservice.DaemonOptions{
		Resources: *resources, Directory: *directory, EndpointPath: *endpoint,
		Queries: core.ProcessQueries{Executable: *query, Resources: *resources, Directory: *directory},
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
