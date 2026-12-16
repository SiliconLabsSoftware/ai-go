// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_marketplace

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ---- from sync_test.go ----
func TestSyncHereAndCopy(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(root, "external")
	skillDir := filepath.Join(external, "skills", "demo-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"copied"}`
	if err := os.WriteFile(filepath.Join(external, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "README.md"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := `{
  "plugins": [
    {"path": "plugins/local", "name": "local-plugin", "alias": ["loc"], "source": "here"},
    {"path": "plugins/copied", "name": "copied-plugin", "alias": ["cp"], "source": "external"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := SyncPlugin(file, "loc", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Plugin root source is local; no remote sync required.") {
		t.Fatalf("output=%s", out.String())
	}

	out.Reset()
	if err := SyncPlugin(file, "cp", &out); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(root, "plugins", "copied", "skills", "demo-skill", "SKILL.md")
	if _, err := os.Stat(copied); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "plugins", "copied", "README.md")); !os.IsNotExist(err) {
		t.Fatalf("README copied, err=%v", err)
	}

	out.Reset()
	err = SyncPlugin(file, "missing", &out)
	if err == nil || !strings.Contains(err.Error(), "no plugin matches") {
		t.Fatalf("err=%v", err)
	}
}

func TestSyncAllRunsEveryPlugin(t *testing.T) {
	root := t.TempDir()
	doc := `{
  "plugins": [
    {"path": "plugins/a", "name": "a", "source": "here"},
    {"path": "plugins/b", "name": "b", "source": "here"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "Plugin root source is local; no remote sync required.") != 2 {
		t.Fatalf("output=%s", out.String())
	}
}

func TestSyncTestCleanAndDirtyCopy(t *testing.T) {
	root := t.TempDir()
	writeSyncPlugin(t, filepath.Join(root, "external"), "copied", "# skill\n")
	writeSyncPlugin(t, filepath.Join(root, "plugins", "copied"), "copied", "# skill\n")
	doc := `{
  "plugins": [
    {"path": "plugins/local", "name": "local-plugin", "source": "here"},
    {"path": "plugins/copied", "name": "copied-plugin", "source": "external"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := SyncTest(file, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "✅ Everything is synchronized.\n" {
		t.Fatalf("output=%q", out.String())
	}

	if err := os.WriteFile(filepath.Join(root, "external", "skills", "demo", "SKILL.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := readBytes(t, filepath.Join(root, "plugins", "copied", "skills", "demo", "SKILL.md"))
	out.Reset()
	err = SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("err=%v", err)
	}
	if !strings.Contains(out.String(), "sync: repository is not synchronized") {
		t.Fatalf("output=%s", out.String())
	}
	if !strings.Contains(out.String(), "sync: plugins/copied would change") {
		t.Fatalf("output=%s", out.String())
	}
	if !bytes.Equal(before, readBytes(t, filepath.Join(root, "plugins", "copied", "skills", "demo", "SKILL.md"))) {
		t.Fatal("sync --test wrote the destination")
	}
}

func TestSyncTestMissingDestinationDoesNotCreateIt(t *testing.T) {
	root := t.TempDir()
	writeSyncPlugin(t, filepath.Join(root, "external"), "copied", "# skill\n")
	doc := `{
  "plugins": [
    {"path": "plugins/copied", "name": "copied-plugin", "source": "external"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if _, statErr := os.Stat(filepath.Join(root, "plugins", "copied")); !os.IsNotExist(statErr) {
		t.Fatalf("destination created, err=%v", statErr)
	}
}

func TestSyncMissingSourceWarnsWithoutFailing(t *testing.T) {
	root := t.TempDir()
	doc := `{
  "plugins": [
    {"path": "plugins/local", "name": "local-plugin", "source": "here"},
    {"path": "plugins/copied", "name": "copied-plugin", "source": "missing-directory"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	text := out.String()
	if !strings.Contains(text, "Plugin root source is local; no remote sync required.") {
		t.Fatalf("output=%s", text)
	}
	warning := "⚠️ Warning: source \"missing-directory\" for copied-plugin is not accessible. The plugin was not copied."
	if !strings.HasSuffix(text, warning+"\n") {
		t.Fatalf("output=%q", text)
	}
	if _, statErr := os.Stat(filepath.Join(root, "plugins", "copied")); !os.IsNotExist(statErr) {
		t.Fatalf("missing source created a copy, err=%v", statErr)
	}

	out.Reset()
	if err := SyncPlugin(file, "copied-plugin", &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if out.String() != "\n"+warning+"\n" {
		t.Fatalf("output=%q", out.String())
	}

	out.Reset()
	if err := SyncTest(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if strings.Contains(out.String(), "Everything is synchronized.") {
		t.Fatalf("output=%s", out.String())
	}
	if !strings.Contains(out.String(), warning) {
		t.Fatalf("output=%s", out.String())
	}

	if err := os.WriteFile(filepath.Join(root, "not-a-directory"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	file.Plugins[1].Source = "not-a-directory"
	out.Reset()
	err = SyncPlugin(file, "copied-plugin", &out)
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
}

func TestSyncMissingURLWarnsWithoutFailing(t *testing.T) {
	root := t.TempDir()
	source := "file://" + filepath.Join(root, "no-such-repo")
	doc := `{
  "plugins": [
    {"path": "plugins/copied", "name": "copied-plugin", "source": "` + source + `"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if !strings.Contains(out.String(), "⚠️ Warning: source \""+source+"\" for copied-plugin is not accessible.") {
		t.Fatalf("output=%s", out.String())
	}
	if _, statErr := os.Stat(filepath.Join(root, "plugins", "copied")); !os.IsNotExist(statErr) {
		t.Fatalf("missing url created a copy, err=%v", statErr)
	}
}

func TestSyncMissingSourceKeepsExistingCopy(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	file.Plugins[1].Source = "no-such-directory"
	before := readBytes(t, filepath.Join(file.Root, "plugins", "beta", "plugin.json"))
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if !strings.Contains(out.String(), "⚠️ Warning: source \"no-such-directory\" for beta is not accessible.") {
		t.Fatalf("output=%s", out.String())
	}
	if !bytes.Equal(before, readBytes(t, filepath.Join(file.Root, "plugins", "beta", "plugin.json"))) {
		t.Fatal("missing source rewrote the existing copy")
	}
	cursor := readCatalog(t, catalogs["cursor"])
	names := pluginNames(cursor)
	if strings.Join(names, ",") != "alpha,beta" {
		t.Fatalf("cursor plugins=%v output=%s", names, out.String())
	}
}

func writeSyncPlugin(t *testing.T, dir, name, skill string) {
	t.Helper()
	skillDir := filepath.Join(dir, "skills", "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "{\n  \"name\": \"" + name + "\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skill), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// makeBranchedRemote creates a local git repo whose default branch has the
// skill text "main" and whose "feature" branch has the skill text "feature".
// It returns a file:// URL that git can clone.
func makeBranchedRemote(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	writeSyncPlugin(t, dir, "remote-plugin", "main")
	runGit(t, dir, "init")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "main")
	runGit(t, dir, "checkout", "-b", "feature")
	writeSyncPlugin(t, dir, "remote-plugin", "feature")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "feature")
	runGit(t, dir, "checkout", "-")

	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

func writeBranchPackage(t *testing.T, root, source string) File {
	t.Helper()
	doc := `{
  "plugins": [
    {"path": "plugins/remote", "name": "remote-plugin", "alias": ["rem"], "source": "` + source + `"}
  ]
}`
	pkg := filepath.Join(root, "ai-package.json")
	if err := os.WriteFile(pkg, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(pkg)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func readSyncedSkill(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "plugins", "remote", "skills", "demo", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSyncPluginUsesDefaultBranchWithoutOption(t *testing.T) {
	url := makeBranchedRemote(t)
	root := t.TempDir()
	file := writeBranchPackage(t, root, url)

	var out bytes.Buffer
	if err := SyncPlugin(file, "rem", &out); err != nil {
		t.Fatalf("sync: %v\n%s", err, out.String())
	}
	if got := readSyncedSkill(t, root); got != "main" {
		t.Fatalf("skill=%q, want default branch content %q", got, "main")
	}
}

func TestSyncPluginUsesBranchOption(t *testing.T) {
	url := makeBranchedRemote(t)
	root := t.TempDir()
	file := writeBranchPackage(t, root, url)

	var out bytes.Buffer
	if err := SyncPlugin(file, "rem", &out, SyncOptions{Branch: "feature"}); err != nil {
		t.Fatalf("sync: %v\n%s", err, out.String())
	}
	if got := readSyncedSkill(t, root); got != "feature" {
		t.Fatalf("skill=%q, want feature branch content %q", got, "feature")
	}
}

func TestSyncAllAndTestHonorBranchOption(t *testing.T) {
	url := makeBranchedRemote(t)
	root := t.TempDir()
	file := writeBranchPackage(t, root, url)

	var out bytes.Buffer
	if err := SyncAll(file, &out, SyncOptions{Branch: "feature"}); err != nil {
		t.Fatalf("sync all: %v\n%s", err, out.String())
	}
	if got := readSyncedSkill(t, root); got != "feature" {
		t.Fatalf("after SyncAll skill=%q, want %q", got, "feature")
	}

	out.Reset()
	if err := SyncTest(file, &out, SyncOptions{Branch: "feature"}); err != nil {
		t.Fatalf("sync test with feature: %v\n%s", err, out.String())
	}

	out.Reset()
	if err := SyncTest(file, &out); err == nil {
		t.Fatalf("sync test on default branch should report drift from feature copy\n%s", out.String())
	}
}

func TestSyncMissingBranchFails(t *testing.T) {
	url := makeBranchedRemote(t)
	root := t.TempDir()
	file := writeBranchPackage(t, root, url)

	var out bytes.Buffer
	err := SyncPlugin(file, "rem", &out, SyncOptions{Branch: "does-not-exist"})
	if err == nil {
		t.Fatalf("expected error for missing branch\n%s", out.String())
	}
	if !strings.Contains(err.Error(), "does-not-exist") {
		t.Fatalf("error should name the branch: %v", err)
	}
}

func TestSyncRejectsBranchStartingWithDash(t *testing.T) {
	root := t.TempDir()
	file := writeBranchPackage(t, root, "file:///unused")

	var out bytes.Buffer
	if err := SyncPlugin(file, "rem", &out, SyncOptions{Branch: "--upload-pack=evil"}); err == nil {
		t.Fatal("expected invalid branch error")
	}
	if err := SyncAll(file, &out, SyncOptions{Branch: "-x"}); err == nil {
		t.Fatal("expected invalid branch error from SyncAll")
	}
}

func TestResolveUsesExplicitFile(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "ai-package.json")
	if err := os.WriteFile(pkg, []byte(`{"plugins":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	got, err := Resolve(pkg, other)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveFallsBackToFind(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "plugins", "demo")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "ai-package.json")
	if err := os.WriteFile(pkg, []byte(`{"plugins":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve("", nested)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveUsesDirectory(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "ai-package.json")
	if err := os.WriteFile(pkg, []byte(`{"plugins":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveRejectsMissingAndNonFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	if _, err := Resolve(missing, t.TempDir()); err == nil || !strings.Contains(err.Error(), "ai-package.json not found") {
		t.Fatalf("err=%v", err)
	}
	dir := t.TempDir()
	if _, err := Resolve(dir, t.TempDir()); err == nil || !strings.Contains(err.Error(), "ai-package.json not found") {
		t.Fatalf("err=%v", err)
	}
}

// ---- from marketplace_test.go ----
func TestSyncPluginAddsAndRefreshesMarketplaceEntries(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)

	var out bytes.Buffer
	if err := SyncPlugin(file, "alpha", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "sync: marketplace cursor: removed retired") {
		t.Fatalf("single plugin sync must rewrite full catalog: %s", out.String())
	}

	cursor := readCatalog(t, catalogs["cursor"])
	names := pluginNames(cursor)
	if strings.Join(names, ",") != "alpha,beta" {
		t.Fatalf("cursor plugins=%v", names)
	}
	alpha := pluginByName(t, cursor, "alpha")
	if alpha["source"] != "alpha" {
		t.Fatalf("cursor source=%v", alpha["source"])
	}
	if alpha["version"] != "0.0.9" {
		t.Fatalf("cursor version=%v", alpha["version"])
	}
	if alpha["logo"] != "alpha/assets/logo.png" {
		t.Fatalf("cursor logo=%v", alpha["logo"])
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "logo.png")); !os.IsNotExist(err) {
		t.Fatal("sync copied a logo to the repository root")
	}
	if _, ok := cursor.plugins["retired"]; ok {
		t.Fatal("retired entry survived full catalog rewrite")
	}
	if cursor.Metadata["version"] != "0.0.1" || cursor.Name != "slab-ai-sdk" {
		t.Fatalf("catalog envelope=%#v", cursor)
	}
	if cursor.Metadata["pluginRoot"] != "plugins" {
		t.Fatalf("pluginRoot=%v", cursor.Metadata["pluginRoot"])
	}

	copilot := pluginByName(t, readCatalog(t, catalogs["copilot"]), "alpha")
	if copilot["source"] != "plugins/alpha" {
		t.Fatalf("copilot source=%v", copilot["source"])
	}
	if _, ok := copilot["logo"]; ok {
		t.Fatalf("copilot logo=%v", copilot["logo"])
	}
	claude := pluginByName(t, readCatalog(t, catalogs["claude"]), "alpha")
	if claude["source"] != "./plugins/alpha" {
		t.Fatalf("claude source=%v", claude["source"])
	}
	if _, ok := claude["logo"]; ok {
		t.Fatalf("claude logo=%v", claude["logo"])
	}
	codex := pluginByName(t, readCatalog(t, catalogs["codex"]), "alpha")
	if _, ok := codex["logo"]; ok {
		t.Fatalf("codex logo=%v", codex["logo"])
	}
	source, _ := codex["source"].(map[string]any)
	if source["source"] != "local" || source["path"] != "./plugins/alpha" {
		t.Fatalf("codex source=%v", codex["source"])
	}
	policy, _ := codex["policy"].(map[string]any)
	if policy["installation"] != "AVAILABLE" || policy["authentication"] != "ON_INSTALL" {
		t.Fatalf("codex policy=%v", codex["policy"])
	}
	if codex["category"] != "Developer Tools" {
		t.Fatalf("codex category=%v", codex["category"])
	}
	author, _ := codex["author"].(map[string]any)
	if author["name"] != "Silicon Labs" || author["url"] != "https://www.silabs.com" {
		t.Fatalf("author=%v", codex["author"])
	}
}

func TestSyncAllRemovesUnpublishedPlugin(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	for agent, path := range catalogs {
		names := pluginNames(readCatalog(t, path))
		if strings.Join(names, ",") != "alpha,beta" {
			t.Fatalf("%s plugins=%v after first sync; output=%s", agent, names, out.String())
		}
	}

	unpublished := flexibleBool(false)
	file.Plugins[0].Published = &unpublished // alpha
	out.Reset()
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	for agent, path := range catalogs {
		catalog := readCatalog(t, path)
		names := pluginNames(catalog)
		if strings.Join(names, ",") != "beta" {
			t.Fatalf("%s plugins=%v output=%s", agent, names, out.String())
		}
	}
	if !strings.Contains(out.String(), "sync: marketplace cursor: removed alpha") {
		t.Fatalf("output=%s", out.String())
	}
}

func TestPluginPublishedAcceptsStringAndDefaultsTrue(t *testing.T) {
	root := t.TempDir()
	doc := `{
  "plugins": [
    {"path": "plugins/a", "name": "a", "source": "here"},
    {"path": "plugins/b", "name": "b", "source": "here", "published": false},
    {"path": "plugins/c", "name": "c", "source": "here", "published": "true"},
    {"path": "plugins/d", "name": "d", "source": "here", "published": "false"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !file.Plugins[0].IsPublished() || file.Plugins[1].IsPublished() || !file.Plugins[2].IsPublished() || file.Plugins[3].IsPublished() {
		t.Fatalf("published flags=%v %v %v %v", file.Plugins[0].IsPublished(), file.Plugins[1].IsPublished(), file.Plugins[2].IsPublished(), file.Plugins[3].IsPublished())
	}
	names := make([]string, 0)
	for _, plugin := range PublishedPlugins(file) {
		names = append(names, plugin.Name)
	}
	if strings.Join(names, ",") != "a,c" {
		t.Fatalf("published=%v", names)
	}
}

func TestLoadAllowedPrefix(t *testing.T) {
	root := t.TempDir()
	doc := `{
  "allowedPrefix": "slint-",
  "plugins": [
    {"path": "plugins/slint-a", "name": "slint-a", "source": "here"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if file.AllowedPrefix != "slint-" {
		t.Fatalf("AllowedPrefix=%q", file.AllowedPrefix)
	}
}

func TestSyncAllRemovesPluginsDeletedFromPackage(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)

	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	for agent, path := range catalogs {
		catalog := readCatalog(t, path)
		names := pluginNames(catalog)
		if strings.Join(names, ",") != "alpha,beta" {
			t.Fatalf("%s plugins=%v output=%s", agent, names, out.String())
		}
		if catalog.Metadata["version"] != "0.0.1" {
			t.Fatalf("%s metadata changed", agent)
		}
		alpha := pluginByName(t, catalog, "alpha")
		beta := pluginByName(t, catalog, "beta")
		if agent == "cursor" {
			if alpha["logo"] != "alpha/assets/logo.png" {
				t.Fatalf("cursor alpha logo=%v", alpha["logo"])
			}
			if _, ok := beta["logo"]; ok {
				t.Fatalf("cursor beta logo=%v", beta["logo"])
			}
			continue
		}
		if _, ok := alpha["logo"]; ok {
			t.Fatalf("%s alpha logo=%v", agent, alpha["logo"])
		}
		if _, ok := beta["logo"]; ok {
			t.Fatalf("%s beta logo=%v", agent, beta["logo"])
		}
	}
	if !strings.Contains(out.String(), "sync: marketplace cursor: removed retired") {
		t.Fatalf("output=%s", out.String())
	}
	if !strings.Contains(out.String(), "sync: marketplace codex: added beta") {
		t.Fatalf("output=%s", out.String())
	}

	before := readBytes(t, catalogs["cursor"])
	out.Reset()
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	after := readBytes(t, catalogs["cursor"])
	if !bytes.Equal(before, after) {
		t.Fatalf("second sync rewrote the catalog:\n%s", after)
	}
	if strings.Contains(out.String(), "marketplace") {
		t.Fatalf("second sync changed a marketplace: %s", out.String())
	}
}

func TestSyncTestDetectsMarketplaceDriftWithoutWriting(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	before := readBytes(t, catalogs["cursor"])
	var out bytes.Buffer
	err := SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if !strings.Contains(out.String(), "sync: marketplace cursor: would remove retired") {
		t.Fatalf("output=%s", out.String())
	}
	if !strings.Contains(out.String(), "sync: marketplace claude: would add alpha") {
		t.Fatalf("output=%s", out.String())
	}
	if strings.Contains(out.String(), "assets/logo.png would change") {
		t.Fatalf("output=%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "logo.png")); !os.IsNotExist(err) {
		t.Fatal("sync --test wrote a repository asset")
	}
	if strings.Contains(out.String(), "Everything is synchronized.") {
		t.Fatalf("output=%s", out.String())
	}
	if !bytes.Equal(before, readBytes(t, catalogs["cursor"])) {
		t.Fatal("sync --test rewrote a marketplace")
	}

	out.Reset()
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "logo.png")); !os.IsNotExist(err) {
		t.Fatal("sync copied a logo to the repository root")
	}
	out.Reset()
	if err := SyncTest(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if out.String() != "✅ Everything is synchronized.\n" {
		t.Fatalf("output=%q", out.String())
	}
}

func TestSyncPluginRefreshesExistingEntry(t *testing.T) {
	body := `{
  "name": "slab-ai-sdk",
  "plugins": [
    {
      "name": "alpha",
      "source": "alpha",
      "description": "Alpha plugin.",
      "version": "0.0.1",
      "author": {
        "name": "Silicon Labs",
        "url": "https://www.silabs.com"
      },
      "keywords": [
        "alpha",
        "sdk"
      ],
      "logo": "assets/logo.png"
    }
  ],
  "metadata": {
    "version": "0.0.1",
    "pluginRoot": "plugins"
  }
}
`
	file, catalogs := marketplaceFixture(t, body)
	var out bytes.Buffer
	if err := SyncPlugin(file, "al", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "sync: marketplace cursor: updated alpha") {
		t.Fatalf("output=%s", out.String())
	}
	alpha := pluginByName(t, readCatalog(t, catalogs["cursor"]), "alpha")
	if alpha["version"] != "0.0.9" || alpha["logo"] != "alpha/assets/logo.png" {
		t.Fatalf("alpha=%v", alpha)
	}
	if _, ok := readCatalog(t, catalogs["cursor"]).plugins["beta"]; !ok {
		t.Fatal("full catalog rewrite omitted published beta")
	}

	setPluginIcon(t, file.Root, "plugins/alpha", "assets/mark.png")
	out.Reset()
	if err := SyncPlugin(file, "alpha", &out); err != nil {
		t.Fatal(err)
	}
	alpha = pluginByName(t, readCatalog(t, catalogs["cursor"]), "alpha")
	if alpha["logo"] != "alpha/assets/mark.png" {
		t.Fatalf("updated logo=%v", alpha["logo"])
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "mark.png")); !os.IsNotExist(err) {
		t.Fatal("sync copied mark.png to the repository root")
	}

	setPluginIcon(t, file.Root, "plugins/alpha", "  ")
	out.Reset()
	if err := SyncPlugin(file, "alpha", &out); err != nil {
		t.Fatal(err)
	}
	alpha = pluginByName(t, readCatalog(t, catalogs["cursor"]), "alpha")
	if _, ok := alpha["logo"]; ok {
		t.Fatalf("empty icon left logo=%v", alpha["logo"])
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "mark.png")); !os.IsNotExist(err) {
		t.Fatal("clearing the icon copied mark.png to the repository root")
	}
}

func TestCursorLogoRejectsIconOutsidePluginRoot(t *testing.T) {
	file, _ := marketplaceFixture(t, catalogWithRetired)
	if err := os.MkdirAll(filepath.Join(file.Root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(file.Root, "assets", "silabs.png"), []byte("silabs"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Point the plugin icon at a repo-root file that is outside pluginRoot.
	manifest := `{
  "name": "alpha",
  "version": "0.0.9",
  "description": "Alpha plugin.",
  "author": {"name": "Silicon Labs", "url": "https://www.silabs.com"},
  "icon": "assets/silabs.png",
  "keywords": ["alpha", "sdk"]
}
`
	if err := os.WriteFile(filepath.Join(file.Root, "plugins", "alpha", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(file.Root, "plugins", "alpha", "assets")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := SyncPlugin(file, "alpha", &out)
	if err == nil || !strings.Contains(err.Error(), "outside pluginRoot") {
		t.Fatalf("err=%v", err)
	}
}

func TestValidateCursorMarketplaceLogos(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCursorMarketplaceLogos(file); err != nil {
		t.Fatal(err)
	}

	alpha := pluginByName(t, readCatalog(t, catalogs["cursor"]), "alpha")
	logo, _ := alpha["logo"].(string)
	asset := filepath.Join(file.Root, "plugins", filepath.FromSlash(logo))
	if err := os.Remove(asset); err != nil {
		t.Fatal(err)
	}
	err := ValidateCursorMarketplaceLogos(file)
	if err == nil || !strings.Contains(err.Error(), logo) || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("err=%v", err)
	}
}

func TestValidateCursorMarketplaceLogosReportsParsePath(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	cursor := catalogs["cursor"]
	if err := os.WriteFile(cursor, []byte("<html>not json</html>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ValidateCursorMarketplaceLogos(file)
	if err == nil {
		t.Fatal("expected parse error")
	}
	want, absErr := filepath.Abs(cursor)
	if absErr != nil {
		t.Fatal(absErr)
	}
	got := err.Error()
	if !strings.Contains(got, "Encountered error while parsing file "+want) {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(got, "invalid character") {
		t.Fatalf("raw json detail leaked: %v", err)
	}
}

func TestLoadReportsParsePath(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "ai-package.json")
	if err := os.WriteFile(pkg, []byte("<not-json>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(pkg)
	if err == nil {
		t.Fatal("expected parse error")
	}
	want, absErr := filepath.Abs(pkg)
	if absErr != nil {
		t.Fatal(absErr)
	}
	if !strings.Contains(err.Error(), "Encountered error while parsing file "+want) {
		t.Fatalf("err=%v", err)
	}
}

func TestSyncMissingCursorIconLeavesCatalog(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	before := readBytes(t, catalogs["cursor"])
	asset := filepath.Join(file.Root, "plugins", "alpha", "assets", "logo.png")
	if err := os.Remove(asset); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := SyncPlugin(file, "alpha", &out)
	if err == nil || !strings.Contains(err.Error(), "assets/logo.png") {
		t.Fatalf("err=%v", err)
	}
	if !bytes.Equal(before, readBytes(t, catalogs["cursor"])) {
		t.Fatal("failed sync rewrote a marketplace")
	}
	if _, err := os.Stat(filepath.Join(file.Root, "assets", "logo.png")); !os.IsNotExist(err) {
		t.Fatal("missing icon still wrote a repository asset")
	}
}

func TestSyncMarketplaceLeavesFileUntouchedOnFailure(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	before := readBytes(t, catalogs["cursor"])
	file.Plugins = []Plugin{{
		Path:   "plugins/missing",
		Name:   "missing",
		Source: filepath.Join(file.Root, "ai-package.json"),
	}}
	var out bytes.Buffer
	if err := SyncPlugin(file, "missing", &out); err == nil {
		t.Fatal("expected copy failure")
	}
	if !bytes.Equal(before, readBytes(t, catalogs["cursor"])) {
		t.Fatal("failed sync rewrote a marketplace")
	}

	file, catalogs = marketplaceFixture(t, catalogWithRetired)
	before = readBytes(t, catalogs["cursor"])
	file.Marketplaces = []Marketplace{{Agent: "gemini", Metadata: ".cursor-plugin/marketplace.json"}}
	out.Reset()
	err := SyncPlugin(file, "beta", &out)
	if err == nil || !strings.Contains(err.Error(), "unknown agent") {
		t.Fatalf("err=%v", err)
	}
	if !bytes.Equal(before, readBytes(t, catalogs["cursor"])) {
		t.Fatal("unknown agent rewrote the catalog")
	}
}

func TestSyncOverwritesMissingAndCorruptCatalogs(t *testing.T) {
	file, catalogs := marketplaceFixture(t, catalogWithRetired)
	if err := os.Remove(catalogs["cursor"]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalogs["claude"], []byte("<html>broken</html>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := SyncAll(file, &out); err != nil {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	cursor := readCatalog(t, catalogs["cursor"])
	if strings.Join(pluginNames(cursor), ",") != "alpha,beta" {
		t.Fatalf("cursor plugins=%v", pluginNames(cursor))
	}
	if cursor.Name != "slab-ai-sdk" || cursor.Metadata["pluginRoot"] != "plugins" {
		t.Fatalf("cursor envelope=%#v", cursor)
	}
	claude := readCatalog(t, catalogs["claude"])
	if strings.Join(pluginNames(claude), ",") != "alpha,beta" {
		t.Fatalf("claude plugins=%v", pluginNames(claude))
	}
}

const catalogWithRetired = `{
  "name": "slab-ai-sdk",
  "plugins": [
    {
      "name": "retired",
      "source": "retired",
      "description": "gone on full sync",
      "logo": "assets/logo.png"
    }
  ],
  "metadata": {
    "version": "0.0.1",
    "pluginRoot": "plugins"
  }
}
`

func marketplaceFixture(t *testing.T, catalog string) (File, map[string]string) {
	t.Helper()
	root := t.TempDir()
	writePluginJSON(t, root, "plugins/alpha", "assets/logo.png")
	writePluginJSON(t, root, "plugins/beta", "")
	catalogs := map[string]string{
		"claude":  filepath.Join(root, ".claude-plugin", "marketplace.json"),
		"copilot": filepath.Join(root, ".github", "plugin", "marketplace.json"),
		"codex":   filepath.Join(root, ".agents", "plugins", "marketplace.json"),
		"cursor":  filepath.Join(root, ".cursor-plugin", "marketplace.json"),
	}
	for _, path := range catalogs {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(catalog), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc := `{
  "version": "0.0.1",
  "name": "slab-ai-sdk",
  "displayName": "Silicon Labs AI Enabled SDK",
  "description": "Private marketplace for Silicon Labs AI Enabled SDK agent plugins.",
  "owner": {"name": "Silicon Labs"},
  "pluginRoot": "plugins",
  "plugins": [
    {"path": "plugins/alpha", "name": "alpha", "alias": ["al"], "source": "here"},
    {"path": "plugins/beta", "name": "beta", "alias": ["be"], "source": "here"}
  ],
  "marketplaces": [
    {"agent": "claude", "metadata": ".claude-plugin/marketplace.json"},
    {"agent": "copilot", "metadata": ".github/plugin/marketplace.json"},
    {"agent": "codex", "metadata": ".agents/plugins/marketplace.json"},
    {"agent": "cursor", "metadata": ".cursor-plugin/marketplace.json"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	return file, catalogs
}

func writePluginJSON(t *testing.T, root, rel, icon string) {
	t.Helper()
	name := filepath.Base(rel)
	dir := filepath.Join(root, rel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	iconField := ""
	if strings.TrimSpace(icon) != "" {
		iconField = "\n  \"icon\": \"" + icon + "\","
	}
	body := `{
  "name": "` + name + `",
  "version": "0.0.9",
  "description": "` + strings.ToUpper(name[:1]) + name[1:] + ` plugin.",
  "author": {
    "name": "Silicon Labs",
    "url": "https://www.silabs.com"
  },` + iconField + `
  "keywords": ["` + name + `", "sdk"]
}
`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(icon) == "" {
		return
	}
	asset := filepath.Join(dir, filepath.FromSlash(icon))
	if err := os.MkdirAll(filepath.Dir(asset), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(asset, []byte("icon:"+icon), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setPluginIcon(t *testing.T, root, rel, icon string) {
	t.Helper()
	writePluginJSON(t, root, rel, icon)
}

type catalogFile struct {
	Name     string
	Metadata map[string]any
	plugins  map[string]map[string]any
	order    []string
}

func readCatalog(t *testing.T, path string) catalogFile {
	t.Helper()
	var doc struct {
		Name     string           `json:"name"`
		Metadata map[string]any   `json:"metadata"`
		Plugins  []map[string]any `json:"plugins"`
	}
	if err := json.Unmarshal(readBytes(t, path), &doc); err != nil {
		t.Fatal(err)
	}
	out := catalogFile{
		Name:     doc.Name,
		Metadata: doc.Metadata,
		plugins:  make(map[string]map[string]any, len(doc.Plugins)),
	}
	for _, plugin := range doc.Plugins {
		name, _ := plugin["name"].(string)
		out.order = append(out.order, name)
		out.plugins[name] = plugin
	}
	return out
}

func pluginNames(catalog catalogFile) []string {
	return catalog.order
}

func pluginByName(t *testing.T, catalog catalogFile, name string) map[string]any {
	t.Helper()
	plugin := catalog.plugins[name]
	if plugin == nil {
		t.Fatalf("plugin %s missing in %v", name, catalog.order)
	}
	return plugin
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// ---- from copy_test.go ----
func TestAgentPluginCopySelectsPluginContent(t *testing.T) {
	src := t.TempDir()
	skillDir := filepath.Join(src, "skills", "demo-skill")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(src, "plugin.json"), `{"name":"demo"}`)
	write(filepath.Join(src, "mcp.json"), `{"mcpServers":{}}`)
	write(filepath.Join(src, "README.md"), "not part of the plugin")
	write(filepath.Join(src, "tools", "helper.md"), "not a skill")
	write(filepath.Join(skillDir, "SKILL.md"), "# demo")
	write(filepath.Join(skillDir, "banner.md"), "banner")
	write(filepath.Join(skillDir, "references", "guide.md"), "guide")
	write(filepath.Join(src, "skills", "notes.txt"), "not a skill directory")

	dst := filepath.Join(t.TempDir(), "plugins", "demo")
	if err := AgentPluginCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"plugin.json",
		"mcp.json",
		"skills/demo-skill/SKILL.md",
		"skills/demo-skill/banner.md",
		"skills/demo-skill/references/guide.md",
	} {
		if _, err := os.Stat(filepath.Join(dst, rel)); err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(dst, "mcp.json")); err != nil || string(got) != `{"mcpServers":{}}` {
		t.Fatalf("mcp.json was not copied byte for byte: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "README.md")); !os.IsNotExist(err) {
		t.Fatalf("README.md was copied, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "tools")); !os.IsNotExist(err) {
		t.Fatalf("tools/ was copied, err=%v", err)
	}
}

func TestAlignPluginNameMatchesDirectory(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "plugin.json")
	body := "{\n  \"name\": \"hardware-intent-agent\",\n  \"version\": \"0.0.6\"\n}\n"
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AlignPluginName(manifest, "slab-design-intelligence"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"name\": \"slab-design-intelligence\",\n  \"version\": \"0.0.6\"\n}\n"
	if string(got) != want {
		t.Fatalf("manifest=%s", got)
	}
	if err := AlignPluginName(manifest, "slab-design-intelligence"); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != want {
		t.Fatalf("second align changed the manifest: %s", again)
	}
}

func TestAgentPluginCopyRequiresManifest(t *testing.T) {
	err := AgentPluginCopy(t.TempDir(), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "plugin.json") {
		t.Fatalf("err=%v", err)
	}
}

func TestAgentPluginCopyPrunesObsoleteManagedContent(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	write := func(root, rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "plugin.json", `{"name":"demo"}`)
	write(src, "skills/keep/SKILL.md", "# keep")
	write(src, "skills/keep/notes.md", "keep notes")

	write(dst, "plugin.json", `{"name":"demo"}`)
	write(dst, "mcp.json", `{"mcpServers":{}}`)
	write(dst, "README.md", "leave me")
	write(dst, "skills/keep/SKILL.md", "# old keep")
	write(dst, "skills/keep/notes.md", "old notes")
	write(dst, "skills/keep/gone.md", "remove me")
	write(dst, "skills/obsolete/SKILL.md", "# obsolete")
	write(dst, "skills/notes.txt", "not a skill directory")

	if err := AgentPluginCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "skills", "obsolete")); !os.IsNotExist(err) {
		t.Fatalf("obsolete skill remained, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "skills", "keep", "gone.md")); !os.IsNotExist(err) {
		t.Fatalf("deleted skill file remained, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "mcp.json")); !os.IsNotExist(err) {
		t.Fatalf("mcp.json remained after source removal, err=%v", err)
	}
	if got := string(readBytes(t, filepath.Join(dst, "skills", "keep", "SKILL.md"))); got != "# keep" {
		t.Fatalf("kept skill not refreshed: %q", got)
	}
	if got := string(readBytes(t, filepath.Join(dst, "README.md"))); got != "leave me" {
		t.Fatalf("unmanaged file changed: %q", got)
	}
	if got := string(readBytes(t, filepath.Join(dst, "skills", "notes.txt"))); got != "not a skill directory" {
		t.Fatalf("non-skill skills entry changed: %q", got)
	}
}

func TestSyncTestDetectsObsoleteSkill(t *testing.T) {
	root := t.TempDir()
	writeSyncPlugin(t, filepath.Join(root, "external"), "copied", "# skill\n")
	writeSyncPlugin(t, filepath.Join(root, "plugins", "copied"), "copied", "# skill\n")
	obsolete := filepath.Join(root, "plugins", "copied", "skills", "old-skill")
	if err := os.MkdirAll(obsolete, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(obsolete, "SKILL.md"), []byte("# old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := `{
  "plugins": [
    {"path": "plugins/copied", "name": "copied-plugin", "source": "external"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, "ai-package.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("err=%v output=%s", err, out.String())
	}
	if !strings.Contains(out.String(), "sync: plugins/copied would change") {
		t.Fatalf("output=%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(obsolete, "SKILL.md")); err != nil {
		t.Fatalf("sync --test deleted obsolete skill: %v", err)
	}

	out.Reset()
	if err := SyncPlugin(file, "copied-plugin", &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(obsolete); !os.IsNotExist(err) {
		t.Fatalf("obsolete skill remained after sync, err=%v", err)
	}
}

func TestAgentPluginCopyPreservesHookRuntime(t *testing.T) {
	src := t.TempDir()
	files := map[string]string{
		"plugin.json":                           `{"name":"guardrail"}`,
		"com.openai.codex/hooks/hooks.json":     `{"hooks":{"PreToolUse":[]}}`,
		"com.cursor/hooks/hooks.json":           `{"version":1,"hooks":{}}`,
		"com.github.copilot/hooks/hooks.json":   `{"version":1,"hooks":{}}`,
		"com.anthropic.claude/hooks/hooks.json": `{"hooks":{}}`,
		".codex-plugin/plugin.json":             `{"name":"guardrail","hooks":"./com.openai.codex/hooks/hooks.json"}`,
		".cursor-plugin/plugin.json":            `{"name":"guardrail","hooks":"./com.cursor/hooks/hooks.json"}`,
		".claude-plugin/plugin.json":            `{"name":"guardrail","hooks":"./com.anthropic.claude/hooks/hooks.json"}`,
		"scripts/guard.py":                      "#!/usr/bin/env python3\n",
		"context/guard.md":                      "SDKs are read-only.\n",
		"assets/icon.png":                       "icon",
	}
	for rel, body := range files {
		path := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dst := t.TempDir()
	if err := AgentPluginCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v", rel, got, err)
		}
	}
	info, err := os.Stat(filepath.Join(dst, "scripts", "guard.py"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("executable mode not preserved: %v", err)
	}
}

func TestAgentPluginCopyRejectsEscapingHookRuntimeSymlinks(t *testing.T) {
	for _, name := range []string{"scripts", "com.openai.codex", ".cursor-plugin"} {
		t.Run(name, func(t *testing.T) {
			src := t.TempDir()
			if err := os.WriteFile(filepath.Join(src, "plugin.json"), []byte(`{"name":"guardrail"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(src, name)); err != nil {
				t.Fatal(err)
			}
			err := AgentPluginCopy(src, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), "outside the plugin source") {
				t.Fatalf("expected containment error, got %v", err)
			}
		})
	}
}

func TestAgentPluginCopyPrunesObsoleteHookRuntime(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	write := func(root, rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "plugin.json", `{"name":"guardrail"}`)
	write(src, "scripts/keep.py", "keep\n")
	write(src, "com.cursor/hooks/hooks.json", `{"version":1}`)

	write(dst, "plugin.json", `{"name":"guardrail"}`)
	write(dst, "README.md", "unmanaged")
	write(dst, "scripts/keep.py", "old\n")
	write(dst, "scripts/stale.py", "stale\n")
	write(dst, "context/stale.md", "stale\n")
	write(dst, "com.cursor/hooks/hooks.json", `{"version":0}`)
	write(dst, "com.openai.codex/hooks/hooks.json", `{"hooks":{}}`)
	write(dst, ".codex-plugin/plugin.json", `{"name":"guardrail"}`)

	if err := AgentPluginCopy(src, dst); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{
		"scripts/stale.py",
		"context",
		"com.openai.codex",
		".codex-plugin",
	} {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(gone))); !os.IsNotExist(err) {
			t.Fatalf("%s remained after sync, err=%v", gone, err)
		}
	}
	if got := string(readBytes(t, filepath.Join(dst, "scripts", "keep.py"))); got != "keep\n" {
		t.Fatalf("scripts/keep.py=%q", got)
	}
	if got := string(readBytes(t, filepath.Join(dst, "com.cursor", "hooks", "hooks.json"))); got != `{"version":1}` {
		t.Fatalf("com.cursor/hooks/hooks.json=%q", got)
	}
	if got := string(readBytes(t, filepath.Join(dst, "README.md"))); got != "unmanaged" {
		t.Fatalf("README.md=%q", got)
	}
}

func TestSyncTestDetectsHookRuntimeDriftAndAlignsNativeManifests(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "external")
	dst := filepath.Join(root, "plugins", "slab-guardrails")
	write := func(base, rel, body string) {
		t.Helper()
		path := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "plugin.json", `{"name":"external-guardrail"}`)
	write(src, "skills/guard/SKILL.md", "# guard\n")
	write(src, "scripts/deny.py", "print('v1')\n")
	write(src, "com.cursor/hooks/hooks.json", `{"version":1}`)
	write(src, ".cursor-plugin/plugin.json", `{"name":"external-guardrail","hooks":"./com.cursor/hooks/hooks.json"}`)

	doc := `{
  "plugins": [
    {"path": "plugins/slab-guardrails", "name": "slab-guardrails", "source": "external"}
  ]
}`
	write(root, "ai-package.json", doc)
	file, err := Load(filepath.Join(root, "ai-package.json"))
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := SyncPlugin(file, "slab-guardrails", &out); err != nil {
		t.Fatal(err)
	}
	gotNative := string(readBytes(t, filepath.Join(dst, ".cursor-plugin", "plugin.json")))
	if !strings.Contains(gotNative, `"name":"slab-guardrails"`) {
		t.Fatalf("native manifest name was not aligned: %s", gotNative)
	}

	out.Reset()
	if err := SyncTest(file, &out); err != nil {
		t.Fatalf("expected synchronized after sync, got err=%v output=%s", err, out.String())
	}

	// Mutate a hook script in source and confirm SyncTest detects drift.
	write(src, "scripts/deny.py", "print('v2')\n")
	out.Reset()
	err = SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("expected ErrNotSynchronized on script drift, got err=%v output=%s", err, out.String())
	}
	if !strings.Contains(out.String(), "sync: plugins/slab-guardrails would change") {
		t.Fatalf("output=%s", out.String())
	}

	// Add a stale extension directory in destination and confirm SyncTest detects it.
	write(src, "scripts/deny.py", "print('v1')\n")
	write(dst, "com.openai.codex/hooks/hooks.json", `{"hooks":{}}`)
	out.Reset()
	err = SyncTest(file, &out)
	if !errors.Is(err, ErrNotSynchronized) {
		t.Fatalf("expected ErrNotSynchronized on stale extension dir, got err=%v output=%s", err, out.String())
	}
}
