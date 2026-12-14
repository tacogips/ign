package integration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tacogips/ign/internal/app"
	"github.com/tacogips/ign/internal/config"
)

func TestProjectRelativeTemplateSurvivesMove(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	source := filepath.Join(workspace, copyFixtureToTemp(t, "simple-template", workspace))
	output := filepath.Join(workspace, "project")
	t.Chdir(parent)
	prep, err := app.PrepareCheckout(t.Context(), app.PrepareCheckoutOptions{
		URL:             "file://" + source,
		SkipConfigSetup: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.CompleteCheckout(t.Context(), app.CompleteCheckoutOptions{
		PrepareResult: prep,
		OutputDir:     output,
		Variables:     map[string]interface{}{"project_name": "demo", "port": "8080", "enable_feature": "true"},
	}); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(output, ".ign", "ign.json")
	project, err := config.LoadIgnConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if project.Template.URL != "../simple-template" || project.Template.Path != "" {
		t.Fatalf("unexpected local template source %+v", project.Template)
	}
	project.Template.URL = source
	project.Template.Path = source
	if err := config.SaveIgnConfig(configPath, project); err != nil {
		t.Fatal(err)
	}
	update, err := app.PrepareUpdate(t.Context(), app.UpdateOptions{OutputDir: output})
	if err != nil {
		t.Fatal(err)
	}
	if update.HashChanged {
		t.Fatal("expected identical template")
	}
	if err := app.MigrateTrackingPaths(update); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(parent, "moved")
	if err := os.Rename(workspace, moved); err != nil {
		t.Fatal(err)
	}
	movedProject := filepath.Join(moved, "project")
	if _, err := app.PrepareUpdate(t.Context(), app.UpdateOptions{OutputDir: movedProject}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(movedProject)
	vars, err := app.InspectVars(t.Context(), app.VarsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !vars.DeclarationsAvailable {
		t.Fatal(vars.DeclarationError)
	}
}

func TestLocalTemplateThroughParentAlias(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	fixture := copyFixtureToTemp(t, "simple-template", workspace)
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(workspace, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	project := filepath.Join(workspace, "project")
	if err := os.Mkdir(project, 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)
	if err := app.Init(t.Context(), app.InitOptions{URL: filepath.Join(alias, fixture)}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadIgnConfig(filepath.Join(".ign", "ign.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Template.URL != "../simple-template" {
		t.Fatalf("unexpected template URL %q", cfg.Template.URL)
	}
	t.Chdir(parent)
	moved := filepath.Join(parent, "moved")
	if err := os.Rename(workspace, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := app.PrepareUpdate(t.Context(), app.UpdateOptions{OutputDir: filepath.Join(moved, "project")}); err != nil {
		t.Fatal(err)
	}
}
