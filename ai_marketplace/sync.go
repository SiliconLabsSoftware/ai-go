// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

// Package ai_marketplace reads ai-package.json and syncs Agent Plugin
// marketplaces for coding agents (Cursor, Copilot, Claude, Codex, and similar).
package ai_marketplace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

// NoEmoji selects the ASCII fallbacks from w_go when printing sync progress.
// Callers such as the slap CLI set this from --no-emoji.
var NoEmoji bool

func emoji(e w_go.EmojiType) string {
	return e.Emoji(NoEmoji)
}

func emsg(e w_go.EmojiType, text string) string {
	prefix := emoji(e)
	if prefix == "" {
		return text
	}
	return prefix + " " + text
}

// ErrNotSynchronized is returned by SyncTest when SyncAll would modify the repository.
var ErrNotSynchronized = errors.New("sync: repository is not synchronized")

// errSourceMissing is returned when a plugin source other than "here" cannot
// be reached. Sync reports it as a warning and continues.
var errSourceMissing = errors.New("source is not accessible")

type missingSourceError struct {
	source string
	err    error
}

func (e *missingSourceError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("source %s is not accessible", e.source)
	}
	return fmt.Sprintf("source %s is not accessible: %v", e.source, e.err)
}

func (e *missingSourceError) Unwrap() error { return e.err }

func (e *missingSourceError) Is(target error) bool {
	return target == errSourceMissing
}

// Plugin is one entry in ai-package.json.
type Plugin struct {
	Path   string   `json:"path"`
	Name   string   `json:"name"`
	Alias  []string `json:"alias"`
	Source string   `json:"source"`
	// Published controls marketplace sync and validate --all.
	// nil or true means published; false means unpublished.
	// JSON may use a boolean or the strings "true" / "false".
	Published *flexibleBool `json:"published,omitempty"`
}

// IsPublished reports whether the plugin is included in marketplaces and
// validate --all. Missing published defaults to true.
func (p Plugin) IsPublished() bool {
	if p.Published == nil {
		return true
	}
	return bool(*p.Published)
}

// PublishedPlugins returns the plugins that are published for marketplace
// sync and validate --all.
func PublishedPlugins(file File) []Plugin {
	out := make([]Plugin, 0, len(file.Plugins))
	for _, plugin := range file.Plugins {
		if plugin.IsPublished() {
			out = append(out, plugin)
		}
	}
	return out
}

// flexibleBool unmarshals JSON true/false or "true"/"false".
type flexibleBool bool

func (b *flexibleBool) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return fmt.Errorf("published value is empty")
	}
	var v bool
	if err := json.Unmarshal(data, &v); err == nil {
		*b = flexibleBool(v)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("published: want true or false, got %s", data)
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "1":
		*b = true
	case "false", "no", "0":
		*b = false
	default:
		return fmt.Errorf("published: want true or false, got %q", s)
	}
	return nil
}

func (b flexibleBool) MarshalJSON() ([]byte, error) {
	return json.Marshal(bool(b))
}

// Marketplace is one agent catalog listed in ai-package.json.
// Metadata is the marketplace file path, relative to the ai-package.json directory.
type Marketplace struct {
	Agent    string `json:"agent"`
	Metadata string `json:"metadata"`
}

// Owner is the marketplace owner written into every agent catalog envelope.
type Owner struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
}

// File is the ai-package.json document. Root is the directory that contains it.
// Name, DisplayName, Description, Owner, Version, and PluginRoot form the
// shared marketplace catalog envelope rewritten by sync.
type File struct {
	Root          string
	Version       string        `json:"version"`
	Name          string        `json:"name"`
	DisplayName   string        `json:"displayName,omitempty"`
	Description   string        `json:"description,omitempty"`
	Owner         Owner         `json:"owner,omitempty"`
	PluginRoot    string        `json:"pluginRoot,omitempty"`
	AllowedPrefix string        `json:"allowedPrefix,omitempty"`
	Plugins       []Plugin      `json:"plugins"`
	Marketplaces  []Marketplace `json:"marketplaces"`
}

// Find walks up from start and returns the first ai-package.json it finds.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "ai-package.json")
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("ai-package.json not found from %s", start)
		}
		dir = parent
	}
}

// Resolve returns the path to ai-package.json.
// When explicit is non-empty, it may name the file or a directory that
// contains ai-package.json. Otherwise Find walks up from start.
func Resolve(explicit, start string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit == "" {
		return Find(start)
	}
	path, err := filepath.Abs(explicit)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("ai-package.json not found: %s", path)
		}
		return "", fmt.Errorf("ai-package.json: %w", err)
	}
	if info.IsDir() {
		candidate := filepath.Join(path, "ai-package.json")
		cinfo, err := os.Stat(candidate)
		if err != nil || !cinfo.Mode().IsRegular() {
			return "", fmt.Errorf("ai-package.json not found: %s", candidate)
		}
		return candidate, nil
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("ai-package.json: %s is not a file", path)
	}
	return path, nil
}

// Load reads an ai-package.json file.
func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	var file File
	if err := json.Unmarshal(data, &file); err != nil {
		return File{}, errParsingFile(path)
	}
	root, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return File{}, err
	}
	file.Root = root
	return file, nil
}

// SyncOptions changes how remote plugin sources are fetched.
type SyncOptions struct {
	// Branch is a Git branch or tag cloned from remote sources. It does not
	// apply to local-path sources or to plugins whose source is "here".
	Branch string
}

// syncBranch returns the branch from the first SyncOptions that sets one.
// A leading "-" is rejected so the value cannot be read as a git option.
func syncBranch(opts []SyncOptions) (string, error) {
	branch := ""
	for _, opt := range opts {
		if b := strings.TrimSpace(opt.Branch); b != "" {
			branch = b
			break
		}
	}
	if strings.HasPrefix(branch, "-") {
		return "", fmt.Errorf("sync: invalid branch %q", branch)
	}
	return branch, nil
}

// SyncAll runs SyncOne for every published plugin, each in its own goroutine.
// Unpublished plugins are left alone on disk. When every copy succeeds, each
// marketplace catalog is fully rewritten from the ai-package.json envelope and
// the published plugins that have a usable destination copy.
func SyncAll(file File, out io.Writer, opts ...SyncOptions) error {
	branch, err := syncBranch(opts)
	if err != nil {
		return err
	}
	published := PublishedPlugins(file)
	var wg sync.WaitGroup
	var mu sync.Mutex
	errs := make([]error, len(published))
	for i := range published {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = syncOne(file, published[i], out, &mu, branch)
		}(i)
	}
	wg.Wait()
	active, _, warnings, failed := classifySync(file.Root, published, errs)
	if len(failed) > 0 {
		writeSourceWarnings(out, warnings)
		return fmt.Errorf("sync: %s", strings.Join(failed, "; "))
	}
	if err := syncMarketplaces(file, active, out); err != nil {
		writeSourceWarnings(out, warnings)
		return err
	}
	writeSourceWarnings(out, warnings)
	return nil
}

// SyncTest reports whether SyncAll would modify this repository.
// It does not write plugin files or marketplace catalogs.
// When nothing would change, it prints "Everything is synchronized."
// Otherwise it prints the differences and returns ErrNotSynchronized.
func SyncTest(file File, out io.Writer, opts ...SyncOptions) error {
	branch, err := syncBranch(opts)
	if err != nil {
		return err
	}
	problems, warnings, err := syncDrift(file, branch)
	if err != nil {
		writeSourceWarnings(out, warnings)
		return err
	}
	if len(problems) == 0 {
		if len(warnings) == 0 {
			fmt.Fprintln(out, emsg(w_go.EmojiCheck, "Everything is synchronized."))
		}
		writeSourceWarnings(out, warnings)
		return nil
	}
	fmt.Fprintln(out, emsg(w_go.EmojiFail, ErrNotSynchronized.Error()))
	for _, problem := range problems {
		fmt.Fprintln(out, emsg(w_go.EmojiPointRight, problem))
	}
	writeSourceWarnings(out, warnings)
	return fmt.Errorf("%w\n%s", ErrNotSynchronized, strings.Join(problems, "\n"))
}

// syncDrift lists plugin copies and marketplace catalogs SyncAll would change.
// warnings are plugin sources that could not be reached. Those plugins are
// left as they are on disk and omitted from regenerated catalogs when no
// destination copy exists.
func syncDrift(file File, branch string) ([]string, []string, error) {
	var problems []string
	var warnings []string
	published := PublishedPlugins(file)
	manifests := make([]pluginManifest, 0, len(published))
	seen := make(map[string]struct{}, len(published))
	for _, plugin := range published {
		manifest, dirty, cleanup, err := inspectPlugin(file, plugin, branch)
		if cleanup != nil {
			defer cleanup()
		}
		if errors.Is(err, errSourceMissing) {
			warnings = append(warnings, sourceWarning(plugin))
			if !destManifestAvailable(file.Root, plugin) {
				continue
			}
			manifest, err = loadPluginManifest(file.Root, plugin)
		}
		if err != nil {
			return nil, warnings, err
		}
		if dirty {
			problems = append(problems, fmt.Sprintf("sync: %s would change", pluginPath(plugin)))
		}
		if len(file.Marketplaces) == 0 {
			continue
		}
		if _, ok := seen[manifest.name]; ok {
			return nil, warnings, fmt.Errorf("sync marketplace: more than one plugin is named %q", manifest.name)
		}
		seen[manifest.name] = struct{}{}
		manifests = append(manifests, manifest)
	}
	if len(file.Marketplaces) == 0 {
		return problems, warnings, nil
	}
	drift, err := marketplaceDrift(file, manifests)
	if err != nil {
		return nil, warnings, err
	}
	return append(problems, drift...), warnings, nil
}

// inspectPlugin reports whether a copy would change the destination.
// The manifest is the plugin.json SyncAll would use afterwards: the
// destination for a "here" plugin, and the source for every other plugin.
func inspectPlugin(file File, plugin Plugin, branch string) (pluginManifest, bool, func(), error) {
	if strings.TrimSpace(plugin.Source) == "here" {
		if len(file.Marketplaces) == 0 {
			return pluginManifest{}, false, nil, nil
		}
		manifest, err := loadPluginManifest(file.Root, plugin)
		return manifest, false, nil, err
	}
	src, cleanup, err := resolveSource(file.Root, plugin.Source, branch)
	if errors.Is(err, errSourceMissing) {
		return pluginManifest{}, false, cleanup, err
	}
	if err != nil {
		return pluginManifest{}, false, cleanup, fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	dest, err := resolveDest(file.Root, plugin.Path)
	if err != nil {
		return pluginManifest{}, false, cleanup, fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	dirty, err := copyWouldChange(src, dest)
	if err != nil {
		return pluginManifest{}, false, cleanup, fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	if len(file.Marketplaces) == 0 {
		return pluginManifest{}, dirty, cleanup, nil
	}
	rel := cleanRel(plugin.Path)
	manifest, err := readPluginManifest(plugin, rel, src)
	if err != nil {
		return pluginManifest{}, false, cleanup, err
	}
	// SyncOne renames the copied manifest to the destination directory.
	// Drift must expect that name, not the name in the source tree.
	manifest.name = manifest.dirName
	return manifest, dirty, cleanup, nil
}

func pluginPath(plugin Plugin) string {
	if rel := cleanRel(plugin.Path); rel != "" {
		return rel
	}
	return pluginLabel(plugin)
}

// copyWouldChange reports whether AgentPluginCopy would leave different
// bytes at dst. Unmanaged files already at dst (outside plugin.json,
// mcp.json, skills/, and managed runtime or extension directories) are
// ignored. Managed content is compared both ways so missing source files
// that would be pruned count as drift.
func copyWouldChange(src, dst string) (bool, error) {
	parent, err := os.MkdirTemp("", "slap-sync-test-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(parent)
	staged := filepath.Join(parent, "plugin")
	if err := AgentPluginCopy(src, staged); err != nil {
		return false, err
	}
	if err := alignCopiedManifests(staged, filepath.Base(dst)); err != nil {
		return false, err
	}
	stagedFiles, err := managedPluginFiles(staged)
	if err != nil {
		return false, err
	}
	destFiles, err := managedPluginFiles(dst)
	if err != nil {
		return false, err
	}
	for rel := range stagedFiles {
		same, err := sameFileBytes(filepath.Join(staged, rel), filepath.Join(dst, rel))
		if err != nil {
			return false, err
		}
		if !same {
			return true, nil
		}
	}
	for rel := range destFiles {
		if _, ok := stagedFiles[rel]; !ok {
			return true, nil
		}
	}
	return false, nil
}

// managedPluginFiles lists relative paths under root that AgentPluginCopy
// owns: plugin.json, mcp.json when present, every regular file under skills/,
// and every regular file under managed runtime and extension directories.
func managedPluginFiles(root string) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("plugin destination %s is not a directory", root)
	}
	for _, name := range []string{"plugin.json", "mcp.json"} {
		path := filepath.Join(root, name)
		st, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if st.Mode().IsRegular() {
			out[name] = struct{}{}
		}
	}
	walkDirs := []string{filepath.Join(root, "skills")}
	rootEntries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range rootEntries {
		if entry.IsDir() && isManagedPluginDir(entry.Name()) {
			walkDirs = append(walkDirs, filepath.Join(root, entry.Name()))
		}
	}
	for _, dir := range walkDirs {
		err = filepath.WalkDir(dir, func(current string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if current == dir && os.IsNotExist(walkErr) {
					return nil
				}
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, current)
			if err != nil {
				return err
			}
			out[rel] = struct{}{}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func sameFileBytes(left, right string) (bool, error) {
	a, err := os.ReadFile(left)
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(right)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return bytes.Equal(a, b), nil
}

// SyncPlugin syncs the one plugin whose name or alias is x.
// When the copy succeeds (or the plugin is unpublished), every marketplace
// catalog is fully rewritten from the ai-package.json envelope and all
// published plugins with a usable destination copy.
func SyncPlugin(file File, x string, out io.Writer, opts ...SyncOptions) error {
	branch, err := syncBranch(opts)
	if err != nil {
		return err
	}
	matches := make([]Plugin, 0, 1)
	for _, plugin := range file.Plugins {
		if plugin.Name == x || aliasMatch(plugin.Alias, x) {
			matches = append(matches, plugin)
		}
	}
	if len(matches) == 0 {
		return fmt.Errorf("sync: no plugin matches %q", x)
	}
	if len(matches) > 1 {
		return fmt.Errorf("sync: %q matches more than one plugin", x)
	}
	if !matches[0].IsPublished() {
		fmt.Fprintln(out, emsg(w_go.EmojiWarning, fmt.Sprintf("sync: %s is unpublished; leaving plugin files alone and rewriting marketplace catalogs without it", pluginLabel(matches[0]))))
		return syncMarketplaces(file, catalogPlugins(file.Root, PublishedPlugins(file)), out)
	}
	var mu sync.Mutex
	err = syncOne(file, matches[0], out, &mu, branch)
	if errors.Is(err, errSourceMissing) {
		if destManifestAvailable(file.Root, matches[0]) {
			if err := syncMarketplaces(file, catalogPlugins(file.Root, PublishedPlugins(file)), out); err != nil {
				writeSourceWarnings(out, []string{sourceWarning(matches[0])})
				return err
			}
		}
		writeSourceWarnings(out, []string{sourceWarning(matches[0])})
		return nil
	}
	if err != nil {
		return err
	}
	return syncMarketplaces(file, catalogPlugins(file.Root, PublishedPlugins(file)), out)
}

// catalogPlugins returns published plugins that have a destination plugin.json.
func catalogPlugins(root string, plugins []Plugin) []Plugin {
	out := make([]Plugin, 0, len(plugins))
	for _, plugin := range plugins {
		if destManifestAvailable(root, plugin) {
			out = append(out, plugin)
		}
	}
	return out
}

// SyncOne syncs a single plugin entry from its default branch.
func SyncOne(file File, plugin Plugin, out io.Writer, mu *sync.Mutex) error {
	return syncOne(file, plugin, out, mu, "")
}

// syncOne syncs a single plugin entry. branch applies only to remote sources.
func syncOne(file File, plugin Plugin, out io.Writer, mu *sync.Mutex, branch string) error {
	if strings.TrimSpace(plugin.Source) == "here" {
		mu.Lock()
		fmt.Fprintln(out, emsg(w_go.EmojiCheck, "Plugin root source is local; no remote sync required."))
		mu.Unlock()
		return nil
	}
	src, cleanup, err := resolveSource(file.Root, plugin.Source, branch)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	dest, err := resolveDest(file.Root, plugin.Path)
	if err != nil {
		return fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	if err := AgentPluginCopy(src, dest); err != nil {
		return fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	if err := alignCopiedManifests(dest, filepath.Base(dest)); err != nil {
		return fmt.Errorf("sync %s: %w", pluginLabel(plugin), err)
	}
	mu.Lock()
	fmt.Fprintln(out, emsg(w_go.EmojiPackage, fmt.Sprintf("sync: copied %s into %s", plugin.Source, dest)))
	mu.Unlock()
	return nil
}

func aliasMatch(aliases []string, x string) bool {
	for _, alias := range aliases {
		if alias == x {
			return true
		}
	}
	return false
}

func pluginLabel(plugin Plugin) string {
	if plugin.Name != "" {
		return plugin.Name
	}
	return plugin.Path
}

func resolveDest(root, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("plugin path is empty")
	}
	if filepath.IsAbs(path) {
		return filepath.Abs(path)
	}
	return filepath.Abs(filepath.Join(root, path))
}

func resolveSource(root, source, branch string) (string, func(), error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return "", nil, fmt.Errorf("plugin source is empty")
	}
	if isRemote(source) {
		dir, err := fetchRemote(source, branch)
		if err != nil {
			return "", nil, err
		}
		return dir, func() { _ = os.RemoveAll(filepath.Dir(dir)) }, nil
	}
	local := source
	if !filepath.IsAbs(local) {
		local = filepath.Join(root, local)
	}
	abs, err := filepath.Abs(local)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, &missingSourceError{source: source, err: err}
		}
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("source %s is not a directory", source)
	}
	return abs, nil, nil
}

func isRemote(source string) bool {
	return strings.Contains(source, "://") || strings.HasPrefix(source, "git@")
}

func fetchRemote(source, branch string) (string, error) {
	parent, err := os.MkdirTemp("", "slap-sync-")
	if err != nil {
		return "", err
	}
	dest := filepath.Join(parent, "src")
	args := []string{"clone", "--depth", "1"}
	if branch != "" {
		// The = form keeps the branch value from being read as a separate option.
		args = append(args, "--branch="+branch)
	}
	args = append(args, source, dest)
	cmd := exec.Command("git", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(parent)
		text := strings.TrimSpace(string(out))
		var cloneErr error
		if text == "" {
			cloneErr = fmt.Errorf("git clone %s: %w", source, err)
		} else {
			cloneErr = fmt.Errorf("git clone %s: %w: %s", source, err, text)
		}
		if remoteMissing(text) {
			return "", &missingSourceError{source: source, err: cloneErr}
		}
		return "", cloneErr
	}
	return dest, nil
}

func remoteMissing(text string) bool {
	lower := strings.ToLower(text)
	if lower == "" {
		return false
	}
	for _, phrase := range []string{
		"repository not found",
		"could not be found",
		"does not exist",
		"does not appear to be a git repository",
		"could not resolve host",
		"name or service not known",
		"no such host",
		"no address associated",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func classifySync(root string, plugins []Plugin, errs []error) (active []Plugin, retain, warnings, failed []string) {
	for i, plugin := range plugins {
		err := errs[i]
		if err == nil {
			active = append(active, plugin)
			continue
		}
		if errors.Is(err, errSourceMissing) {
			warnings = append(warnings, sourceWarning(plugin))
			if destManifestAvailable(root, plugin) {
				active = append(active, plugin)
			} else {
				retain = append(retain, retainKeys(plugin)...)
			}
			continue
		}
		failed = append(failed, err.Error())
	}
	return active, retain, warnings, failed
}

func sourceWarning(plugin Plugin) string {
	return emsg(w_go.EmojiWarning, fmt.Sprintf("Warning: source %q for %s is not accessible. The plugin was not copied.", strings.TrimSpace(plugin.Source), pluginLabel(plugin)))
}

func writeSourceWarnings(out io.Writer, warnings []string) {
	if len(warnings) == 0 {
		return
	}
	fmt.Fprintln(out)
	for _, warning := range warnings {
		fmt.Fprintln(out, warning)
	}
}

func destManifestAvailable(root string, plugin Plugin) bool {
	rel := cleanRel(plugin.Path)
	if rel == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel), "plugin.json"))
	return err == nil && info.Mode().IsRegular()
}

func retainKeys(plugin Plugin) []string {
	var keys []string
	if name := strings.TrimSpace(plugin.Name); name != "" {
		keys = append(keys, name)
	}
	if base := pathBase(cleanRel(plugin.Path)); base != "" {
		keys = append(keys, base)
	}
	return keys
}

func pathBase(rel string) string {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return ""
	}
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[i+1:]
	}
	return rel
}
