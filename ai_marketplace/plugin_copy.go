/*
Copyright © 2026 Silicon Labs
*/

package ai_marketplace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// AgentPluginCopy copies the Agent Plugins 1.0 content of src into dst.
//
// It copies plugin.json, mcp.json when that file is present, and each
// immediate skills/ directory that contains SKILL.md. A skill copy includes
// the rest of that skill directory, such as scripts/, references/, and
// assets/. Other files in src are left behind.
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
	if st, err := os.Stat(mcp); err == nil && st.Mode().IsRegular() {
		if err := copyRegularFile(mcp, filepath.Join(dstRoot, "mcp.json")); err != nil {
			return err
		}
	}
	skillsDir := filepath.Join(srcRoot, "skills")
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
		skillSrc := filepath.Join(skillsDir, entry.Name())
		skillFile := filepath.Join(skillSrc, "SKILL.md")
		st, err := os.Stat(skillFile)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		skillDst := filepath.Join(dstRoot, "skills", entry.Name())
		if err := copyTree(srcRoot, skillSrc, skillDst); err != nil {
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
