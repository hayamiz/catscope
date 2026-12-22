package main

import (
	"bytes"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

const pixelThreshold = 524288

// imageMagickCommand returns the program and leading arguments that run the
// ImageMagick tool named tool ("convert" or "identify"). ImageMagick 7 may
// install only "magick" (run as "magick convert ..."), so "magick" is
// preferred when it is on PATH. Otherwise the legacy standalone tool is used,
// provided that both "convert" and "identify" are available. ok is false when
// neither form is usable.
func imageMagickCommand(tool string) (prog string, prefix []string, ok bool) {
	if p, err := exec.LookPath("magick"); err == nil {
		return p, []string{tool}, true
	}
	if _, err := exec.LookPath("convert"); err != nil {
		return "", nil, false
	}
	if _, err := exec.LookPath("identify"); err != nil {
		return "", nil, false
	}
	p, err := exec.LookPath(tool)
	if err != nil {
		return "", nil, false
	}
	return p, nil, true
}

// hasImageMagick checks if ImageMagick is available, either as the
// ImageMagick 7 "magick" command or as the legacy "convert" and "identify".
func hasImageMagick() bool {
	_, _, ok := imageMagickCommand("convert")
	return ok
}

// getImageDimensions uses identify to get width and height of an image.
func getImageDimensions(path string) (int, int, error) {
	prog, prefix, ok := imageMagickCommand("identify")
	if !ok {
		return 0, 0, errImageMagickUnavailable
	}
	cmd := exec.Command(prog, append(prefix, "-format", "%w %h", path)...)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, fmt.Errorf("identify failed: %w", err)
	}
	parts := strings.Fields(strings.TrimSpace(string(out)))
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("unexpected identify output: %s", string(out))
	}
	w, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("parse width: %w", err)
	}
	h, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("parse height: %w", err)
	}
	return w, h, nil
}

// convertEPSToPNG converts an EPS file to PNG using ImageMagick.
// Returns the PNG data or an error.
func convertEPSToPNG(path string) ([]byte, error) {
	if !hasImageMagick() {
		return nil, errImageMagickUnavailable
	}

	prog, prefix, ok := imageMagickCommand("convert")
	if !ok {
		return nil, errImageMagickUnavailable
	}
	args := append([]string{}, prefix...)

	w, h, err := getImageDimensions(path)
	if err == nil {
		pixels := w * h
		if pixels > 0 && pixels < pixelThreshold {
			dpi := int(math.Floor(72 * math.Sqrt(float64(pixelThreshold)/float64(pixels))))
			args = append(args, "-density", strconv.Itoa(dpi))
		}
	}
	// If identify fails, convert without DPI specification

	args = append(args, path, "png:-")

	cmd := exec.Command(prog, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("convert failed: %s: %w", stderr.String(), err)
	}

	return stdout.Bytes(), nil
}

var errImageMagickUnavailable = fmt.Errorf("ImageMagick is not installed")
