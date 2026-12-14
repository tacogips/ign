package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/tacogips/ign/internal/config"
	"github.com/tacogips/ign/internal/template/generator"
	"github.com/tacogips/ign/internal/template/model"
)

var saveIgnManifestWithResult = config.SaveIgnManifestWithResult

func manifestPath() string {
	return filepath.Join(model.IgnConfigDir, model.IgnManifestFile)
}

func manifestPathFromConfigPath(configPath string) string {
	if configPath == "" {
		return manifestPath()
	}
	return filepath.Join(filepath.Dir(configPath), model.IgnManifestFile)
}

func backupManifestIfExists(configDir string) error {
	path := filepath.Join(configDir, model.IgnManifestFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	backupNum, err := findNextBackupNumber(configDir, model.IgnManifestFile)
	if err != nil {
		return err
	}

	backupPath := filepath.Join(configDir, model.IgnManifestFile+".bk"+strconv.Itoa(backupNum))
	return os.Rename(path, backupPath)
}

func saveManifestFromGenerateResultWithResult(path string, result *generator.GenerateResult, excludedCanonicalPaths map[string]struct{}) (config.AtomicWriteResult, error) {
	if result == nil {
		return config.AtomicWriteResult{}, nil
	}

	manifest, err := loadManifestOrEmpty(path)
	if err != nil {
		return config.AtomicWriteResult{}, err
	}

	files := make([]string, 0, len(manifest.Files)+len(result.WrittenFiles))
	for _, file := range manifest.Files {
		if _, excluded := excludedCanonicalPaths[filepath.Clean(file)]; !excluded {
			files = append(files, file)
		}
	}

	written := result.WrittenFiles
	if len(written) == 0 {
		written = result.CreatedFiles
	}
	return saveProjectManifest(path, append(files, written...))
}

// migrateManifest also handles updates that skip generation because the hash matches.
func migrateManifest(path string) error {
	manifest, err := config.LoadStoredIgnManifest(path)
	if err != nil {
		if cfgErr, ok := err.(*config.ConfigError); ok && cfgErr.Type == config.ConfigNotFound {
			return nil
		}
		return err
	}
	root := filepath.Dir(filepath.Dir(path))
	changed := false
	for i, file := range manifest.Files {
		if filepath.IsAbs(file) {
			changed = true
		} else {
			manifest.Files[i] = filepath.Join(root, file)
		}
	}
	if !changed {
		return nil
	}
	_, err = saveProjectManifest(path, manifest.Files)
	return err
}

func saveProjectManifest(path string, paths []string) (config.AtomicWriteResult, error) {
	root, err := filepath.Abs(filepath.Dir(filepath.Dir(path)))
	if err != nil {
		return config.AtomicWriteResult{}, fmt.Errorf("resolve manifest root: %w", err)
	}
	files := make([]string, 0, len(paths))
	for _, file := range paths {
		if filepath.Clean(file) == "." {
			continue
		}
		absolute, err := validateManagedPath(config.ProjectAliasPath(root, file), root)
		if err != nil {
			return config.AtomicWriteResult{}, fmt.Errorf("cannot store managed path: %w", err)
		}
		relative, err := filepath.Rel(root, absolute)
		if err != nil {
			return config.AtomicWriteResult{}, fmt.Errorf("relativize managed path: %w", err)
		}
		files = append(files, filepath.ToSlash(relative))
	}
	slices.Sort(files)
	files = slices.Compact(files)
	return saveIgnManifestWithResult(path, &model.IgnManifest{Files: files})
}

func loadManifestOrEmpty(path string) (*model.IgnManifest, error) {
	manifest, err := config.LoadIgnManifest(path)
	if err == nil {
		return manifest, nil
	}
	if cfgErr, ok := err.(*config.ConfigError); ok && cfgErr.Type == config.ConfigNotFound {
		return &model.IgnManifest{Files: []string{}}, nil
	}
	return nil, err
}
