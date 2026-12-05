// shanhai-nas serves Shanhai through an authenticated, loopback-only NAS slot.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"mygo-music/internal/nas"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:18790", "literal loopback address and port")
	base := flag.String("base-path", "/apps/shanhai/", "proxy path; preserved by the host")
	data := flag.String("data-dir", "", "dedicated app data directory (required)")
	tokenFile := flag.String("token-file", "", "private file containing host token, at least 32 bytes (required)")
	devLogin := flag.Bool("dev-login", false, "enable single-owner local test login; never enable behind a shared NAS")
	version := flag.Bool("version", false, "print application version")
	var roots paths
	flag.Var(&roots, "media-root", "explicitly shared read-only media root; repeatable; shared with all app users")
	flag.Parse()
	if *version {
		fmt.Println(nas.Version)
		return
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("listen must be a literal loopback IP:port")
	}
	if *data == "" || *tokenFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	token, err := os.ReadFile(*tokenFile)
	if err != nil {
		log.Fatal("cannot read private token file")
	}
	app, err := nas.New(nas.Config{DataDir: *data, BasePath: *base, Token: strings.TrimSpace(string(token)), DevLogin: *devLogin, MediaRoots: roots})
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: app, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("Shanhai NAS %s listening on %s%s", nas.Version, listener.Addr(), *base)
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

type paths []string

func (p *paths) String() string         { return strings.Join(*p, ",") }
func (p *paths) Set(value string) error { *p = append(*p, value); return nil }
