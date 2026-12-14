package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tacogips/ign/internal/config"
	"github.com/tacogips/ign/internal/template/model"
)

func TestMigrateManifestMixedEntries(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	path := filepath.Join(project, model.IgnConfigDir, model.IgnManifestFile)
	legacy := &model.IgnManifest{Files: []string{
		filepath.Join(project, "src", "main.go"),
		"src/main.go",
		"README.md",
	}}
	if err := config.SaveIgnManifest(path, legacy); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if err := migrateManifest(filepath.Join("project", model.IgnConfigDir, model.IgnManifestFile)); err != nil {
		t.Fatal(err)
	}
	stored, err := config.LoadStoredIgnManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.Files, []string{"README.md", "src/main.go"}) {
		t.Fatalf("unexpected stored paths %q", stored.Files)
	}
	moved := filepath.Join(root, "moved")
	if err := os.Rename(project, moved); err != nil {
		t.Fatal(err)
	}
	resolved, err := config.LoadIgnManifest(filepath.Join(moved, model.IgnConfigDir, model.IgnManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resolved.Files, []string{filepath.Join(moved, "README.md"), filepath.Join(moved, "src", "main.go")}) {
		t.Fatalf("unexpected resolved paths %q", resolved.Files)
	}
}

func TestMigrateManifestRejectsOutsidePath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "project", model.IgnConfigDir, model.IgnManifestFile)
	legacy := &model.IgnManifest{Files: []string{filepath.Join(root, "other", "README.md")}}
	if err := config.SaveIgnManifest(path, legacy); err != nil {
		t.Fatal(err)
	}
	if err := migrateManifest(path); err == nil {
		t.Fatal("migration accepted a path from a different project")
	}
	stored, err := config.LoadStoredIgnManifest(path)
	if err != nil || !slices.Equal(stored.Files, legacy.Files) {
		t.Fatalf("migration changed legacy manifest: %#v, %v", stored, err)
	}
}

func TestManifestProjectAliasPreservesSymlinkLeaf(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	alias := filepath.Join(root, "alias")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	target := filepath.Join(root, "outside")
	if err := os.WriteFile(target, []byte("preserve"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(project, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, model.IgnConfigDir, model.IgnManifestFile)
	legacy := &model.IgnManifest{Files: []string{filepath.Join(alias, "link"), filepath.Join(alias, "absent", "file")}}
	if err := config.SaveIgnManifest(path, legacy); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadIgnManifest(path)
	if err != nil || !slices.Equal(loaded.Files, []string{link, filepath.Join(project, "absent", "file")}) {
		t.Fatalf("resolved alias = %#v, %v", loaded, err)
	}
	if err := migrateManifest(path); err != nil {
		t.Fatal(err)
	}
	stored, err := config.LoadStoredIgnManifest(path)
	if err != nil || !slices.Equal(stored.Files, []string{"absent/file", "link"}) {
		t.Fatalf("migrated alias = %#v, %v", stored, err)
	}
	if err := config.SaveIgnManifest(path, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := Rewind(t.Context(), RewindOptions{OutputDir: project}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("rewind left alias link: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("rewind did not preserve external target: %v", err)
	}
}
