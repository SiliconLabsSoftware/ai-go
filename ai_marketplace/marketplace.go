// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_marketplace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

// syncMarketplaces fully rewrites each catalog listed in ai-package.json from
// the shared envelope fields and the given plugins' plugin.json files.
// Existing marketplace files are overwritten; sync does not require them to
// parse. Copies must already have succeeded for plugins included here.
func syncMarketplaces(file File, plugins []Plugin, out io.Writer) error {
	if len(file.Marketplaces) == 0 {
		return nil
	}
	manifests, err := loadPluginManifests(file.Root, plugins)
	if err != nil {
		return err
	}
	if err := resolveCursorLogos(file, manifests); err != nil {
		return err
	}
	pending := make([]marketplaceWrite, 0, len(file.Marketplaces))
	for _, market := range file.Marketplaces {
		write, changed, err := prepareMarketplace(file, market, manifests, false)
		if err != nil {
			return err
		}
		if changed {
			pending = append(pending, write)
		}
	}
	for _, write := range pending {
		if err := os.MkdirAll(filepath.Dir(write.path), 0o755); err != nil {
			return fmt.Errorf("sync marketplace %s: %w", write.agent, err)
		}
		if err := os.WriteFile(write.path, write.data, write.mode); err != nil {
			return fmt.Errorf("sync marketplace %s: %w", write.agent, err)
		}
		for _, line := range write.lines {
			fmt.Fprintln(out, line)
		}
	}
	return nil
}

// marketplaceDrift lists catalog edits SyncAll would write.
func marketplaceDrift(file File, manifests []pluginManifest) ([]string, error) {
	if err := resolveCursorLogos(file, manifests); err != nil {
		return nil, err
	}
	var lines []string
	for _, market := range file.Marketplaces {
		write, changed, err := prepareMarketplace(file, market, manifests, true)
		if err != nil {
			return nil, err
		}
		if changed {
			lines = append(lines, write.lines...)
		}
	}
	return lines, nil
}

type marketplaceWrite struct {
	path  string
	data  []byte
	mode  os.FileMode
	agent string
	lines []string
}

type pluginManifest struct {
	label       string
	name        string
	packageName string
	description string
	version     string
	author      json.RawMessage
	keywords    []string
	icon        string
	logo        string
	relPath     string
	dirName     string
}

func loadPluginManifests(root string, plugins []Plugin) ([]pluginManifest, error) {
	manifests := make([]pluginManifest, 0, len(plugins))
	seen := make(map[string]struct{}, len(plugins))
	for _, plugin := range plugins {
		manifest, err := loadPluginManifest(root, plugin)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[manifest.name]; ok {
			return nil, fmt.Errorf("sync marketplace: more than one plugin is named %q", manifest.name)
		}
		seen[manifest.name] = struct{}{}
		manifests = append(manifests, manifest)
	}
	return manifests, nil
}

func loadPluginManifest(root string, plugin Plugin) (pluginManifest, error) {
	rel := cleanRel(plugin.Path)
	if rel == "" {
		return pluginManifest{}, fmt.Errorf("sync %s: plugin path is empty", pluginLabel(plugin))
	}
	return readPluginManifest(plugin, rel, filepath.Join(root, filepath.FromSlash(rel)))
}

func readPluginManifest(plugin Plugin, rel, dir string) (pluginManifest, error) {
	label := pluginLabel(plugin)
	if rel == "" {
		return pluginManifest{}, fmt.Errorf("sync %s: plugin path is empty", label)
	}
	manifestPath := filepath.Join(dir, "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return pluginManifest{}, fmt.Errorf("sync %s: %w", label, err)
	}
	var doc struct {
		Name        string          `json:"name"`
		Version     string          `json:"version"`
		Description string          `json:"description"`
		Author      json.RawMessage `json:"author"`
		Keywords    []string        `json:"keywords"`
		Icon        string          `json:"icon"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return pluginManifest{}, errParsingFile(manifestPath)
	}
	name := strings.TrimSpace(doc.Name)
	if name == "" {
		name = strings.TrimSpace(plugin.Name)
	}
	if name == "" {
		name = path.Base(rel)
	}
	return pluginManifest{
		label:       label,
		name:        name,
		packageName: strings.TrimSpace(plugin.Name),
		description: doc.Description,
		version:     doc.Version,
		author:      bytes.TrimSpace(doc.Author),
		keywords:    doc.Keywords,
		icon:        strings.TrimSpace(doc.Icon),
		relPath:     rel,
		dirName:     path.Base(rel),
	}, nil
}

func prepareMarketplace(file File, market Marketplace, manifests []pluginManifest, would bool) (marketplaceWrite, bool, error) {
	agent := strings.ToLower(strings.TrimSpace(market.Agent))
	if !knownAgent(agent) {
		return marketplaceWrite{}, false, fmt.Errorf("sync marketplace: unknown agent %q", market.Agent)
	}
	catalogPath, err := resolveMarketplacePath(file.Root, market.Metadata)
	if err != nil {
		return marketplaceWrite{}, false, fmt.Errorf("sync marketplace %s: %w", agent, err)
	}
	next, err := buildCatalogDocument(file, agent, manifests)
	if err != nil {
		return marketplaceWrite{}, false, fmt.Errorf("sync marketplace %s: %w", agent, err)
	}
	if !json.Valid(next) {
		return marketplaceWrite{}, false, fmt.Errorf("sync marketplace %s: catalog rewrite is not valid json", agent)
	}
	existing, readErr := os.ReadFile(catalogPath)
	if readErr == nil {
		same, err := sameJSON(existing, next)
		if err != nil {
			// Unreadable JSON still counts as drift; fall through to rewrite.
			same = false
		}
		if same {
			return marketplaceWrite{}, false, nil
		}
	} else if !os.IsNotExist(readErr) {
		// Permission or other read errors: still overwrite when writing.
		existing = nil
	}
	edit := diffMarketplaceCatalog(existing, manifests, agent)
	mode := os.FileMode(0o644)
	if info, err := os.Stat(catalogPath); err == nil {
		if perm := info.Mode().Perm(); perm != 0 {
			mode = perm
		}
	}
	lines := edit.lines(agent)
	if would {
		lines = edit.wouldLines(agent)
	}
	return marketplaceWrite{
		path:  catalogPath,
		data:  next,
		mode:  mode,
		agent: agent,
		lines: lines,
	}, true, nil
}

// buildCatalogDocument renders one marketplace.json from the shared envelope
// and agent-specific plugin entries.
func buildCatalogDocument(file File, agent string, manifests []pluginManifest) ([]byte, error) {
	entries := make([]json.RawMessage, 0, len(manifests))
	for _, manifest := range manifests {
		raw, err := newEntry(agent, manifest, 4)
		if err != nil {
			return nil, err
		}
		entries = append(entries, raw)
	}
	var obj jsonObj
	if name := strings.TrimSpace(file.Name); name != "" {
		if err := obj.setString("name", name); err != nil {
			return nil, err
		}
	}
	if desc := strings.TrimSpace(file.Description); desc != "" {
		if err := obj.setString("description", desc); err != nil {
			return nil, err
		}
	}
	if owner := strings.TrimSpace(file.Owner.Name); owner != "" || strings.TrimSpace(file.Owner.URL) != "" {
		raw, err := marshalNoHTML(file.Owner)
		if err != nil {
			return nil, err
		}
		obj.set("owner", raw)
	}
	displayName := strings.TrimSpace(file.DisplayName)
	if displayName == "" {
		displayName = strings.TrimSpace(file.Name)
	}
	if displayName != "" {
		raw, err := marshalNoHTML(struct {
			DisplayName string `json:"displayName"`
		}{DisplayName: displayName})
		if err != nil {
			return nil, err
		}
		obj.set("interface", raw)
	}
	var meta jsonObj
	if desc := strings.TrimSpace(file.Description); desc != "" {
		if err := meta.setString("description", desc); err != nil {
			return nil, err
		}
	}
	if ver := strings.TrimSpace(file.Version); ver != "" {
		if err := meta.setString("version", ver); err != nil {
			return nil, err
		}
	}
	if pluginRoot := cleanRel(file.PluginRoot); pluginRoot != "" {
		if err := meta.setString("pluginRoot", pluginRoot); err != nil {
			return nil, err
		}
	}
	if len(meta.fields) > 0 {
		meta.order([]string{"description", "version", "pluginRoot"})
		obj.set("metadata", meta.pretty(2))
	}
	obj.set("plugins", renderPluginArray(entries, 4))
	obj.order([]string{"name", "description", "owner", "interface", "metadata", "plugins"})
	out := obj.pretty(0)
	out = append(out, '\n')
	return out, nil
}

// diffMarketplaceCatalog describes plugin add/update/remove for sync messages.
// When existing is nil or not parseable, every manifest counts as added.
func diffMarketplaceCatalog(existing []byte, manifests []pluginManifest, agent string) catalogEdit {
	var edit catalogEdit
	oldByName, ok := catalogPluginsByName(existing)
	if !ok {
		for _, manifest := range manifests {
			edit.added = append(edit.added, manifest.name)
		}
		return edit
	}
	used := make(map[string]bool, len(manifests))
	for _, manifest := range manifests {
		used[manifest.name] = true
		old, found := oldByName[manifest.name]
		if !found {
			edit.added = append(edit.added, manifest.name)
			continue
		}
		next, err := newEntry(agent, manifest, 4)
		if err != nil {
			edit.updated = append(edit.updated, manifest.name)
			continue
		}
		same, err := sameJSON(old, next)
		if err != nil || !same {
			edit.updated = append(edit.updated, manifest.name)
		}
	}
	for name := range oldByName {
		if !used[name] {
			edit.removed = append(edit.removed, name)
		}
	}
	return edit
}

func catalogPluginsByName(existing []byte) (map[string]json.RawMessage, bool) {
	if len(bytes.TrimSpace(existing)) == 0 || !json.Valid(existing) {
		return nil, false
	}
	var doc struct {
		Plugins []json.RawMessage `json:"plugins"`
	}
	if err := json.Unmarshal(existing, &doc); err != nil {
		return nil, false
	}
	out := make(map[string]json.RawMessage, len(doc.Plugins))
	for _, entry := range doc.Plugins {
		name := entryName(entry)
		if name == "(unnamed)" {
			continue
		}
		out[name] = entry
	}
	return out, true
}

func knownAgent(agent string) bool {
	switch agent {
	case "claude", "copilot", "codex", "cursor":
		return true
	default:
		return false
	}
}

func resolveMarketplacePath(root, metadata string) (string, error) {
	metadata = strings.TrimSpace(metadata)
	if metadata == "" {
		return "", fmt.Errorf("metadata path is empty")
	}
	if filepath.IsAbs(metadata) {
		return metadata, nil
	}
	return filepath.Join(root, filepath.FromSlash(metadata)), nil
}

// errParsingFile reports a JSON parse failure with the absolute file path.
func errParsingFile(path string) error {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return fmt.Errorf("Encountered error while parsing file %s", path)
}

type catalogEdit struct {
	added   []string
	updated []string
	removed []string
}

func (e catalogEdit) empty() bool {
	return len(e.added) == 0 && len(e.updated) == 0 && len(e.removed) == 0
}

func (e catalogEdit) lines(agent string) []string {
	lines := make([]string, 0, len(e.removed)+len(e.updated)+len(e.added))
	for _, name := range e.removed {
		lines = append(lines, emsg(w_go.EmojiFail, fmt.Sprintf("sync: marketplace %s: removed %s", agent, name)))
	}
	for _, name := range e.updated {
		lines = append(lines, emsg(w_go.EmojiWrench, fmt.Sprintf("sync: marketplace %s: updated %s", agent, name)))
	}
	for _, name := range e.added {
		lines = append(lines, emsg(w_go.EmojiCheck, fmt.Sprintf("sync: marketplace %s: added %s", agent, name)))
	}
	return lines
}

func (e catalogEdit) wouldLines(agent string) []string {
	lines := make([]string, 0, len(e.removed)+len(e.updated)+len(e.added))
	for _, name := range e.removed {
		lines = append(lines, fmt.Sprintf("sync: marketplace %s: would remove %s", agent, name))
	}
	for _, name := range e.updated {
		lines = append(lines, fmt.Sprintf("sync: marketplace %s: would update %s", agent, name))
	}
	for _, name := range e.added {
		lines = append(lines, fmt.Sprintf("sync: marketplace %s: would add %s", agent, name))
	}
	return lines
}

func entryName(entry json.RawMessage) string {
	var probe struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(entry, &probe) != nil || strings.TrimSpace(probe.Name) == "" {
		return "(unnamed)"
	}
	return probe.Name
}

func newEntry(agent string, manifest pluginManifest, elemIndent int) (json.RawMessage, error) {
	var obj jsonObj
	if err := applyManifest(&obj, agent, manifest); err != nil {
		return nil, err
	}
	obj.order(canonicalKeys(agent))
	return obj.pretty(elemIndent), nil
}

func canonicalKeys(agent string) []string {
	switch agent {
	case "codex":
		return []string{"name", "description", "version", "author", "keywords", "source", "policy", "category"}
	case "cursor":
		return []string{"name", "source", "description", "version", "author", "keywords", "logo"}
	default:
		return []string{"name", "source", "description", "version", "author", "keywords"}
	}
}

func applyManifest(obj *jsonObj, agent string, manifest pluginManifest) error {
	if err := obj.setString("name", manifest.name); err != nil {
		return err
	}
	source, err := sourceValue(agent, manifest)
	if err != nil {
		return err
	}
	obj.set("source", source)
	if strings.TrimSpace(manifest.description) != "" {
		if err := obj.setString("description", manifest.description); err != nil {
			return err
		}
	} else {
		obj.delete("description")
	}
	if strings.TrimSpace(manifest.version) != "" {
		if err := obj.setString("version", manifest.version); err != nil {
			return err
		}
	} else {
		obj.delete("version")
	}
	if presentRaw(manifest.author) {
		obj.set("author", manifest.author)
	} else {
		obj.delete("author")
	}
	if len(manifest.keywords) > 0 {
		raw, err := marshalNoHTML(manifest.keywords)
		if err != nil {
			return err
		}
		obj.set("keywords", raw)
	} else {
		obj.delete("keywords")
	}
	if err := applyCursorLogo(obj, agent, manifest); err != nil {
		return err
	}
	if agent != "codex" {
		return nil
	}
	if !obj.has("policy") {
		policy, err := marshalNoHTML(struct {
			Installation   string `json:"installation"`
			Authentication string `json:"authentication"`
		}{Installation: "AVAILABLE", Authentication: "ON_INSTALL"})
		if err != nil {
			return err
		}
		obj.set("policy", policy)
	}
	if !obj.has("category") {
		category, err := marshalNoHTML("Developer Tools")
		if err != nil {
			return err
		}
		obj.set("category", category)
	}
	return nil
}

// resolveCursorLogos fills manifest.logo with the Cursor catalog path.
// plugin.json "icon" is a path inside the plugin. The catalog logo is that
// same file relative to ai-package.json pluginRoot (for example
// alpha/assets/logo.png when pluginRoot is "plugins"), not relative to the
// repository root. An empty pluginRoot means paths are relative to the repo root.
func resolveCursorLogos(file File, manifests []pluginManifest) error {
	if !cursorListed(file.Marketplaces) {
		return nil
	}
	pluginRoot := cleanRel(file.PluginRoot)
	for i := range manifests {
		logo, err := cursorLogoPath(file.Root, pluginRoot, manifests[i])
		if err != nil {
			return err
		}
		manifests[i].logo = logo
	}
	return nil
}

func cursorListed(markets []Marketplace) bool {
	for _, market := range markets {
		if strings.EqualFold(strings.TrimSpace(market.Agent), "cursor") {
			return true
		}
	}
	return false
}

func cursorLogoPath(root, pluginRoot string, manifest pluginManifest) (string, error) {
	icon := strings.TrimSpace(manifest.icon)
	if icon == "" || strings.Contains(icon, "://") {
		return icon, nil
	}
	icon = filepath.ToSlash(icon)
	for strings.HasPrefix(icon, "./") {
		icon = strings.TrimPrefix(icon, "./")
	}
	if icon == "" || path.IsAbs(icon) {
		return icon, nil
	}
	clean := path.Clean(icon)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasSuffix(clean, "/") {
		return "", fmt.Errorf("sync %s: icon %s is not a file in the plugin", manifest.label, manifest.icon)
	}
	abs, err := resolveCursorIconFile(root, manifest.relPath, clean)
	if err != nil {
		return "", fmt.Errorf("sync %s: icon %s: %w", manifest.label, clean, err)
	}
	base := root
	if pluginRoot != "" {
		base = filepath.Join(root, filepath.FromSlash(pluginRoot))
	}
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return "", fmt.Errorf("sync %s: icon %s: %w", manifest.label, clean, err)
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("sync %s: icon %s is outside pluginRoot %q", manifest.label, clean, pluginRoot)
	}
	return rel, nil
}

// resolveCursorIconFile finds the icon on disk. Prefer the path under the
// plugin directory; fall back to the same relative path at the repository root.
func resolveCursorIconFile(root, pluginRel, icon string) (string, error) {
	candidates := []string{
		filepath.Join(root, filepath.FromSlash(path.Join(pluginRel, icon))),
		filepath.Join(root, filepath.FromSlash(icon)),
	}
	var last error
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil {
			last = err
			continue
		}
		if !info.Mode().IsRegular() {
			last = fmt.Errorf("is not a file")
			continue
		}
		return candidate, nil
	}
	if last == nil {
		last = fmt.Errorf("does not exist")
	}
	return "", last
}

// ValidateCursorMarketplaceLogos checks each Cursor marketplace catalog listed
// in ai-package.json. A non-URL logo must name a regular file relative to
// ai-package.json pluginRoot (or the repository root when pluginRoot is empty).
func ValidateCursorMarketplaceLogos(file File) error {
	for _, market := range file.Marketplaces {
		if !strings.EqualFold(strings.TrimSpace(market.Agent), "cursor") {
			continue
		}
		if err := validateCursorMarketplaceLogos(file, market); err != nil {
			return err
		}
	}
	return nil
}

func validateCursorMarketplaceLogos(file File, market Marketplace) error {
	catalogPath, err := resolveMarketplacePath(file.Root, market.Metadata)
	if err != nil {
		return fmt.Errorf("validate marketplace cursor: %w", err)
	}
	data, err := os.ReadFile(catalogPath)
	if err != nil {
		return fmt.Errorf("validate marketplace cursor: %w", err)
	}
	var doc struct {
		Plugins []struct {
			Name string `json:"name"`
			Logo string `json:"logo"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return errParsingFile(catalogPath)
	}
	pluginRoot := cleanRel(file.PluginRoot)
	label := cleanRel(market.Metadata)
	if label == "" {
		label = catalogPath
	}
	base := file.Root
	if pluginRoot != "" {
		base = filepath.Join(file.Root, filepath.FromSlash(pluginRoot))
	}
	for _, plugin := range doc.Plugins {
		logo := strings.TrimSpace(plugin.Logo)
		if logo == "" || strings.Contains(logo, "://") {
			continue
		}
		logo = filepath.ToSlash(logo)
		for strings.HasPrefix(logo, "./") {
			logo = strings.TrimPrefix(logo, "./")
		}
		clean := path.Clean(logo)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.HasSuffix(clean, "/") {
			name := strings.TrimSpace(plugin.Name)
			if name == "" {
				name = "(unnamed)"
			}
			return fmt.Errorf("validate %s: plugin %s logo %q is not a path under pluginRoot", label, name, plugin.Logo)
		}
		abs := filepath.Join(base, filepath.FromSlash(clean))
		info, err := os.Stat(abs)
		if err != nil || !info.Mode().IsRegular() {
			name := strings.TrimSpace(plugin.Name)
			if name == "" {
				name = "(unnamed)"
			}
			return fmt.Errorf("validate %s: plugin %s logo %q does not exist", label, name, plugin.Logo)
		}
	}
	return nil
}

// applyCursorLogo copies the resolved icon path to the Cursor catalog "logo".
// Claude Code, Copilot, and Codex marketplace entries have no icon field.
func applyCursorLogo(obj *jsonObj, agent string, manifest pluginManifest) error {
	if agent != "cursor" {
		return nil
	}
	if manifest.logo == "" {
		obj.delete("logo")
		return nil
	}
	return obj.setString("logo", manifest.logo)
}

// sourceValue is the catalog source for one agent.
// cursor uses the plugin directory name. copilot uses the repository-root
// path. claude prefixes that path with "./". codex uses a local source object.
func sourceValue(agent string, manifest pluginManifest) (json.RawMessage, error) {
	switch agent {
	case "cursor":
		return marshalNoHTML(manifest.dirName)
	case "copilot":
		return marshalNoHTML(manifest.relPath)
	case "claude":
		return marshalNoHTML("./" + manifest.relPath)
	case "codex":
		return marshalNoHTML(struct {
			Source string `json:"source"`
			Path   string `json:"path"`
		}{Source: "local", Path: "./" + manifest.relPath})
	default:
		return nil, fmt.Errorf("unknown agent %q", agent)
	}
}

func cleanRel(p string) string {
	p = strings.TrimSpace(p)
	p = filepath.ToSlash(p)
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return p
}

func renderPluginArray(entries []json.RawMessage, elemIndent int) []byte {
	if len(entries) == 0 {
		return []byte("[]")
	}
	closeIndent := elemIndent - 2
	if closeIndent < 0 {
		closeIndent = 0
	}
	pad := bytes.Repeat([]byte{' '}, elemIndent)
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, entry := range entries {
		b.Write(pad)
		b.Write(bytes.TrimSpace(entry))
		if i < len(entries)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.Write(bytes.Repeat([]byte{' '}, closeIndent))
	b.WriteByte(']')
	return b.Bytes()
}

type jsonField struct {
	key string
	raw json.RawMessage
}

type jsonObj struct {
	fields []jsonField
}

func parseObject(raw []byte) (jsonObj, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return jsonObj{}, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return jsonObj{}, fmt.Errorf("plugin entry is not an object")
	}
	var obj jsonObj
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return jsonObj{}, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return jsonObj{}, fmt.Errorf("plugin entry key is not a string")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return jsonObj{}, err
		}
		obj.set(key, value)
	}
	return obj, nil
}

func (o *jsonObj) has(key string) bool {
	for _, field := range o.fields {
		if field.key == key {
			return true
		}
	}
	return false
}

func (o *jsonObj) set(key string, raw []byte) {
	raw = bytes.TrimSpace(raw)
	copied := append(json.RawMessage(nil), raw...)
	for i := range o.fields {
		if o.fields[i].key == key {
			o.fields[i].raw = copied
			return
		}
	}
	o.fields = append(o.fields, jsonField{key: key, raw: copied})
}

func (o *jsonObj) setString(key, value string) error {
	raw, err := marshalNoHTML(value)
	if err != nil {
		return err
	}
	o.set(key, raw)
	return nil
}

func (o *jsonObj) delete(key string) {
	next := make([]jsonField, 0, len(o.fields))
	for _, field := range o.fields {
		if field.key != key {
			next = append(next, field)
		}
	}
	o.fields = next
}

func (o *jsonObj) order(keys []string) {
	used := make(map[string]bool, len(keys))
	next := make([]jsonField, 0, len(o.fields))
	for _, key := range keys {
		for _, field := range o.fields {
			if field.key == key {
				next = append(next, field)
				used[key] = true
				break
			}
		}
	}
	for _, field := range o.fields {
		if !used[field.key] {
			next = append(next, field)
		}
	}
	o.fields = next
}

func (o jsonObj) compact() []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, field := range o.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := marshalNoHTML(field.key)
		if err != nil {
			return nil
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(bytes.TrimSpace(field.raw))
	}
	b.WriteByte('}')
	return b.Bytes()
}

func (o jsonObj) pretty(keyIndent int) []byte {
	if len(o.fields) == 0 {
		return []byte("{}")
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	fieldPad := bytes.Repeat([]byte{' '}, keyIndent+2)
	for i, field := range o.fields {
		b.Write(fieldPad)
		key, err := marshalNoHTML(field.key)
		if err != nil {
			return bytes.TrimSpace(field.raw)
		}
		b.Write(key)
		b.WriteString(": ")
		b.Write(prettyValue(field.raw, keyIndent+2))
		if i < len(o.fields)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.Write(bytes.Repeat([]byte{' '}, keyIndent))
	b.WriteByte('}')
	return b.Bytes()
}

func prettyValue(raw []byte, keyIndent int) []byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return []byte("null")
	}
	switch raw[0] {
	case '{':
		obj, err := parseObject(raw)
		if err != nil {
			return raw
		}
		return obj.pretty(keyIndent)
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return raw
		}
		if len(items) == 0 {
			return []byte("[]")
		}
		var b bytes.Buffer
		b.WriteString("[\n")
		fieldPad := bytes.Repeat([]byte{' '}, keyIndent+2)
		for i, item := range items {
			b.Write(fieldPad)
			b.Write(bytes.TrimSpace(item))
			if i < len(items)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.Write(bytes.Repeat([]byte{' '}, keyIndent))
		b.WriteByte(']')
		return b.Bytes()
	default:
		return raw
	}
}

func sameJSON(a, b []byte) (bool, error) {
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, &right); err != nil {
		return false, err
	}
	leftRaw, err := json.Marshal(left)
	if err != nil {
		return false, err
	}
	rightRaw, err := json.Marshal(right)
	if err != nil {
		return false, err
	}
	return bytes.Equal(leftRaw, rightRaw), nil
}

func presentRaw(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
}

func marshalNoHTML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}
