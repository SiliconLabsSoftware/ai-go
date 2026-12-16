// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_marketplace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Client-owned payloads use reverse-domain namespaces. Runtime directories
// support shared hook scripts and the native manifests used by older clients.
var extensionDirectory = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(?:\.[a-z0-9][a-z0-9-]*)+$`)

var runtimeDirectories = map[string]bool{
	"scripts": true, "context": true, "assets": true,
	".codex-plugin": true, ".cursor-plugin": true, ".claude-plugin": true,
}

var nativeManifestDirs = []string{
	".codex-plugin", ".cursor-plugin", ".claude-plugin",
}

func isManagedPluginDir(name string) bool {
	return runtimeDirectories[name] || extensionDirectory.MatchString(name)
}

// AgentPluginCopy copies the Agent Plugins 1.0 content of src into dst.
//
// It copies plugin.json, mcp.json when that file is present, each immediate
// skills/ directory that contains SKILL.md (including its scripts/,
// references/, and assets/), client extension directories, native client
// manifests, and shared scripts/, context/, and assets/. Other files in src
// are left behind.
//
// Managed destination content is mirrored: each copied skill directory and
// managed runtime or extension directory is replaced, obsolete skill and
// managed directories no longer present in src are removed from dst, and
// mcp.json is removed from dst when src no longer has that file. Unmanaged
// files already at dst (for example README.md) are left alone.
func AgentPluginCopy(src, dst string) error {
	srcRoot, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	srcRoot, err = filepath.EvalSymlinks(srcRoot)
	if err != nil {
		return err
	}
	info, err := os.Stat(srcRoot)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("plugin source %s is not a directory", src)
	}
	manifest := filepath.Join(srcRoot, "plugin.json")
	if st, err := os.Stat(manifest); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("plugin source %s has no plugin.json", src)
	}
	dstRoot, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return err
	}
	if err := copyRegularFile(manifest, filepath.Join(dstRoot, "plugin.json")); err != nil {
		return err
	}
	mcp := filepath.Join(srcRoot, "mcp.json")
	mcpDst := filepath.Join(dstRoot, "mcp.json")
	if st, err := os.Stat(mcp); err == nil && st.Mode().IsRegular() {
		if err := copyRegularFile(mcp, mcpDst); err != nil {
			return err
		}
	} else if err := os.Remove(mcpDst); err != nil && !os.IsNotExist(err) {
		return err
	}
	keepManaged := map[string]struct{}{}
	rootEntries, err := os.ReadDir(srcRoot)
	if err != nil {
		return err
	}
	for _, entry := range rootEntries {
		name := entry.Name()
		if !isManagedPluginDir(name) {
			continue
		}
		source := filepath.Join(srcRoot, name)
		isSymlink := entry.Type()&os.ModeSymlink != 0
		if !entry.IsDir() && !isSymlink {
			continue
		}
		if isSymlink {
			resolved, err := filepath.EvalSymlinks(source)
			if err != nil {
				return err
			}
			if !contained(srcRoot, resolved) {
				return fmt.Errorf("symlink %s resolves outside the plugin source", name)
			}
			resolvedInfo, err := os.Stat(resolved)
			if err != nil {
				return err
			}
			if !resolvedInfo.IsDir() {
				continue
			}
		}
		keepManaged[name] = struct{}{}
		target := filepath.Join(dstRoot, name)
		if err := os.RemoveAll(target); err != nil {
			return err
		}
		// copyTree applies the same symlink containment checks as skill copies.
		if err := copyTree(srcRoot, source, target); err != nil {
			return err
		}
	}
	if err := pruneObsoleteManagedDirs(dstRoot, keepManaged); err != nil {
		return err
	}
	keepSkills := map[string]struct{}{}
	skillsDir := filepath.Join(srcRoot, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillSrc := filepath.Join(skillsDir, entry.Name())
		skillFile := filepath.Join(skillSrc, "SKILL.md")
		st, err := os.Stat(skillFile)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		keepSkills[entry.Name()] = struct{}{}
		skillDst := filepath.Join(dstRoot, "skills", entry.Name())
		if err := os.RemoveAll(skillDst); err != nil {
			return err
		}
		if err := copyTree(srcRoot, skillSrc, skillDst); err != nil {
			return err
		}
	}
	return pruneObsoleteSkills(filepath.Join(dstRoot, "skills"), keepSkills)
}

// pruneObsoleteManagedDirs removes managed runtime and extension directories
// under dstRoot that are not listed in keep. Unmanaged entries are left alone.
func pruneObsoleteManagedDirs(dstRoot string, keep map[string]struct{}) error {
	entries, err := os.ReadDir(dstRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !isManagedPluginDir(name) {
			continue
		}
		if _, ok := keep[name]; ok {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dstRoot, name)); err != nil {
			return err
		}
	}
	return nil
}

// pruneObsoleteSkills removes skill directories under skillsDir that are not
// listed in keep. Non-directory entries are left alone.
func pruneObsoleteSkills(skillsDir string, keep map[string]struct{}) error {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, ok := keep[entry.Name()]; ok {
			continue
		}
		if err := os.RemoveAll(filepath.Join(skillsDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyTree(pluginRoot, src, dst string) error {
	return filepath.WalkDir(src, func(current string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, current)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return err
			}
			if !contained(pluginRoot, resolved) {
				return fmt.Errorf("symlink %s resolves outside the plugin source", rel)
			}
			resolvedInfo, err := os.Stat(resolved)
			if err != nil {
				return err
			}
			if resolvedInfo.IsDir() {
				return copyTree(pluginRoot, resolved, target)
			}
			return copyRegularFile(resolved, target)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyRegularFile(current, target)
	})
}

// AlignPluginName sets plugin.json "name" to dirName when a copied
// manifest still uses the source directory's name. The marketplace
// directory is the name validate checks.
func AlignPluginName(manifestPath, dirName string) error {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	updated, changed, err := replaceJSONName(data, dirName)
	if err != nil || !changed {
		return err
	}
	return os.WriteFile(manifestPath, updated, 0o644)
}

// alignCopiedManifests aligns plugin.json and any present native client
// manifests under dstRoot so their "name" matches dirName.
func alignCopiedManifests(dstRoot, dirName string) error {
	if err := AlignPluginName(filepath.Join(dstRoot, "plugin.json"), dirName); err != nil {
		return err
	}
	for _, dir := range nativeManifestDirs {
		manifest := filepath.Join(dstRoot, dir, "plugin.json")
		st, err := os.Stat(manifest)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if !st.Mode().IsRegular() {
			continue
		}
		if err := AlignPluginName(manifest, dirName); err != nil {
			return err
		}
	}
	return nil
}

// replaceJSONName rewrites the top-level name string and leaves the rest
// of the manifest bytes in place.
func replaceJSONName(data []byte, dirName string) ([]byte, bool, error) {
	var probe struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, false, fmt.Errorf("plugin.json: %w", err)
	}
	if probe.Name == dirName {
		return data, false, nil
	}
	old, err := json.Marshal(probe.Name)
	if err != nil {
		return nil, false, err
	}
	next, err := json.Marshal(dirName)
	if err != nil {
		return nil, false, err
	}
	key := []byte(`"name"`)
	idx := bytes.Index(data, key)
	if idx < 0 {
		return nil, false, fmt.Errorf("plugin.json has no name field")
	}
	rel := bytes.Index(data[idx+len(key):], old)
	if rel < 0 {
		return nil, false, fmt.Errorf("plugin.json name value was not found")
	}
	abs := idx + len(key) + rel
	out := make([]byte, 0, len(data)-len(old)+len(next))
	out = append(out, data[:abs]...)
	out = append(out, next...)
	out = append(out, data[abs+len(old):]...)
	return out, true, nil
}

func copyRegularFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func contained(root, target string) bool {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
