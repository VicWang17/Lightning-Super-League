// Local, opt-in trial process. No public network listener or database credentials.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"match-engine/internal/broadcast"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func serve(dir string) error {
	if dir == "" {
		return errors.New("--dir is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0077 != 0 {
		return errors.New("trial directory must be private (0700)")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "engine.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_NB|syscall.LOCK_EX); err != nil {
		return fmt.Errorf("another pitch worker owns %q: %w", dir, err)
	}
	path := filepath.Join(dir, "engine.sock")
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("refusing to replace non-socket file")
		}
		if err = os.Remove(path); err != nil {
			return err
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer l.Close()
	if err = os.Chmod(path, 0600); err != nil {
		return err
	}
	h, err := broadcast.Open(dir)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h.Handler(), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	log.Printf("trial engine ready: %s", path)
	select {
	case e := <-done:
		return errors.Join(e, h.Close())
	case <-ctx.Done():
		stop, release := context.WithTimeout(context.Background(), 8*time.Second)
		defer release()
		// Stop workers first to let open streams drain.
		return errors.Join(h.Close(), srv.Shutdown(stop))
	}
}

func main() {
	dir := flag.String("dir", "", "private trial directory")
	flag.Parse()
	if err := serve(*dir); err != nil {
		log.Fatal(err)
	}
}
