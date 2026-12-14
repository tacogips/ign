package app

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/tacogips/ign/internal/build"
	"github.com/tacogips/ign/internal/config"
	"github.com/tacogips/ign/internal/debug"
	"github.com/tacogips/ign/internal/template/model"
)

// InitOptions contains options for configuration initialization.
// Deprecated: Use PrepareCheckout and CompleteCheckout instead.
type InitOptions struct {
	// URL is the template URL or path.
	URL string
	// Ref is the git branch, tag, or commit SHA.
	Ref string
	// Force backs up and overwrites existing .ign directory if true.
	Force bool
	// Config is the path to global config file (optional).
	Config string
	// GitHubToken is the GitHub personal access token (optional).
	GitHubToken string
	// Variables contains user-provided variable values.
	Variables map[string]interface{}
}

// CompleteInitOptions contains options for saving initialized configuration.
type CompleteInitOptions struct {
	// PrepareResult is the result from PrepareCheckout.
	PrepareResult *PrepareCheckoutResult
	// Variables contains user-provided variable values.
	Variables map[string]interface{}
	// GeneratedBy identifies the command that generated metadata.
	GeneratedBy string
}

// Init initializes configuration from a template.
// Creates two configuration files in .ign directory:
//   - .ign/ign.json (template source and hash)
//   - .ign/ign-var.json (variable values with defaults)
//
// Deprecated: Use PrepareCheckout and CompleteCheckout instead.
func Init(ctx context.Context, opts InitOptions) error {
	configDir := model.IgnConfigDir

	debug.DebugSection("[app] Init workflow start (deprecated)")
	debug.DebugValue("[app] Template URL", opts.URL)
	debug.DebugValue("[app] ConfigDir", configDir)
	debug.DebugValue("[app] Ref", opts.Ref)
	debug.DebugValue("[app] Force", opts.Force)

	// Check if config already exists
	configExists := false
	if _, err := checkConfigDir(configDir); err == nil {
		configExists = true
		if !opts.Force {
			return NewInitError(
				"configuration already exists at "+configDir+" (use --force to reinitialize)",
				nil,
			)
		}
	}

	// Use PrepareCheckout to handle template fetching and config directory setup
	prepResult, err := PrepareCheckout(ctx, PrepareCheckoutOptions{
		URL:          opts.URL,
		Ref:          opts.Ref,
		Force:        opts.Force,
		ConfigExists: configExists,
		GitHubToken:  opts.GitHubToken,
	})
	if err != nil {
		return err
	}

	return CompleteInit(ctx, CompleteInitOptions{
		PrepareResult: prepResult,
		Variables:     opts.Variables,
		GeneratedBy:   "ign init",
	})
}

// CompleteInit saves initialization configuration after template preparation.
func CompleteInit(ctx context.Context, opts CompleteInitOptions) error {
	_ = ctx

	configDir := model.IgnConfigDir
	prepResult := opts.PrepareResult
	if prepResult == nil {
		return NewValidationError("prepare result cannot be nil", nil)
	}

	templateHash := prepResult.IgnJson.Hash
	debug.DebugValue("[app] Template hash from ign-template.json", templateHash)

	if err := validateTemplateHash(templateHash); err != nil {
		return err
	}

	generatedBy := opts.GeneratedBy
	if generatedBy == "" {
		generatedBy = "ign init"
	}

	// Save ign.json (template source and hash)
	ignConfigPath := filepath.Join(configDir, model.IgnProjectConfigFile)
	debug.Debug("[app] Creating ign.json")
	source, err := projectTemplateSource(".", prepResult.NormalizedURL, prepResult.TemplateRef, prepResult.Template)
	if err != nil {
		return err
	}
	ignConfig := &model.IgnConfig{
		Template: source,
		Hash:     templateHash,
		Metadata: &model.FileMetadata{
			GeneratedAt:     time.Now(),
			GeneratedBy:     generatedBy,
			TemplateName:    prepResult.IgnJson.Name,
			TemplateVersion: prepResult.IgnJson.Version,
			IgnVersion:      build.Version(),
		},
	}

	// Create ign-var.json with empty/default variables (no metadata as it's already in ign.json)
	debug.Debug("[app] Creating ign-var.json with default variables")
	ignVarJson := &model.IgnVarJson{
		Variables: CreateVariablesMap(prepResult.IgnJson, opts.Variables),
	}

	ignVarPath := filepath.Join(configDir, model.IgnVarFile)

	// Save both configuration files with rollback on failure.
	// Write ign.json first, then ign-var.json.
	// If ign-var.json save fails, remove ign.json to maintain consistent state.
	debug.DebugValue("[app] Saving ign.json to", ignConfigPath)
	if err := config.SaveIgnConfig(ignConfigPath, ignConfig); err != nil {
		debug.Debug("[app] Failed to save ign.json: %v", err)
		return NewInitError("failed to save ign.json", err)
	}
	debug.Debug("[app] ign.json saved successfully")

	// Save ign-var.json
	debug.DebugValue("[app] Saving ign-var.json to", ignVarPath)
	if err := config.SaveIgnVarJson(ignVarPath, ignVarJson); err != nil {
		debug.Debug("[app] Failed to save ign-var.json: %v", err)
		// Rollback: remove ign.json to avoid inconsistent state
		debug.Debug("[app] Rolling back ign.json due to ign-var.json save failure")
		if removeErr := os.Remove(ignConfigPath); removeErr != nil {
			debug.Debug("[app] Failed to rollback ign.json: %v (original error: %v)", removeErr, err)
		}
		return NewInitError("failed to save ign-var.json (rolled back ign.json)", err)
	}
	debug.Debug("[app] ign-var.json saved successfully")

	debug.Debug("[app] Init workflow completed successfully")
	return nil
}

// checkConfigDir checks if the config directory exists.
func checkConfigDir(dir string) (bool, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, NewInitError(dir+" exists but is not a directory", nil)
	}
	return true, nil
}
