// Command worldloom-server runs the Worldloom API (and optionally the web UI) on a loopback port.
// It prints {"port":N,"token":"…"} on stdout once it is listening.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/reeper316099/worldloom/internal/jsonstore"
	"github.com/reeper316099/worldloom/internal/server"
	"github.com/reeper316099/worldloom/internal/ui"
)

func main() {
	data := flag.String("data", server.DefaultDataDir(), "data folder")
	port := flag.Int("port", 0, "port on 127.0.0.1 (0 = any free port)")
	token := flag.String("token", "", "API token (random when empty)")
	static := flag.String("static", "", "folder with the built web UI to serve (default: the UI embedded at build time)")
	starters := flag.String("starters", "starter-worlds", "folder with starter worlds")
	watch := flag.Bool("watch", true, "watch world folders for external edits")
	verbose := flag.Bool("log", os.Getenv("WORLDLOOM_LOG") != "", "log requests to stderr as JSON lines")
	flag.Parse()

	release, err := jsonstore.AcquireInstanceLock(*data)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = release() }()
	m := server.NewWorldManager(*data, server.RepoOptions{Watch: *watch}, *starters)
	if err := m.Init(true); err != nil {
		log.Fatal(err)
	}
	if *token == "" {
		b := make([]byte, 24)
		_, _ = rand.Read(b)
		*token = hex.EncodeToString(b)
	}
	opts := server.AppOptions{Token: *token, Manager: m}
	if *verbose {
		enc := json.NewEncoder(os.Stderr)
		opts.Log = func(l map[string]any) { _ = enc.Encode(l) }
	}
	if *static != "" {
		opts.Static = os.DirFS(*static)
	} else {
		opts.Static = ui.FS()
	}
	app := server.NewApp(opts)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Handler: app, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	out, _ := json.Marshal(map[string]any{"port": ln.Addr().(*net.TCPAddr).Port, "token": *token})
	fmt.Println(string(out))

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	app.Close()
	_ = m.Close()
}
