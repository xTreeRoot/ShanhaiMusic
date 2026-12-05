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
	"mygo-music/internal/network"
	"mygo-music/internal/torrent"
	"path/filepath"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--image-worker" {
		if err := nas.RunImageWorker(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--vlc-worker" {
		if err := nas.RunVLCWorker(os.Stdin); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	listen := flag.String("listen", "127.0.0.1:18790", "literal loopback address and port")
	base := flag.String("base-path", "/apps/shanhai/", "proxy path; preserved by the host")
	data := flag.String("data-dir", "", "dedicated app data directory (required)")
	tokenFile := flag.String("token-file", "", "private file containing host token, at least 32 bytes (required)")
	devLogin := flag.Bool("dev-login", false, "enable single-owner local test login; never enable behind a shared NAS")
	vlcLibrary := flag.String("vlc-library", "", "explicit packaged libVLC library for browser compatibility conversion")
	btEngine := flag.String("bt-engine", "", "explicit packaged BT engine executable")
	browserBinary := flag.String("browser-bin", "", "explicit isolated headless-browser runtime for plugin web sign-in")
	httpProxy := flag.String("http-proxy", "", "explicit application HTTP(S) proxy, literal loopback origin only")
	noProxy := flag.String("no-proxy", "", "comma-separated direct hosts/CIDRs when explicit app proxy is enabled")
	proxyEnv := flag.Bool("proxy-from-environment", false, "explicitly opt in to HTTP_PROXY/HTTPS_PROXY; local/private destinations remain direct")
	version := flag.Bool("version", false, "print application version")
	var roots paths
	flag.Var(&roots, "media-root", "explicitly shared read-only media root; repeatable; shared with all app users")
	flag.Parse()
	if *version {
		fmt.Println(nas.Version)
		return
	}
	proxyHTTP, proxyHTTPS := *httpProxy, *httpProxy
	if *proxyEnv {
		if *httpProxy != "" {
			log.Fatal("choose --http-proxy or --proxy-from-environment, not both")
		}
		if *noProxy == "" {
			*noProxy = os.Getenv("NO_PROXY")
			if *noProxy == "" {
				*noProxy = os.Getenv("no_proxy")
			}
		}
		proxyHTTP = os.Getenv("HTTP_PROXY")
		if proxyHTTP == "" {
			proxyHTTP = os.Getenv("http_proxy")
		}
		proxyHTTPS = os.Getenv("HTTPS_PROXY")
		if proxyHTTPS == "" {
			proxyHTTPS = os.Getenv("https_proxy")
		}
	}
	if err := network.ConfigureExplicitProxy(proxyHTTP, proxyHTTPS, *noProxy); err != nil {
		log.Fatal(err)
	}
	http.DefaultTransport = network.Transport()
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
	if executable, e := os.Executable(); e == nil {
		directory := filepath.Join(filepath.Dir(executable), "..", "runtime")
		if _, e = os.Stat(filepath.Join(directory, "RUNTIME.json")); e == nil {
			packaged, e := nas.PrepareRuntimeBundle(directory)
			if e != nil {
				log.Fatal("packaged runtime verification failed: ", e)
			}
			if *btEngine == "" {
				*btEngine = packaged.BT
			}
			if *browserBinary == "" {
				*browserBinary = packaged.Browser
			}
			if *vlcLibrary == "" {
				*vlcLibrary = packaged.VLC
			}
		}
	}
	if *btEngine != "" {
		full, err := filepath.Abs(*btEngine)
		if err != nil {
			log.Fatal("invalid BT engine path")
		}
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
			log.Fatal("BT engine is not an executable file")
		}
		torrent.EnginePath = full
	}
	app, err := nas.New(nas.Config{DataDir: *data, BasePath: *base, Token: strings.TrimSpace(string(token)), DevLogin: *devLogin, MediaRoots: roots, VLCLibrary: *vlcLibrary, BrowserBinary: *browserBinary, TorrentEnabled: *btEngine != ""})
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
