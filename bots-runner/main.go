// bots-runner supervises standalone bots or fronts selected webhook bots with
// a single signed endpoint. A child owns its own configuration and state.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

type child struct {
	name, exe, dir string
	env            []string
}

var botName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func resolveBinary(name string) (string, error) {
	if !botName.MatchString(name) {
		return "", fmt.Errorf("invalid bot name %q", name)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return exec.LookPath(name)
}

func (c child) supervise(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, c.exe)
		cmd.Env = c.env
		cmd.Dir = c.dir
		cmd.Stdout = &prefixWriter{c.name, os.Stdout}
		cmd.Stderr = &prefixWriter{c.name, os.Stderr}
		// CommandContext covers cancellation even between Start and Wait. WaitDelay
		// gives children time to shut down before the final kill and reaping.
		if runtime.GOOS != "windows" {
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		}
		cmd.WaitDelay = 5 * time.Second
		started := time.Now()
		err := cmd.Run()
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		log.Printf("[%s] exited (%v), restarting in %s", c.name, err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, time.Minute)
	}
}

type prefixWriter struct {
	name string
	w    *os.File
}

func (p *prefixWriter) Write(b []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		fmt.Fprintf(p.w, "[%s] %s\n", p.name, line)
	}
	return len(b), nil
}

func standalone(names []string) ([]child, error) {
	seen := map[string]bool{}
	var children []child
	for _, name := range names {
		if seen[name] {
			return nil, fmt.Errorf("duplicate bot %s", name)
		}
		seen[name] = true
		exe, err := resolveBinary(name)
		if err != nil {
			return nil, err
		}
		env := os.Environ()
		if len(names) > 1 {
			env = append(env, "PORT=")
			if spool := os.Getenv("SPOOL_DIR"); spool != "" {
				env = append(env, "SPOOL_DIR="+filepath.Join(spool, name))
			}
		}
		children = append(children, child{name: name, exe: exe, env: env})
	}
	return children, nil
}

func run(ctx context.Context, children []child, g *gateway) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	var srv *http.Server
	var listener net.Listener
	if g != nil {
		var err error
		listener, err = net.Listen("tcp", g.address)
		if err != nil {
			return err
		}
		srv = &http.Server{Handler: g, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	}
	for _, c := range children {
		wg.Go(func() { c.supervise(ctx) })
	}
	var err error
	if srv != nil {
		log.Printf("gateway on %s with %d bots", g.address, len(children))
		wg.Go(func() {
			<-ctx.Done()
			grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if srv.Shutdown(grace) != nil {
				srv.Close()
			}
		})
		if err = srv.Serve(listener); errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	} else {
		<-ctx.Done()
	}
	stop()
	wg.Wait()
	return err
}

func main() {
	config := flag.String("config", "", "versioned gateway settings file")
	manifest := flag.String("manifest", "manifest.json", "trusted catalog for webhook subscriptions")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	var children []child
	var g *gateway
	var err error
	switch {
	case *config != "" && flag.NArg() == 0:
		g, children, err = loadGateway(*config, *manifest)
	case *config == "" && flag.NArg() > 0:
		children, err = standalone(flag.Args())
	default:
		log.Fatal("usage: bots-runner <bot> [<bot>...] or bots-runner -config gateway.json")
	}
	if err != nil {
		log.Fatal(err)
	}
	if err := run(ctx, children, g); err != nil {
		log.Fatal(err)
	}
}
