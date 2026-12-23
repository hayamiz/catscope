package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHasImageMagick(t *testing.T) {
	// Just verify it doesn't panic
	_ = hasImageMagick()
}

func TestConvertEPSToPNG_NoImageMagick(t *testing.T) {
	if hasImageMagick() {
		t.Skip("ImageMagick is installed, skipping unavailable test")
	}
	_, err := convertEPSToPNG("/tmp/nonexistent.eps")
	if err == nil {
		t.Error("expected error when ImageMagick is not available")
	}
}

func TestPixelThreshold(t *testing.T) {
	if pixelThreshold != 524288 {
		t.Errorf("expected threshold 524288, got %d", pixelThreshold)
	}
}

// writeStub writes an executable shell script named name into dir.
func writeStub(t *testing.T, dir, name, body string) {
	t.Helper()
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// stubPath limits PATH to dir so that only the stubs are found.
func stubPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir)
}

const stubBody = `
# Only shell builtins: PATH holds nothing but the stubs.
tool="${0##*/}"
if [ "$tool" = "magick" ]; then tool="$1"; fi
case "$tool" in
  identify) echo "100 100" ;;
  convert) printf 'PNGDATA-%s' "$0" ;;
esac
`

func TestImageMagickDetection(t *testing.T) {
	tests := []struct {
		name     string
		stubs    []string
		want     bool
		wantProg string // base name of the program convertEPSToPNG ran
	}{
		{"none", nil, false, ""},
		{"magick only", []string{"magick"}, true, "magick"},
		{"convert and identify only", []string{"convert", "identify"}, true, "convert"},
		{"convert only", []string{"convert"}, false, ""},
		{"identify only", []string{"identify"}, false, ""},
		{"magick preferred over legacy", []string{"magick", "convert", "identify"}, true, "magick"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, s := range tt.stubs {
				writeStub(t, dir, s, stubBody)
			}
			stubPath(t, dir)
			if got := hasImageMagick(); got != tt.want {
				t.Fatalf("hasImageMagick() = %v, want %v", got, tt.want)
			}
			data, err := convertEPSToPNG(filepath.Join(dir, "in.eps"))
			if !tt.want {
				if !errors.Is(err, errImageMagickUnavailable) {
					t.Fatalf("err = %v, want errImageMagickUnavailable", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("convertEPSToPNG: %v", err)
			}
			if want := "PNGDATA-" + filepath.Join(dir, tt.wantProg); string(data) != want {
				t.Errorf("output = %q, want %q", data, want)
			}
		})
	}
}

func TestGetImageDimensions_Magick(t *testing.T) {
	dir := t.TempDir()
	writeStub(t, dir, "magick", stubBody)
	stubPath(t, dir)
	w, h, err := getImageDimensions("x.eps")
	if err != nil || w != 100 || h != 100 {
		t.Errorf("getImageDimensions = %d, %d, %v; want 100, 100, nil", w, h, err)
	}
}
