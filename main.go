package main

import (
	"embed"
	"errors"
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
	allowUpload := flag.Bool("allow-upload", false, "Enable file upload without asking (requires password authentication)")
	maxUploadSize := flag.String("max-upload-size", "100MB", "Maximum size of one uploaded `file` (bytes, or with KB, MB or GB; 0 for no limit)")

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

	// Checked before the password prompt, so that a wrong combination
	// fails at once.
	maxUpload, err := checkUploadFlags(*noPassword, *allowUpload, *maxUploadSize)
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
		passwordHash, err := promptPassword(readTerminalPassword, os.Stderr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		auth = newAuthState(true, passwordHash)
	}

	uploadEnabled, err := decideUpload(*noPassword, *allowUpload, func() (bool, error) {
		return askEnableUpload(os.Stdin, os.Stderr)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	upload := uploadConfig{enabled: uploadEnabled, maxSize: maxUpload}

	addr := fmt.Sprintf("%s:%d", *bind, *port)

	if !*quiet && term.IsTerminal(int(os.Stderr.Fd())) {
		fmt.Fprint(os.Stderr, banner)
	}

	fmt.Printf("Catscope v%s\n", version)
	fmt.Printf("Serving files from: %s\n", topDir)
	fmt.Printf("Listening on: http://%s\n", addr)
	if upload.enabled {
		fmt.Println("Upload: enabled")
	} else {
		fmt.Println("Upload: disabled")
	}

	if *bind == "0.0.0.0" {
		fmt.Printf("WARNING: Binding to 0.0.0.0 - all files in %s will be accessible from any network host.\n", topDir)
	}

	watcher := newWatcherHub()
	defer watcher.close()

	allowed := buildHostAllowlist(*bind, os.Hostname, extraHosts)
	handler := newHandler(topDir, watcher, auth, allowed, upload)

	slog.Info("starting server", "addr", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}

// checkUploadFlags validates the upload flags and returns the per-file
// upload limit in bytes. --allow-upload is rejected with --no-password,
// because upload must never be open to anyone who can reach the server.
func checkUploadFlags(noPassword, allowUpload bool, maxUploadSize string) (int64, error) {
	if noPassword && allowUpload {
		return 0, errors.New("--allow-upload cannot be used with --no-password")
	}
	size, err := parseSize(maxUploadSize)
	if err != nil {
		return 0, fmt.Errorf("--max-upload-size: %w", err)
	}
	return size, nil
}

// decideUpload decides whether upload is enabled. It is always disabled
// with --no-password and enabled with --allow-upload. Otherwise ask is
// called (after the password prompt) and its answer decides.
func decideUpload(noPassword, allowUpload bool, ask func() (bool, error)) (bool, error) {
	switch {
	case noPassword:
		return false, nil
	case allowUpload:
		return true, nil
	}
	return ask()
}
