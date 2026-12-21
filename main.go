package main

import (
	"embed"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/term"
)

//go:embed frontend
var frontendFS embed.FS

// version is set at build time via -ldflags="-X main.version=$(cat VERSION)".
// Defaults to "dev" for development builds.
var version = "dev"

const banner = `  =^..^=
 ╔═╗┌─┐┌┬┐┌─┐┌─┐┌─┐┌─┐┌─┐
 ║  ├─┤ │ └─┐│  │ │├─┘├┤
 ╚═╝┴ ┴ ┴ └─┘└─┘└─┘┴  └─┘
`

func main() {
	bind := flag.String("bind", "127.0.0.1", "IP address to bind to")
	port := flag.Int("port", 4567, "Port number to listen on")
	directory := flag.String("directory", "", "Directory to serve files from (default: current directory)")
	showVersion := flag.Bool("version", false, "Display version and exit")
	systemUpdate := flag.Bool("system-update", false, "Self-update the binary to the latest release")
	noPassword := flag.Bool("no-password", false, "Skip password authentication")
	quiet := flag.Bool("quiet", false, "Suppress startup banner")

	var allowedHosts allowedHostsFlag
	flag.Var(&allowedHosts, "allowed-host", "Host `name` to accept in the Host header besides IP addresses, localhost and this machine's host name (comma-separated, repeatable)")

	flag.StringVar(bind, "o", "127.0.0.1", "IP address to bind to (shorthand)")
	flag.BoolVar(quiet, "q", false, "Suppress startup banner (shorthand)")
	flag.IntVar(port, "p", 4567, "Port number to listen on (shorthand)")
	flag.StringVar(directory, "C", "", "Directory to serve files from (shorthand)")
	flag.BoolVar(showVersion, "v", false, "Display version and exit (shorthand)")

	flag.Parse()

	extraHosts, err := allowedHosts.names()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if *showVersion {
		fmt.Printf("Catscope v%s\n", version)
		os.Exit(0)
	}

	if *systemUpdate {
		if err := selfUpdate(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	baseDir := *directory
	if baseDir == "" {
		var err error
		baseDir, err = os.Getwd()
		if err != nil {
			slog.Error("failed to get working directory", "error", err)
			os.Exit(1)
		}
	}

	topDir, err := filepath.Abs(baseDir)
	if err != nil {
		slog.Error("failed to resolve absolute path", "error", err)
		os.Exit(1)
	}

	topDir, err = filepath.EvalSymlinks(topDir)
	if err != nil {
		slog.Error("failed to resolve path", "path", baseDir, "error", err)
		os.Exit(1)
	}

	info, err := os.Stat(topDir)
	if err != nil {
		slog.Error("failed to access directory", "path", topDir, "error", err)
		os.Exit(1)
	}
	if !info.IsDir() {
		slog.Error("not a directory", "path", topDir)
		os.Exit(1)
	}

	var auth *authState
	if *noPassword {
		auth = newAuthState(false, "")
		fmt.Println("WARNING: Running without password authentication.")
	} else {
		passwordHash, err := promptPassword()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		auth = newAuthState(true, passwordHash)
	}

	addr := fmt.Sprintf("%s:%d", *bind, *port)

	if !*quiet && term.IsTerminal(int(os.Stderr.Fd())) {
		fmt.Fprint(os.Stderr, banner)
	}

	fmt.Printf("Catscope v%s\n", version)
	fmt.Printf("Serving files from: %s\n", topDir)
	fmt.Printf("Listening on: http://%s\n", addr)

	if *bind == "0.0.0.0" {
		fmt.Printf("WARNING: Binding to 0.0.0.0 - all files in %s will be accessible from any network host.\n", topDir)
	}

	watcher := newWatcherHub()
	defer watcher.close()

	allowed := buildHostAllowlist(*bind, os.Hostname, extraHosts)
	handler := newHandler(topDir, watcher, auth, allowed)

	slog.Info("starting server", "addr", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
