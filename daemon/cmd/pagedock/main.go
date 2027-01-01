// Command pagedock is the control plane behind the PageDock app. It hosts the library with
// Caddy's file server and answers the app over a private, token-protected local API.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/t1anz0ng/pagedock/daemon/api"
	"github.com/t1anz0ng/pagedock/daemon/manager"
)

func main() {
	log.SetFlags(log.LstdFlags)
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pagedock:", err)
		os.Exit(1)
	}
}

func run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	data := flag.String("data", filepath.Join(home, "Library", "Application Support", "PageDock"), "folder that holds the library")
	flag.StringVar(&home, "home", home, "home folder for the drop folder, config and skills")
	attached := flag.Bool("attached", false, "stop when standard input closes, so the app never leaves a stray process")
	flag.Parse()

	if err := os.MkdirAll(*data, 0o700); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(*data, "lock"), *attached)
	var open *alreadyOpen
	if errors.As(err, &open) && *attached {
		// The app shows the copy that is open instead of starting a second one.
		_ = json.NewEncoder(os.Stdout).Encode(map[string]int{"openIn": open.app})
	}
	if err != nil {
		return err
	}
	defer unlock()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *attached {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}

	m, err := manager.Open(*data, home)
	if err != nil {
		return err
	}
	defer m.Close()
	go m.Watch(ctx)
	go func() {
		for t := time.NewTicker(15 * time.Second); ; {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.Flush()
			}
		}
	}()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	token := rand.Text()
	srv := &http.Server{
		Handler:           api.Handler(m, token, func() string { return strings.ToLower(rand.Text()[:12]) }),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	// The app reads this line to learn where to connect.
	_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": "http://" + l.Addr().String(), "token": token})
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
