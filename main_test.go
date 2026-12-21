package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckUploadFlags(t *testing.T) {
	tests := []struct {
		name        string
		noPassword  bool
		allowUpload bool
		maxSize     string
		want        int64
		wantErr     string
	}{
		{"defaults", false, false, "100MB", 100 << 20, ""},
		{"allow upload", false, true, "100MB", 100 << 20, ""},
		{"no password", true, false, "100MB", 100 << 20, ""},
		{"no password with allow upload", true, true, "100MB", 0, "--allow-upload cannot be used with --no-password"},
		{"custom size", false, true, "500MB", 500 << 20, ""},
		{"no limit", false, true, "0", 0, ""},
		{"invalid size", false, false, "lots", 0, "--max-upload-size"},
		{"negative size", false, false, "-1MB", 0, "--max-upload-size"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkUploadFlags(tt.noPassword, tt.allowUpload, tt.maxSize)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected an error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %d, got %d", tt.want, got)
			}
		})
	}
}

func TestDecideUpload(t *testing.T) {
	errAsk := errors.New("read failed")
	tests := []struct {
		name        string
		noPassword  bool
		allowUpload bool
		answer      bool
		askErr      error
		want        bool
		wantAsked   bool
		wantErr     bool
	}{
		{"no password: always disabled", true, false, true, nil, false, false, false},
		{"allow upload: enabled without asking", false, true, false, nil, true, false, false},
		{"password, answered yes", false, false, true, nil, true, true, false},
		{"password, answered no", false, false, false, nil, false, true, false},
		{"password, reading failed", false, false, false, errAsk, false, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := false
			got, err := decideUpload(tt.noPassword, tt.allowUpload, func() (bool, error) {
				asked = true
				return tt.answer, tt.askErr
			})
			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
			if asked != tt.wantAsked {
				t.Errorf("asked = %v, want %v", asked, tt.wantAsked)
			}
		})
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("broken terminal") }

func TestAskEnableUpload(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"y\n", true},
		{"yes\n", true},
		{"Y\n", true},
		{"YES\n", true},
		{"Yes\n", true},
		{"  y  \n", true},
		{"y\r\n", true},
		{"y", true}, // end of input without a newline
		{"\n", false},
		{"", false},
		{"n\n", false},
		{"no\n", false},
		{"N\n", false},
		{"yess\n", false},
		{"ye\n", false},
		{"sure\n", false},
		{"1\n", false},
		{"y es\n", false},
		{"n\ny\n", false}, // only the first line counts
	}
	for _, tt := range tests {
		t.Run(strings.ReplaceAll(tt.input, "\n", `\n`), func(t *testing.T) {
			var out bytes.Buffer
			got, err := askEnableUpload(strings.NewReader(tt.input), &out)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
			if !strings.HasPrefix(out.String(), "Enable file upload? [y/N]: ") {
				t.Errorf("unexpected prompt %q", out.String())
			}
		})
	}

	t.Run("read error", func(t *testing.T) {
		var out bytes.Buffer
		if _, err := askEnableUpload(errReader{}, &out); err == nil {
			t.Error("expected an error")
		}
	})
}

// TestRunMainHelper runs main() in a child process started by
// TestMainExitCodes. It does nothing in a normal test run.
func TestRunMainHelper(t *testing.T) {
	args := os.Getenv("CATSCOPE_TEST_MAIN_ARGS")
	if args == "" {
		t.Skip("only runs as a helper process")
	}
	os.Args = append([]string{"catscope"}, strings.Split(args, "\x1f")...)
	main()
	os.Exit(0)
}

// TestMainExitCodes runs catscope's main in a child process and checks
// that invalid upload flags end it with status 1 before any password
// prompt, and that valid flags reach the prompt.
func TestMainExitCodes(t *testing.T) {
	prompt := strings.TrimSuffix(passwordPromptText, ": ")
	tests := []struct {
		name       string
		args       []string
		wantErr    string
		wantPrompt bool
	}{
		{"no password with allow upload", []string{"--no-password", "--allow-upload"}, "--allow-upload cannot be used with --no-password", false},
		{"allow upload with no password, other order", []string{"--allow-upload", "--no-password"}, "--allow-upload cannot be used with --no-password", false},
		{"invalid size", []string{"--max-upload-size", "lots"}, "--max-upload-size", false},
		{"invalid size with allow upload", []string{"--allow-upload", "--max-upload-size=1.5GB"}, "--max-upload-size", false},
		// The child's stdin is the null device, not a terminal, so reading
		// the password fails at once and main exits before it listens.
		// --port 0 keeps it off the default port all the same. This case
		// shows that the cases above look for the prompt really printed.
		{"valid flags reach the password prompt", []string{"--port", "0"}, "failed to read password", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// cmd.Stdin is nil, so the child reads from the null device.
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunMainHelper$")
			cmd.Env = append(os.Environ(), "CATSCOPE_TEST_MAIN_ARGS="+strings.Join(append(tt.args, "--directory", t.TempDir()), "\x1f"))
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Fatalf("expected exit status 1, got %v (stderr %q)", err, stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantErr) {
				t.Errorf("expected %q in stderr, got %q", tt.wantErr, stderr.String())
			}
			shown := strings.Contains(stderr.String(), prompt)
			if shown && !tt.wantPrompt {
				t.Errorf("the password prompt was shown: %q", stderr.String())
			}
			if !shown && tt.wantPrompt {
				t.Errorf("expected the password prompt %q in stderr, got %q", prompt, stderr.String())
			}
		})
	}
}
