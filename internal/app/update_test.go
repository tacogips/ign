package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tacogips/ign/internal/config"
	"github.com/tacogips/ign/internal/template/generator"
	"github.com/tacogips/ign/internal/template/model"
)

// setupTestTemplate creates a minimal template structure for testing
// Uses valid SHA256 hash format (64 hex characters)
func setupTestTemplate(t *testing.T, dir string, hash string) {
	t.Helper()

	// Create .ign directory
	ignDir := filepath.Join(dir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	// Create ign.json
	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{
			URL:  "https://github.com/test/template",
			Ref:  "main",
			Path: "",
		},
		Hash: hash,
	}
	ignConfigPath := filepath.Join(ignDir, "ign.json")
	if err := config.SaveIgnConfig(ignConfigPath, ignConfig); err != nil {
		t.Fatalf("Failed to save ign.json: %v", err)
	}

	// Create ign-var.json
	ignVar := &model.IgnVarJson{
		Variables: map[string]interface{}{
			"project_name": "test-project",
			"version":      "1.0.0",
		},
	}
	ignVarPath := filepath.Join(ignDir, "ign-var.json")
	if err := config.SaveIgnVarJson(ignVarPath, ignVar); err != nil {
		t.Fatalf("Failed to save ign-var.json: %v", err)
	}
}

func TestPrepareUpdateRejectsInvalidTemplateHash(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	templateDir := filepath.Join(tempDir, "template")
	if err := os.MkdirAll(templateDir, 0755); err != nil {
		t.Fatalf("failed to create template directory: %v", err)
	}
	templateConfig := `{"name":"bad-hash-template","version":"1.0.0","hash":"not-a-sha","variables":{}}`
	if err := os.WriteFile(filepath.Join(templateDir, model.IgnTemplateConfigFile), []byte(templateConfig), 0644); err != nil {
		t.Fatalf("failed to write template config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(templateDir, "README.md"), []byte("content"), 0644); err != nil {
		t.Fatalf("failed to write template file: %v", err)
	}

	if err := os.MkdirAll(model.IgnConfigDir, 0755); err != nil {
		t.Fatalf("failed to create .ign: %v", err)
	}
	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{URL: templateDir, Ref: "main"},
		Hash:     testHash1,
	}
	if err := config.SaveIgnConfig(filepath.Join(model.IgnConfigDir, model.IgnProjectConfigFile), ignConfig); err != nil {
		t.Fatalf("failed to save ign config: %v", err)
	}
	if err := config.SaveIgnVarJson(filepath.Join(model.IgnConfigDir, model.IgnVarFile), &model.IgnVarJson{Variables: map[string]interface{}{}}); err != nil {
		t.Fatalf("failed to save ign vars: %v", err)
	}

	_, err := PrepareUpdate(context.Background(), UpdateOptions{OutputDir: tempDir})
	if err == nil {
		t.Fatal("PrepareUpdate expected invalid hash error")
	}
	if !strings.Contains(err.Error(), "valid SHA256") {
		t.Fatalf("PrepareUpdate error = %v, want valid SHA256 message", err)
	}
}

func TestPrepareUpdate_TargetRefOverridesStoredRef(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	templatePath := writeVarsTemplate(t, tempDir, map[string]model.VarDef{})
	writeProjectConfig(t, templatePath, "main", map[string]interface{}{})

	result, err := PrepareUpdate(context.Background(), UpdateOptions{
		OutputDir: tempDir,
		TargetRef: "v2.0.0",
	})
	if err != nil {
		t.Fatalf("PrepareUpdate returned error: %v", err)
	}
	if !result.RefOverrideRequested {
		t.Fatal("RefOverrideRequested = false, want true")
	}
	if !result.RefChanged {
		t.Fatal("RefChanged = false, want true")
	}
	if result.PreviousRef != "main" {
		t.Fatalf("PreviousRef = %q, want main", result.PreviousRef)
	}
	if result.RequestedRef != "v2.0.0" {
		t.Fatalf("RequestedRef = %q, want v2.0.0", result.RequestedRef)
	}
}

func TestPrepareUpdate_InvalidTargetRefFailsBeforeFetch(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	writeProjectConfig(t, "./missing-template", "main", map[string]interface{}{})

	_, err := PrepareUpdate(context.Background(), UpdateOptions{
		OutputDir: tempDir,
		TargetRef: "bad..ref",
	})
	if err == nil {
		t.Fatal("PrepareUpdate expected invalid ref error")
	}
	if !strings.Contains(err.Error(), "invalid update ref") {
		t.Fatalf("PrepareUpdate error = %v, want invalid update ref", err)
	}
}

func TestCompleteUpdate_IdenticalHashRefRetargetPersistsConfigOnly(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	writeProjectConfig(t, "./template", "main", map[string]interface{}{"project_name": "demo"})
	existingFile := filepath.Join(tempDir, "README.md")
	if err := os.WriteFile(existingFile, []byte("existing"), 0644); err != nil {
		t.Fatalf("failed to write existing file: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "1.0.0",
			Hash:      testHash1,
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{{Path: "README.md", Content: []byte("new content")}},
	}
	prep := &PrepareUpdateResult{
		Template:             template,
		IgnJson:              &template.Config,
		ExistingVars:         map[string]interface{}{"project_name": "demo"},
		CurrentHash:          testHash1,
		NewHash:              testHash1,
		HashChanged:          false,
		IgnConfigPath:        filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:           filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:            &model.IgnConfig{Template: model.TemplateSource{URL: "./template", Ref: "main"}, Hash: testHash1},
		PreviousRef:          "main",
		RequestedRef:         "v2.0.0",
		RefOverrideRequested: true,
		RefChanged:           true,
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		OutputDir:     tempDir,
		Overwrite:     false,
	})
	if err != nil {
		t.Fatalf("CompleteUpdate returned error: %v", err)
	}
	if !result.RefChanged {
		t.Fatal("RefChanged = false, want true")
	}

	loaded, err := config.LoadIgnConfig(filepath.Join(tempDir, ".ign", "ign.json"))
	if err != nil {
		t.Fatalf("failed to load ign config: %v", err)
	}
	if loaded.Template.Ref != "v2.0.0" {
		t.Fatalf("stored ref = %q, want v2.0.0", loaded.Template.Ref)
	}
	content, err := os.ReadFile(existingFile)
	if err != nil {
		t.Fatalf("failed to read existing file: %v", err)
	}
	if string(content) != "existing" {
		t.Fatalf("existing file content = %q, want unchanged", content)
	}
}

func TestCompleteUpdate_DryRunRefRetargetDoesNotPersist(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	writeProjectConfig(t, "./template", "main", map[string]interface{}{})
	template := &model.Template{
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "1.0.0",
			Hash:      testHash1,
			Variables: map[string]model.VarDef{},
		},
	}
	prep := &PrepareUpdateResult{
		Template:             template,
		IgnJson:              &template.Config,
		ExistingVars:         map[string]interface{}{},
		CurrentHash:          testHash1,
		NewHash:              testHash1,
		IgnConfigPath:        filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:           filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:            &model.IgnConfig{Template: model.TemplateSource{URL: "./template", Ref: "main"}, Hash: testHash1},
		RequestedRef:         "v2.0.0",
		RefOverrideRequested: true,
		RefChanged:           true,
	}

	if _, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		OutputDir:     tempDir,
		DryRun:        true,
	}); err != nil {
		t.Fatalf("CompleteUpdate returned error: %v", err)
	}

	loaded, err := config.LoadIgnConfig(filepath.Join(tempDir, ".ign", "ign.json"))
	if err != nil {
		t.Fatalf("failed to load ign config: %v", err)
	}
	if loaded.Template.Ref != "main" {
		t.Fatalf("stored ref = %q, want main", loaded.Template.Ref)
	}
}

func TestCompleteUpdatePersistsManifestWhenCleanupPartiallyFails(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	setupTestTemplate(t, tempDir, testHash1)
	blockingDir := filepath.Join(tempDir, "stale.txt")
	if err := os.MkdirAll(blockingDir, 0755); err != nil {
		t.Fatalf("failed to create blocking directory: %v", err)
	}
	manifestPath := filepath.Join(tempDir, ".ign", model.IgnManifestFile)
	if err := config.SaveIgnManifest(manifestPath, &model.IgnManifest{Files: []string{blockingDir}}); err != nil {
		t.Fatalf("failed to save manifest: %v", err)
	}

	template := &model.Template{
		RootPath: tempDir,
		Config: model.IgnJson{
			Name:      "test-template",
			Version:   "2.0.0",
			Hash:      testHash2,
			Variables: map[string]model.VarDef{},
		},
		Files: []model.TemplateFile{{Path: "new.txt", Content: []byte("new content")}},
	}
	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig: &model.IgnConfig{
			Template: model.TemplateSource{URL: "https://github.com/test/template"},
			Hash:     testHash1,
		},
	}

	result, err := CompleteUpdate(context.Background(), CompleteUpdateOptions{
		PrepareResult: prep,
		OutputDir:     tempDir,
		Overwrite:     true,
		OverwriteMode: generator.OverwriteAll,
	})
	if err == nil {
		t.Fatal("CompleteUpdate expected cleanup error for stale directory")
	}
	if result == nil || result.FilesCreated != 1 {
		t.Fatalf("CompleteUpdate result = %#v, want one created file", result)
	}

	manifest, err := config.LoadIgnManifest(manifestPath)
	if err != nil {
		t.Fatalf("failed to load manifest after partial cleanup: %v", err)
	}
	if !slices.Contains(manifest.Files, filepath.Join(tempDir, "new.txt")) {
		t.Fatalf("manifest files = %v, want generated file recorded", manifest.Files)
	}
	if !slices.Contains(manifest.Files, blockingDir) {
		t.Fatalf("manifest files = %v, want failed cleanup path retained", manifest.Files)
	}
}

// Valid SHA256 hashes for testing (64 hex characters)
const (
	testHash1 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testHash2 = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func TestPrepareUpdate_NoIgnDirectory(t *testing.T) {
	// Create temporary directory without .ign
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	opts := UpdateOptions{
		OutputDir: tempDir,
	}

	result, err := PrepareUpdate(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error when .ign directory does not exist")
	}

	if result != nil {
		t.Error("Expected nil result on error")
	}

	// Check error type
	appErr, ok := err.(*AppError)
	if !ok {
		t.Fatalf("Expected *AppError, got %T", err)
	}
	if appErr.Type != ValidationFailed {
		t.Errorf("Expected ValidationFailed error type, got %v", appErr.Type)
	}
}

func TestPrepareUpdate_MissingIgnConfig(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	// Create .ign directory but no ign.json
	ignDir := filepath.Join(tempDir, ".ign")
	if err := os.MkdirAll(ignDir, 0755); err != nil {
		t.Fatalf("Failed to create .ign directory: %v", err)
	}

	opts := UpdateOptions{
		OutputDir: tempDir,
	}

	result, err := PrepareUpdate(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error when ign.json is missing")
	}

	if result != nil {
		t.Error("Expected nil result on error")
	}
}

func TestFindVariableChanges(t *testing.T) {
	tests := []struct {
		name            string
		existing        map[string]interface{}
		templateVars    map[string]model.VarDef
		wantNewVars     []string
		wantRemovedVars []string
	}{
		{
			name: "no changes",
			existing: map[string]interface{}{
				"var1": "value1",
				"var2": "value2",
			},
			templateVars: map[string]model.VarDef{
				"var1": {Type: model.VarTypeString},
				"var2": {Type: model.VarTypeString},
			},
			wantNewVars:     []string{},
			wantRemovedVars: []string{},
		},
		{
			name: "new variables added",
			existing: map[string]interface{}{
				"var1": "value1",
			},
			templateVars: map[string]model.VarDef{
				"var1": {Type: model.VarTypeString},
				"var2": {Type: model.VarTypeString},
				"var3": {Type: model.VarTypeInt},
			},
			wantNewVars:     []string{"var2", "var3"},
			wantRemovedVars: []string{},
		},
		{
			name: "variables removed",
			existing: map[string]interface{}{
				"var1": "value1",
				"var2": "value2",
				"var3": "value3",
			},
			templateVars: map[string]model.VarDef{
				"var1": {Type: model.VarTypeString},
			},
			wantNewVars:     []string{},
			wantRemovedVars: []string{"var2", "var3"},
		},
		{
			name: "both new and removed variables",
			existing: map[string]interface{}{
				"old_var1": "value1",
				"old_var2": "value2",
			},
			templateVars: map[string]model.VarDef{
				"new_var1": {Type: model.VarTypeString},
				"new_var2": {Type: model.VarTypeInt},
			},
			wantNewVars:     []string{"new_var1", "new_var2"},
			wantRemovedVars: []string{"old_var1", "old_var2"},
		},
		{
			name:     "empty existing variables",
			existing: map[string]interface{}{},
			templateVars: map[string]model.VarDef{
				"var1": {Type: model.VarTypeString},
			},
			wantNewVars:     []string{"var1"},
			wantRemovedVars: []string{},
		},
		{
			name: "empty template variables",
			existing: map[string]interface{}{
				"var1": "value1",
			},
			templateVars:    map[string]model.VarDef{},
			wantNewVars:     []string{},
			wantRemovedVars: []string{"var1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newVars, removedVars := findVariableChanges(tt.existing, tt.templateVars)

			if len(newVars) != len(tt.wantNewVars) {
				t.Errorf("Expected %d new variables, got %d: %v", len(tt.wantNewVars), len(newVars), newVars)
			}
			for i, want := range tt.wantNewVars {
				if i >= len(newVars) || newVars[i] != want {
					t.Errorf("Expected new variable %d to be %q, got %q", i, want, newVars[i])
				}
			}

			if len(removedVars) != len(tt.wantRemovedVars) {
				t.Errorf("Expected %d removed variables, got %d: %v", len(tt.wantRemovedVars), len(removedVars), removedVars)
			}
			for i, want := range tt.wantRemovedVars {
				if i >= len(removedVars) || removedVars[i] != want {
					t.Errorf("Expected removed variable %d to be %q, got %q", i, want, removedVars[i])
				}
			}
		})
	}
}

func TestCompleteUpdate_NilPrepareResult(t *testing.T) {
	opts := CompleteUpdateOptions{
		PrepareResult: nil,
		OutputDir:     "/tmp/test",
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error when PrepareResult is nil")
	}

	if result != nil {
		t.Error("Expected nil result on error")
	}

	// Verify error message contains expected text
	appErr, ok := err.(*AppError)
	if !ok {
		t.Fatalf("Expected *AppError, got %T", err)
	}
	if appErr.Type != ValidationFailed {
		t.Errorf("Expected ValidationFailed error type, got %v", appErr.Type)
	}
}

func TestCompleteUpdate_NilIgnJson(t *testing.T) {
	prep := &PrepareUpdateResult{
		IgnJson: nil,
	}

	opts := CompleteUpdateOptions{
		PrepareResult: prep,
		OutputDir:     "/tmp/test",
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error when IgnJson is nil")
	}

	if result != nil {
		t.Error("Expected nil result on error")
	}
}

func TestCompleteUpdate_EmptyOutputDirectory(t *testing.T) {
	prep := &PrepareUpdateResult{
		IgnJson: &model.IgnJson{
			Name:      "test",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
		},
	}

	opts := CompleteUpdateOptions{
		PrepareResult: prep,
		OutputDir:     "",
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err == nil {
		t.Fatal("Expected error when output directory is empty")
	}

	if result != nil {
		t.Error("Expected nil result on error")
	}

	// Verify error message mentions "update output directory"
	appErr, ok := err.(*AppError)
	if !ok {
		t.Fatalf("Expected *AppError, got %T", err)
	}
	if appErr.Type != ValidationFailed {
		t.Errorf("Expected ValidationFailed error type, got %v", appErr.Type)
	}
}

func TestCompleteUpdate_VariableMerging(t *testing.T) {
	tempDir := t.TempDir()

	// Setup .ign directory with configuration
	setupTestTemplate(t, tempDir, testHash1)

	// Create template
	template := &model.Template{
		Config: model.IgnJson{
			Name:    "test-template",
			Version: "1.0.0",
			Hash:    testHash2,
			Variables: map[string]model.VarDef{
				"project_name": {
					Type:        model.VarTypeString,
					Description: "Project name",
					Required:    true,
				},
				"new_var": {
					Type:        model.VarTypeString,
					Description: "New variable",
					Default:     "default_value",
					Required:    false,
				},
			},
		},
		Files: []model.TemplateFile{
			{
				Path:    "README.md",
				Content: []byte("# Project"),
			},
		},
	}

	ignConfig := &model.IgnConfig{
		Template: model.TemplateSource{
			URL:  "https://github.com/test/template",
			Ref:  "main",
			Path: "",
		},
		Hash: testHash1,
	}

	prep := &PrepareUpdateResult{
		Template:      template,
		IgnJson:       &template.Config,
		ExistingVars:  map[string]interface{}{"project_name": "test-project", "version": "1.0.0"},
		NewVars:       []string{"new_var"},
		RemovedVars:   []string{"version"},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:     ignConfig,
	}

	opts := CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{"new_var": "new_value"},
		OutputDir:     tempDir,
		DryRun:        true,
		Overwrite:     false,
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}

	// Verify results
	if !result.HashChanged {
		t.Error("Expected HashChanged to be true")
	}

	if len(result.NewVariables) != 1 || result.NewVariables[0] != "new_var" {
		t.Errorf("Expected NewVariables to be [new_var], got %v", result.NewVariables)
	}

	if len(result.RemovedVariables) != 1 || result.RemovedVariables[0] != "version" {
		t.Errorf("Expected RemovedVariables to be [version], got %v", result.RemovedVariables)
	}
}

func TestCompleteUpdate_DryRunMode(t *testing.T) {
	tempDir := t.TempDir()

	// Setup .ign directory
	setupTestTemplate(t, tempDir, testHash1)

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
				Content: []byte("test content"),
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

	opts := CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{},
		OutputDir:     tempDir,
		DryRun:        true,
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}

	// In dry-run mode, configuration files should NOT be updated
	// Verify ign.json still has old hash
	ignConfigPath := filepath.Join(tempDir, ".ign", "ign.json")
	loadedConfig, err := config.LoadIgnConfig(ignConfigPath)
	if err != nil {
		t.Fatalf("Failed to load ign.json: %v", err)
	}

	if loadedConfig.Hash != testHash1 {
		t.Errorf("Expected hash to remain '%s' in dry-run mode, got %s", testHash1, loadedConfig.Hash)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}
}

func TestCompleteUpdate_ConfigurationFileUpdates(t *testing.T) {
	tempDir := t.TempDir()

	// Setup .ign directory
	setupTestTemplate(t, tempDir, testHash1)

	template := &model.Template{
		Config: model.IgnJson{
			Name:    "test-template",
			Version: "2.0.0",
			Hash:    testHash2,
			Variables: map[string]model.VarDef{
				"var1": {
					Type:     model.VarTypeString,
					Required: true,
				},
			},
		},
		Files: []model.TemplateFile{
			{
				Path:    "file.txt",
				Content: []byte("content"),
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
		NewVars:       []string{"var1"},
		RemovedVars:   []string{},
		CurrentHash:   testHash1,
		NewHash:       testHash2,
		HashChanged:   true,
		IgnConfigPath: filepath.Join(tempDir, ".ign", "ign.json"),
		IgnVarPath:    filepath.Join(tempDir, ".ign", "ign-var.json"),
		IgnConfig:     ignConfig,
	}

	opts := CompleteUpdateOptions{
		PrepareResult: prep,
		NewVariables:  map[string]interface{}{"var1": "value1"},
		OutputDir:     tempDir,
		DryRun:        false,
	}

	result, err := CompleteUpdate(context.Background(), opts)
	if err != nil {
		t.Fatalf("CompleteUpdate failed: %v", err)
	}

	if result == nil {
		t.Fatal("Expected non-nil result")
	}

	// Verify ign.json was updated with new hash
	ignConfigPath := filepath.Join(tempDir, ".ign", "ign.json")
	loadedConfig, err := config.LoadIgnConfig(ignConfigPath)
	if err != nil {
		t.Fatalf("Failed to load ign.json: %v", err)
	}

	if loadedConfig.Hash != testHash2 {
		t.Errorf("Expected hash to be '%s', got %s", testHash2, loadedConfig.Hash)
	}

	if loadedConfig.Metadata == nil {
		t.Error("Expected metadata to be set")
	}

	// Verify ign-var.json was updated with new variables
	ignVarPath := filepath.Join(tempDir, ".ign", "ign-var.json")
	loadedVar, err := config.LoadIgnVarJson(ignVarPath)
	if err != nil {
		t.Fatalf("Failed to load ign-var.json: %v", err)
	}

	if val, ok := loadedVar.Variables["var1"]; !ok || val != "value1" {
		t.Errorf("Expected var1 to be 'value1', got %v", val)
	}

	// Note: ign-var.json no longer contains metadata (it's only in ign.json)
}
