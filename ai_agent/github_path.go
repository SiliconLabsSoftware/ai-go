// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_agent

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AppendBinaryLocationToGithubPath appends ConfiguredAgent.BinaryLocation as a line to the file
// named by GITHUB_PATH when BinaryLocation is non-empty and GITHUB_PATH is set (GitHub Actions).
// A leading tilde in BinaryLocation is expanded with the current user's home directory so the
// path is usable on the runner PATH.
func AppendBinaryLocationToGithubPath(pathAddition string) error {
	if pathAddition == "" {
		return nil
	}
	githubPathFile := os.Getenv("GITHUB_PATH")
	if githubPathFile == "" {
		return nil
	}
	line, err := ExpandBinaryLocationPath(pathAddition)
	if err != nil {
		return err
	}
	if line == "" {
		return nil
	}

	data, err := os.ReadFile(githubPathFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read GITHUB_PATH file %s: %w", githubPathFile, err)
	}

	f, err := os.OpenFile(githubPathFile, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("open GITHUB_PATH file %s: %w", githubPathFile, err)
	}
	defer f.Close()

	var buf bytes.Buffer
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		buf.WriteByte('\n')
	}
	buf.WriteString(line)
	buf.WriteByte('\n')
	if _, err := f.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("append to GITHUB_PATH file %s: %w", githubPathFile, err)
	}
	return nil
}

func ExpandBinaryLocationPath(loc string) (string, error) {
	if loc == "" {
		return "", nil
	}
	if loc[0] != '~' {
		return loc, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("user home for BinaryLocation: %w", err)
	}
	if len(loc) >= 2 && (loc[1] == '/' || loc[1] == filepath.Separator) {
		return filepath.Join(home, loc[2:]), nil
	}

	loc = strings.TrimSpace(loc)
	return loc, nil
}
