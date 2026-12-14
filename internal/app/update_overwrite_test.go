package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tacogips/ign/internal/config"
	"github.com/tacogips/ign/internal/template/generator"
	"github.com/tacogips/ign/internal/template/model"
)

func TestCompleteUpdate_OverwriteFlag(t *testing.T) {
	tempDir := t.TempDir()
	setupTestTemplate(t, tempDir, testHash1)

	// Create an existing file that will be overwritten
	existingFilePath := filepath.Join(tempDir, "test.txt")
	originalContent := []byte("original content")
	if err := os.WriteFile(existingFilePath, originalContent, 0644); err != nil {
		t.Fatalf("Failed to create existing file: %v", err)
	}

	newContent := []byte("new content from template")
	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "1.0.0",
			Hash:      testHash2,
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{
				Path:    "test.txt",
				Content: newContent,
			},
		},
	}

	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{
			URL: "https://github.com/test/template",
		},
		Hash: testHash1,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		NewVars:       []string{},
		RemovedVars:   []string{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:     ignConfig,
	}

	t.Run("without overwrite - file should be skipped", func(t *testing.T) {
		// Reset file to original content
		if err := os.WriteFile(existingFilePath, originalContent, 0644); err != nil {
			t.Fatalf("Failed to reset file: %v", err)
		}

		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     false, // Do not overwrite
			DryRun:        false,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesSkipped != 1 {
			t.Errorf("Expected 1 file skipped, got %d", result.FilesSkipped)
		}
		if result.FilesOverwritten != 0 {
			t.Errorf("Expected 0 files overwritten, got %d", result.FilesOverwritten)
		}

		// Verify file content unchanged
		content, err := os.ReadFile(existingFilePath)
		if err != nil {
			t.Fatalf("Failed to read file: %v", err)
		}
		if string(content) != string(originalContent) {
			t.Errorf("File content should not have changed. Got: %s, Expected: %s", string(content), string(originalContent))
		}
	})

	t.Run("with overwrite - file should be overwritten", func(t *testing.T) {
		// Reset file to original content
		if err := os.WriteFile(existingFilePath, originalContent, 0644); err != nil {
			t.Fatalf("Failed to reset file: %v", err)
		}

		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     true, // Overwrite enabled
			DryRun:        false,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesSkipped != 0 {
			t.Errorf("Expected 0 files skipped, got %d", result.FilesSkipped)
		}
		if result.FilesOverwritten != 1 {
			t.Errorf("Expected 1 file overwritten, got %d", result.FilesOverwritten)
		}

		// Verify file content changed
		content, err := os.ReadFile(existingFilePath)
		if err != nil {
			t.Fatalf("Failed to read file: %v", err)
		}
		if string(content) != string(newContent) {
			t.Errorf("File content should have been overwritten. Got: %s, Expected: %s", string(content), string(newContent))
		}
	})
}

func TestCompleteUpdate_SelectiveOverwriteRespectsTemplateIgnore(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(tempDir, "config"), 0755); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}

	readmePath := filepath.Join(tempDir, "README.md")
	configPath := filepath.Join(tempDir, "config", "local.yaml")
	if err := os.WriteFile(readmePath, []byte("old readme"), 0644); err != nil {
		t.Fatalf("Failed to write README: %v", err)
	}
	if err := os.WriteFile(configPath, []byte("old local"), 0644); err != nil {
		t.Fatalf("Failed to write config: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: model.IgnOverwriteIgnoreFile, Content: []byte("config/\n"), Mode: 0644},
			{Path: "README.md", Content: []byte("new readme"), Mode: 0644},
			{Path: "config/local.yaml", Content: []byte("new local"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{URL: "https://github.com/test/template"},
		Hash:     testHash1,
	}
	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig:     ignConfig,
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesOverwritten != 1 {
		t.Fatalf("FilesOverwritten = %d, want 1", result.FilesOverwritten)
	}
	if result.FilesSkipped != 1 {
		t.Fatalf("FilesSkipped = %d, want 1", result.FilesSkipped)
	}

	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("Failed to read README: %v", err)
	}
	if string(readme) != "new readme" {
		t.Fatalf("README.md = %q, want new readme", string(readme))
	}

	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("Failed to read config: %v", err)
	}
	if string(config) != "old local" {
		t.Fatalf("config/local.yaml = %q, want old local", string(config))
	}
}

func TestCompleteUpdate_OverwriteDeletesRemovedManagedFiles(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	readmePath := filepath.Join(tempDir, "README.md")
	removedPath := filepath.Join(tempDir, "obsolete.txt")
	if err := os.WriteFile(readmePath, []byte("old readme"), 0644); err != nil {
		t.Fatalf("Failed to write README: %v", err)
	}
	if err := os.WriteFile(removedPath, []byte("old obsolete"), 0644); err != nil {
		t.Fatalf("Failed to write obsolete file: %v", err)
	}

	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{readmePath, removedPath},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: "README.md", Content: []byte("new readme"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 1 {
		t.Fatalf("FilesDeleted = %d, want 1", result.FilesDeleted)
	}
	if _, err := os.Stat(removedPath); !os.IsNotExist(err) {
		t.Fatalf("obsolete.txt should be deleted, stat error = %v", err)
	}

	manifest, err := config.LoadIgnManifest(manifestPath)
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	if slices.Contains(manifest.Files, removedPath) {
		t.Fatalf("manifest should not contain removed file %s: %v", removedPath, manifest.Files)
	}
	if !slices.Contains(manifest.Files, readmePath) {
		t.Fatalf("manifest should still contain README %s: %v", readmePath, manifest.Files)
	}
}

func TestCompleteUpdate_OverwriteDeleteReportsOutputRelativePath(t *testing.T) {
	workspaceDir := t.TempDir()
	t.Chdir(workspaceDir)

	outputDir := "project"
	ignDir := filepath.Join(outputDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	readmePath := filepath.Join(outputDir, "README.md")
	removedPath := filepath.Join(outputDir, "obsolete.txt")
	if err := os.WriteFile(readmePath, []byte("old readme"), 0644); err != nil {
		t.Fatalf("Failed to write README: %v", err)
	}
	if err := os.WriteFile(removedPath, []byte("old obsolete"), 0644); err != nil {
		t.Fatalf("Failed to write obsolete file: %v", err)
	}

	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{"README.md", "obsolete.txt"},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: "README.md", Content: []byte("new readme"), Mode: 0644},
		},
		RootPath: outputDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     outputDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 1 {
		t.Fatalf("FilesDeleted = %d, want 1", result.FilesDeleted)
	}
	if got, want := result.DeletedFiles, []string{removedPath}; !slices.Equal(got, want) {
		t.Fatalf("DeletedFiles = %v, want %v", got, want)
	}
	if _, err := os.Stat(removedPath); !os.IsNotExist(err) {
		t.Fatalf("obsolete.txt should be deleted, stat error = %v", err)
	}
}

func TestCompleteUpdate_DoesNotDeleteRemovedManagedFilesWithoutOverwrite(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	removedPath := filepath.Join(tempDir, "obsolete.txt")
	if err := os.WriteFile(removedPath, []byte("old obsolete"), 0644); err != nil {
		t.Fatalf("Failed to write obsolete file: %v", err)
	}

	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{removedPath},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: "README.md", Content: []byte("current readme"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 0 {
		t.Fatalf("FilesDeleted = %d, want 0", result.FilesDeleted)
	}
	if _, err := os.Stat(removedPath); err != nil {
		t.Fatalf("obsolete.txt should be preserved, stat error = %v", err)
	}

	manifest, err := config.LoadIgnManifest(manifestPath)
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	if !slices.Contains(manifest.Files, removedPath) {
		t.Fatalf("manifest should still contain removed template file %s: %v", removedPath, manifest.Files)
	}
}

func TestCompleteUpdate_OverwriteDeleteRespectsTemplateIgnore(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(filepath.Join(tempDir, "config"), 0755); err != nil {
		t.Fatalf("Failed to create config directory: %v", err)
	}
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	removedPath := filepath.Join(tempDir, "config", "local.yaml")
	if err := os.WriteFile(removedPath, []byte("old local"), 0644); err != nil {
		t.Fatalf("Failed to write local config: %v", err)
	}

	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{removedPath},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: model.IgnOverwriteIgnoreFile, Content: []byte("config/\n"), Mode: 0644},
			{Path: "README.md", Content: []byte("new readme"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 0 {
		t.Fatalf("FilesDeleted = %d, want 0", result.FilesDeleted)
	}
	if _, err := os.Stat(removedPath); err != nil {
		t.Fatalf("config/local.yaml should be preserved, stat error = %v", err)
	}

	manifest, err := config.LoadIgnManifest(manifestPath)
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	if !slices.Contains(manifest.Files, removedPath) {
		t.Fatalf("manifest should retain existing ignored stale file %s: %v", removedPath, manifest.Files)
	}
}

func TestCompleteUpdate_OverwritePrunesMissingIgnoredManagedFile(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	missingPath := filepath.Join(tempDir, "config", "local.yaml")
	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{missingPath},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: model.IgnOverwriteIgnoreFile, Content: []byte("config/\n"), Mode: 0644},
			{Path: "README.md", Content: []byte("new readme"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	dryRunResult, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
		DryRun:        true,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate dry-run failed: %v", err)
	}
	if dryRunResult.FilesDeleted != 1 {
		t.Fatalf("dry-run FilesDeleted = %d, want 1", dryRunResult.FilesDeleted)
	}
	if got, want := dryRunResult.DeletedFiles, []string{missingPath}; !slices.Equal(got, want) {
		t.Fatalf("dry-run DeletedFiles = %v, want %v", got, want)
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 1 {
		t.Fatalf("FilesDeleted = %d, want 1", result.FilesDeleted)
	}
	if got, want := result.DeletedFiles, []string{missingPath}; !slices.Equal(got, want) {
		t.Fatalf("DeletedFiles = %v, want %v", got, want)
	}

	manifest, err := config.LoadIgnManifest(manifestPath)
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	if slices.Contains(manifest.Files, missingPath) {
		t.Fatalf("manifest should not contain missing stale file %s: %v", missingPath, manifest.Files)
	}
	if _, err := os.Lstat(missingPath); !os.IsNotExist(err) {
		t.Fatalf("missing ignored stale file should not be recreated, lstat error = %v", err)
	}
}

func TestCompleteUpdate_DryRunReportsMissingRemovedManagedFiles(t *testing.T) {
	tempDir := t.TempDir()
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	missingPath := filepath.Join(tempDir, "already-missing.txt")
	manifestPath := filepath.Join(ignDir, model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{
		Files: []string{missingPath},
	}); err != nil {
		t.Fatalf("Failed to save manifest: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{Path: "README.md", Content: []byte("current readme"), Mode: 0644},
		},
		RootPath: tempDir,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(ignDir, model.IgnProjectConfigFile),
		IgnVarPath:    filepath.Join(ignDir, model.IgnVarFile),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteSelective,
		DryRun:        true,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}
	if result.FilesDeleted != 1 {
		t.Fatalf("FilesDeleted = %d, want 1", result.FilesDeleted)
	}
	if got, want := result.DeletedFiles, []string{missingPath}; !slices.Equal(got, want) {
		t.Fatalf("DeletedFiles = %v, want %v", got, want)
	}
}

func TestCompleteUpdate_DryRunWithOverwrite(t *testing.T) {
	tempDir := t.TempDir()
	setupTestTemplate(t, tempDir, testHash1)

	// Create an existing file
	existingFilePath := filepath.Join(tempDir, "test.txt")
	originalContent := []byte("original content")
	if err := os.WriteFile(existingFilePath, originalContent, 0644); err != nil {
		t.Fatalf("Failed to create existing file: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "1.0.0",
			Hash:      testHash2,
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{
				Path:    "test.txt",
				Content: []byte("new content"),
				Mode:    0644,
			},
		},
	}

	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{
			URL: "https://github.com/test/template",
		},
		Hash: testHash1,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		NewVars:       []string{},
		RemovedVars:   []string{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:     ignConfig,
	}

	t.Run("dry-run without overwrite - shows skip", func(t *testing.T) {
		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     false,
			DryRun:        true,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesSkipped != 1 {
			t.Errorf("Expected 1 file skipped in dry-run, got %d", result.FilesSkipped)
		}

		// Verify DryRunFiles shows WouldSkip
		if len(result.DryRunFiles) != 1 {
			t.Fatalf("Expected 1 dry-run file, got %d", len(result.DryRunFiles))
		}
		if !result.DryRunFiles[0].WouldSkip {
			t.Error("Expected WouldSkip to be true")
		}

		// Verify file was not modified (dry-run)
		content, err := os.ReadFile(existingFilePath)
		if err != nil {
			t.Fatalf("Failed to read file: %v", err)
		}
		if string(content) != string(originalContent) {
			t.Error("File should not have been modified in dry-run mode")
		}
	})

	t.Run("dry-run with overwrite - shows overwrite", func(t *testing.T) {
		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     true,
			DryRun:        true,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesOverwritten != 1 {
			t.Errorf("Expected 1 file overwritten in dry-run, got %d", result.FilesOverwritten)
		}

		// Verify DryRunFiles shows WouldOverwrite
		if len(result.DryRunFiles) != 1 {
			t.Fatalf("Expected 1 dry-run file, got %d", len(result.DryRunFiles))
		}
		if !result.DryRunFiles[0].WouldOverwrite {
			t.Error("Expected WouldOverwrite to be true")
		}

		// Verify file was not modified (dry-run)
		content, err := os.ReadFile(existingFilePath)
		if err != nil {
			t.Fatalf("Failed to read file: %v", err)
		}
		if string(content) != string(originalContent) {
			t.Error("File should not have been modified in dry-run mode")
		}
	})

	t.Run("dry-run with overwrite - omits unchanged file", func(t *testing.T) {
		if err := os.WriteFile(existingFilePath, []byte("new content"), 0644); err != nil {
			t.Fatalf("Failed to update existing file: %v", err)
		}

		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     true,
			DryRun:        true,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesOverwritten != 0 {
			t.Errorf("Expected 0 files overwritten in dry-run, got %d", result.FilesOverwritten)
		}
		if len(result.DryRunFiles) != 0 {
			t.Fatalf("Expected unchanged file to be omitted from dry-run files, got %d", len(result.DryRunFiles))
		}
	})

	t.Run("dry-run with overwrite - includes permission change", func(t *testing.T) {
		if err := os.WriteFile(existingFilePath, []byte("new content"), 0600); err != nil {
			t.Fatalf("Failed to update existing file: %v", err)
		}
		if err := os.Chmod(existingFilePath, 0600); err != nil {
			t.Fatalf("Failed to chmod existing file: %v", err)
		}

		opts := CompleteUpdateOptions{
			PrepareResult: prep,
			NewVariables:  map[string]interface{}{},
			OutputDir:     tempDir,
			Overwrite:     true,
			DryRun:        true,
		}

		result, err := CompleteUpdate(context.Background(), opts)
		if err != nil {
			t.Fatalf("CompleteUpdate failed: %v", err)
		}

		if result.FilesOverwritten != 1 {
			t.Errorf("Expected 1 file overwritten in dry-run, got %d", result.FilesOverwritten)
		}
		if len(result.DryRunFiles) != 1 {
			t.Fatalf("Expected permission change to remain in dry-run files, got %d", len(result.DryRunFiles))
		}
		if !result.DryRunFiles[0].WouldOverwrite {
			t.Error("Expected WouldOverwrite to be true")
		}
	})
}

func TestCompleteUpdate_OverwriteSymlinkReplacesRegularFile(t *testing.T) {
	tempDir := t.TempDir()
	setupTestTemplate(t, tempDir, testHash1)

	// Existing regular file at path that should become a symlink.
	existingClaudePath := filepath.Join(tempDir, "CLAUDE.md")
	if err := os.WriteFile(existingClaudePath, []byte("old regular file"), 0644); err != nil {
		t.Fatalf("Failed to create existing CLAUDE.md file: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "1.0.0",
			Hash:      testHash2,
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{
			{
				Path:    "AGENTS.md",
				Content: []byte("# agents\n"),
				Mode:    0644,
			},
			{
				Path:          "CLAUDE.md",
				Mode:          0777 | os.ModeSymlink,
				SymlinkTarget: "AGENTS.md",
			},
		},
	}

	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{
			URL: "https://github.com/test/template",
		},
		Hash: testHash1,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		NewVars:       []string{},
		RemovedVars:   []string{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:     ignConfig,
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		Overwrite:     true,
		DryRun:        false,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}

	if result.FilesOverwritten < 1 {
		t.Errorf("Expected at least 1 overwritten file, got %d", result.FilesOverwritten)
	}

	claudeInfo, err := os.Lstat(existingClaudePath)
	if err != nil {
		t.Fatalf("Failed to lstat CLAUDE.md: %v", err)
	}
	if claudeInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("CLAUDE.md should be a symlink after overwrite, got mode=%v", claudeInfo.Mode())
	}

	target, err := os.Readlink(existingClaudePath)
	if err != nil {
		t.Fatalf("Failed to read CLAUDE.md symlink target: %v", err)
	}
	if target != "AGENTS.md" {
		t.Errorf("CLAUDE.md symlink target = %q, want %q", target, "AGENTS.md")
	}
}
