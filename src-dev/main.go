// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

// Command ai-dev is local/CI development tooling for ai-go (not a library package).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SiliconLabsSoftware/util-go/w_dev"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "ai-dev: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) >= 2 && args[0] == "version" && args[1] == "check" {
		if len(args) != 3 {
			return fmt.Errorf("usage: ai-dev version check <tag>\n\nExample:\n  go run ./src-dev version check ${GITHUB_REF_NAME}")
		}
		return versionCheck(args[2])
	}
	return fmt.Errorf("usage: ai-dev version check <tag>")
}

func versionCheck(tag string) error {
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	ok, err := w_dev.MatchesVersion(tag, root)
	if err != nil {
		return err
	}
	ver, err := w_dev.ReadVersion(root)
	if err != nil {
		return err
	}
	tag = strings.TrimSpace(tag)
	if !ok {
		return fmt.Errorf("VERSION (%s) must match tag %s (expected v%s)", ver.String(), tag, ver.String())
	}
	fmt.Printf("VERSION %s matches tag %s\n", ver.String(), tag)
	return nil
}

func findRepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		gomod := filepath.Join(dir, "go.mod")
		if data, err := os.ReadFile(gomod); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.TrimSpace(line) == "module github.com/SiliconLabsSoftware/ai-go" {
					return dir, nil
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find ai-go repo root from %s", wd)
		}
		dir = parent
	}
}
