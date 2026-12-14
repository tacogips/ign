package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tacogips/ign/internal/template/model"
)

func TestCompleteCheckout_PreparesRuntimeVariables(t *testing.T) {
	tempDir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current directory: %v", err)
	}
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("failed to change to temp directory: %v", err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	if err := os.MkdirAll(filepath.Join("sample-app", ".ign"), 0755); err != nil {
		t.Fatalf("failed to create .ign directory: %v", err)
	}

	licenseContent := "Licensed under test terms"
	if err := os.WriteFile(filepath.Join("sample-app", ".ign", "license.txt"), []byte(licenseContent), 0644); err != nil {
		t.Fatalf("failed to write license file: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:    "runtime-defaults",
			Version: "1.0.0",
			Hash:    strings.Repeat("a", 64),
			Variables: map[string]model.VarDef{
				"project_name": {
					Type:    model.VarTypeString,
					Default: "{current_dir}",
				},
				"license_text": {
					Type:     model.VarTypeString,
					Required: true,
				},
			},
		},
		Files: []model.TemplateFile{
			{
				Path:    "cmd/@ign-var:project_name@/main.txt",
				Content: []byte("project=@ign-var:project_name@\nlicense=@ign-var:license_text@\n"),
				Mode:    0644,
			},
		},
	}

	outputDir := filepath.Join(tempDir, "sample-app")
	prep := &PrepareCheckoutResult{
		Template:      template,
		IgnJson:       &template.Config,
		TemplateRef:   model.TemplateRef{Provider: "local", Repo: "runtime-defaults"},
		NormalizedURL: "./template",
	}

	if _, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: prep,
		Variables: map[string]interface{}{
			"license_text": "@file:license.txt",
		},
		OutputDir: outputDir,
	}); err != nil {
		t.Fatalf("CompleteCheckout failed: %v", err)
	}

	generatedPath := filepath.Join(outputDir, "cmd", "sample-app", "main.txt")
	data, err := os.ReadFile(generatedPath)
	if err != nil {
		t.Fatalf("failed to read generated file: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "project=sample-app") {
		t.Fatalf("generated file did not use current_dir default: %s", content)
	}
	if !strings.Contains(content, "license="+licenseContent) {
		t.Fatalf("generated file did not resolve @file reference: %s", content)
	}

	var ignVar model.IgnVarJson
	ignVarData, err := os.ReadFile(filepath.Join("sample-app", ".ign", "ign-var.json"))
	if err != nil {
		t.Fatalf("failed to read ign-var.json: %v", err)
	}
	if err := json.Unmarshal(ignVarData, &ignVar); err != nil {
		t.Fatalf("failed to parse ign-var.json: %v", err)
	}

	if ignVar.Variables["project_name"] != "{current_dir}" {
		t.Fatalf("project_name default should remain dynamic in ign-var.json, got %v", ignVar.Variables["project_name"])
	}
	if ignVar.Variables["license_text"] != "@file:license.txt" {
		t.Fatalf("license_text should preserve raw @file reference, got %v", ignVar.Variables["license_text"])
	}
}

func TestCompleteCheckout_InvalidRuntimeVariableDoesNotWriteConfigOrGenerate(t *testing.T) {
	tempDir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current directory: %v", err)
	}
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("failed to change to temp directory: %v", err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	if err := os.MkdirAll(filepath.Join("out", model.IgnConfigDir), 0755); err != nil {
		t.Fatalf("failed to create config directory: %v", err)
	}

	template := &model.Template{
		Config: model.IgnJson{
			Name:    "invalid-runtime-variable",
			Version: "1.0.0",
			Hash:    strings.Repeat("a", 64),
			Variables: map[string]model.VarDef{
				"license_text": {
					Type:     model.VarTypeString,
					Required: true,
				},
			},
		},
		Files: []model.TemplateFile{
			{
				Path:    "README.md",
				Content: []byte("@ign-var:license_text@"),
				Mode:    0644,
			},
		},
	}

	outputDir := filepath.Join(tempDir, "out")
	prep := &PrepareCheckoutResult{
		Template:      template,
		IgnJson:       &template.Config,
		TemplateRef:   model.TemplateRef{Provider: "local", Repo: "invalid-runtime-variable"},
		NormalizedURL: "./template",
	}

	_, err = CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: prep,
		Variables: map[string]interface{}{
			"license_text": "@file:missing.txt",
		},
		OutputDir: outputDir,
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected missing @file variable error")
	}

	for _, path := range []string{
		filepath.Join("out", model.IgnConfigDir, model.IgnProjectConfigFile),
		filepath.Join("out", model.IgnConfigDir, model.IgnVarFile),
		filepath.Join("out", model.IgnConfigDir, model.IgnManifestFile),
		filepath.Join(outputDir, "README.md"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s was written before runtime variable validation completed: %v", path, err)
		}
	}
}

func TestValidateCompleteCheckoutOptionsRequiresTemplate(t *testing.T) {
	err := ValidateCompleteCheckoutOptions(CompleteCheckoutOptions{
		PrepareResult: &PrepareCheckoutResult{
			IgnJson: &model.IgnJson{
				Name:      "missing-template",
				Version:   "1.0.0",
				Hash:      strings.Repeat("a", 64),
				Variables: map[string]model.VarDef{},
			},
		},
		Variables: map[string]interface{}{},
		OutputDir: ".",
	})
	if err == nil {
		t.Fatalf("ValidateCompleteCheckoutOptions expected nil template error")
	}
}

func TestCompleteCheckout_GenerationFailureDoesNotWriteConfig(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	template := &model.Template{
		Config: model.IgnJson{
			Name:      "empty-template",
			Version:   "1.0.0",
			Variables: map[string]model.VarDef{},
			Hash:      strings.Repeat("b", 64),
		},
	}
	prep := &PrepareCheckoutResult{
		Template:      template,
		IgnJson:       &template.Config,
		TemplateRef:   model.TemplateRef{Provider: "local", Repo: "empty-template"},
		NormalizedURL: "./template",
	}

	_, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: prep,
		Variables:     map[string]interface{}{},
		OutputDir:     "output",
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected generation error")
	}
	var appErr *AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("CompleteCheckout error type = %T, want *AppError", err)
	}
	if appErr.Type != CheckoutFailed {
		t.Fatalf("CompleteCheckout error app type = %v, want %v", appErr.Type, CheckoutFailed)
	}
	if !strings.Contains(err.Error(), "template has no files") {
		t.Fatalf("CompleteCheckout error = %q, want template has no files generation error", err.Error())
	}

	for _, path := range []string{
		filepath.Join("output", model.IgnConfigDir, model.IgnProjectConfigFile),
		filepath.Join("output", model.IgnConfigDir, model.IgnVarFile),
		filepath.Join("output", model.IgnConfigDir, model.IgnManifestFile),
		"output",
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s was written before generation completed: %v", path, err)
		}
	}
}

func TestCompleteCheckout_ManifestFailureRollsBackConfigFiles(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	manifestPath := filepath.Join("output", model.IgnConfigDir, model.IgnManifestFile)
	if err := os.MkdirAll(manifestPath, 0755); err != nil {
		t.Fatalf("failed to create manifest directory fixture: %v", err)
	}

	_, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: singleFilePreparedCheckout(),
		Variables:     map[string]interface{}{},
		OutputDir:     "output",
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected manifest save error")
	}
	var appErr *AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("CompleteCheckout error type = %T, want *AppError", err)
	}
	if appErr.Type != CheckoutFailed {
		t.Fatalf("CompleteCheckout error app type = %v, want %v", appErr.Type, CheckoutFailed)
	}
	if !strings.Contains(err.Error(), "failed to save ign-files.json") {
		t.Fatalf("CompleteCheckout error = %q, want manifest save error", err.Error())
	}

	for _, path := range []string{
		filepath.Join("output", model.IgnConfigDir, model.IgnProjectConfigFile),
		filepath.Join("output", model.IgnConfigDir, model.IgnVarFile),
		filepath.Join("output", "docs", "README.md"),
		filepath.Join("output", "docs"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s was not rolled back after manifest save failure: %v", path, err)
		}
	}
}

func TestCompleteCheckout_ManifestFailureRestoresOverwrittenFiles(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	if err := os.MkdirAll(filepath.Join("output", "docs"), 0755); err != nil {
		t.Fatalf("failed to create output fixture: %v", err)
	}
	overwrittenPath := filepath.Join("output", "docs", "README.md")
	if err := os.WriteFile(overwrittenPath, []byte("original"), 0644); err != nil {
		t.Fatalf("failed to create existing output file: %v", err)
	}
	manifestPath := filepath.Join("output", model.IgnConfigDir, model.IgnManifestFile)
	if err := os.MkdirAll(manifestPath, 0755); err != nil {
		t.Fatalf("failed to create manifest directory fixture: %v", err)
	}

	_, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: twoFilePreparedCheckout(),
		Variables:     map[string]interface{}{},
		OutputDir:     "output",
		Overwrite:     true,
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected manifest save error")
	}
	if !strings.Contains(err.Error(), "failed to save ign-files.json") {
		t.Fatalf("CompleteCheckout error = %q, want manifest save error", err.Error())
	}

	content, err := os.ReadFile(overwrittenPath)
	if err != nil {
		t.Fatalf("failed to read restored output file: %v", err)
	}
	if string(content) != "original" {
		t.Fatalf("overwritten file content = %q, want original", content)
	}
	if _, err := os.Stat(filepath.Join("output", "docs", "NEW.md")); !os.IsNotExist(err) {
		t.Fatalf("newly created file was not rolled back after manifest save failure: %v", err)
	}
	if _, err := os.Stat(filepath.Join("output", model.IgnConfigDir, model.IgnProjectConfigFile)); !os.IsNotExist(err) {
		t.Fatalf("ign.json was not rolled back after manifest save failure: %v", err)
	}
}

func TestCompleteCheckout_ConfigSaveFailureRollsBackGeneratedFiles(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	ignConfigPath := filepath.Join("output", model.IgnConfigDir, model.IgnProjectConfigFile)
	if err := os.MkdirAll(ignConfigPath, 0755); err != nil {
		t.Fatalf("failed to create ign.json directory fixture: %v", err)
	}

	_, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: singleFilePreparedCheckout(),
		Variables:     map[string]interface{}{},
		OutputDir:     "output",
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected ign.json save error")
	}
	if !strings.Contains(err.Error(), "failed to save ign.json") {
		t.Fatalf("CompleteCheckout error = %q, want ign.json save error", err.Error())
	}
	if _, err := os.Stat(filepath.Join("output", "docs", "README.md")); !os.IsNotExist(err) {
		t.Fatalf("generated file was not rolled back after ign.json save failure: %v", err)
	}
	if _, err := os.Stat(filepath.Join("output", "docs")); !os.IsNotExist(err) {
		t.Fatalf("generated output directory was not rolled back after ign.json save failure: %v", err)
	}
}

func TestCompleteCheckout_VarSaveFailureRollsBackGeneratedFilesAndConfig(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)

	ignVarPath := filepath.Join("output", model.IgnConfigDir, model.IgnVarFile)
	if err := os.MkdirAll(ignVarPath, 0755); err != nil {
		t.Fatalf("failed to create ign-var.json directory fixture: %v", err)
	}

	_, err := CompleteCheckout(context.Background(), CompleteCheckoutOptions{
		PrepareResult: singleFilePreparedCheckout(),
		Variables:     map[string]interface{}{},
		OutputDir:     "output",
	})
	if err == nil {
		t.Fatalf("CompleteCheckout expected ign-var.json save error")
	}
	if !strings.Contains(err.Error(), "failed to save ign-var.json") {
		t.Fatalf("CompleteCheckout error = %q, want ign-var.json save error", err.Error())
	}
	for _, path := range []string{
		filepath.Join("output", model.IgnConfigDir, model.IgnProjectConfigFile),
		filepath.Join("output", "docs", "README.md"),
		filepath.Join("output", "docs"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s was not rolled back after ign-var.json save failure: %v", path, err)
		}
	}
}
