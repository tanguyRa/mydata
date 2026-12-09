package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/tanguy/mydata/backend/internal/server"
	"github.com/tanguy/mydata/backend/internal/store"
)

// init

type initResult struct {
	Path string `json:"path"`
	Role string `json:"role"`
}

func (r initResult) human(w io.Writer) {
	fmt.Fprintf(w, "Initialised a main storage in %s\n", r.Path)
}

func runInit(e *env, args []string) (result, error) {
	if _, err := parseFlags(flags("init"), args, 0, 0); err != nil {
		return nil, err
	}
	dir, err := e.dataDirPath()
	if err != nil {
		return nil, err
	}
	s, err := store.Init(dir)
	if errors.Is(err, store.ErrAlreadyInitialised) {
		return nil, newError(codeAlreadyInitialised, "%s already holds a mydata store", dir)
	}
	if err != nil {
		return nil, err
	}
	return initResult{Path: s.Path(), Role: store.RoleMainStorage}, nil
}

// status

type statusResult store.Status

func (r statusResult) human(w io.Writer) {
	fmt.Fprintf(w, "Path:          %s\n", r.Path)
	fmt.Fprintf(w, "Role:          %s\n", r.Role)
	fmt.Fprintf(w, "Items:         %d\n", r.Items)
	fmt.Fprintf(w, "Bytes used:    %d\n", r.BytesUsed)
	fmt.Fprintf(w, "Logical bytes: %d\n", r.LogicalBytes)
	fmt.Fprintf(w, "Stored bytes:  %d\n", r.StoredBytes)
	fmt.Fprintf(w, "Chunks:        %d\n", r.Chunks)
}

func runStatus(e *env, args []string) (result, error) {
	if _, err := parseFlags(flags("status"), args, 0, 0); err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	st, err := s.Status()
	if err != nil {
		return nil, err
	}
	return statusResult(st), nil
}

// serve

// runServe serves the HTTP router until SIGINT/SIGTERM. It needs no store
// yet; it prints nothing on stdout (logs go to stderr).
func runServe(e *env, args []string) (result, error) {
	fs := flags("serve")
	defaultAddr := ":8080"
	if p := e.getenv("PORT"); p != "" {
		defaultAddr = ":" + p
	}
	addr := fs.String("addr", defaultAddr, "listen address")
	if _, err := parseFlags(fs, args, 0, 0); err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return nil, newError(codeListenFailed, "listen on %s: %v", *addr, err)
	}
	srv := &http.Server{
		Handler:           server.NewRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          log.New(e.stderr, "", log.LstdFlags),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	fmt.Fprintf(e.stderr, "mydata listening on %s\n", ln.Addr())
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return nil, err
	}
	return nil, nil
}

// help

type helpCommand struct {
	Name    string `json:"name"`
	Args    string `json:"args,omitempty"`
	Summary string `json:"summary"`
}

type helpResult struct {
	Commands []helpCommand `json:"commands"`
}

func (r helpResult) human(w io.Writer) {
	fmt.Fprintln(w, "Usage: mydata [--json] [--data-dir DIR] <command> [args]")
	fmt.Fprintln(w, "\nThe data directory is --data-dir, else $MYDATA_HOME, else ~/.mydata.")
	fmt.Fprintln(w, "\nCommands:")
	for _, c := range r.Commands {
		fmt.Fprintf(w, "  %-26s %s\n", strings.TrimSpace(c.Name+" "+c.Args), c.Summary)
	}
}

func runHelp(e *env, args []string) (result, error) {
	if _, err := parseFlags(flags("help"), args, 0, 0); err != nil {
		return nil, err
	}
	var r helpResult
	for _, c := range commands() {
		r.Commands = append(r.Commands, helpCommand{Name: c.name, Args: c.args, Summary: c.summary})
	}
	return r, nil
}
