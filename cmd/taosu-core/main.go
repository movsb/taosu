// taosu-core hosts the shared input engine. The launch record is written only to
// stdout, intended for a parent host's private pipe, never to a public log.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"

	"wubi/internal/core"
	"wubi/internal/coreservice"
	"wubi/internal/protocol"
)

func run() error {
	resources := flag.String("resources", ".", "基础词库目录")
	flag.Parse()
	dictionary, err := core.LoadDictionary(filepath.Join(*resources, "wubi86_jidian.txt"), filepath.Join(*resources, "pinyin_simp.txt"))
	if err != nil {
		return err
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	token := hex.EncodeToString(secret)
	server, err := coreservice.New(token, dictionary.Lookup)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Version int    `json:"version"`
		Address string `json:"address"`
		Token   string `json:"token"`
	}{protocol.Version, listener.Addr().String(), token}); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return server.Serve(ctx, listener)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
