package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/tacogips/ign/internal/debug"
	"github.com/tacogips/ign/internal/template/model"
	"github.com/tacogips/ign/internal/template/provider"
)

type trackedTemplateFetchOptions struct {
	Source      model.TemplateSource
	ProjectDir  string
	GitHubToken string
}

type trackedTemplateFetchResult struct {
	Template      *model.Template
	TemplateRef   model.TemplateRef
	NormalizedURL string
}

func fetchTrackedTemplate(ctx context.Context, opts trackedTemplateFetchOptions) (*trackedTemplateFetchResult, error) {
	normalizedURL := NormalizeTemplateURL(opts.Source.URL)
	if provider.IsLocalPath(normalizedURL) {
		path := strings.TrimPrefix(normalizedURL, "file://")
		if path == "" {
			return nil, NewValidationError("empty local template path", nil)
		}
		// Legacy configs duplicate the provider's local path in template.path.
		if opts.Source.Path != "" {
			path = opts.Source.Path
		}
		if !filepath.IsAbs(path) {
			root, err := localProjectRoot(opts.ProjectDir)
			if err != nil {
				return nil, err
			}
			path = filepath.Join(root, filepath.FromSlash(path))
		}
		normalizedURL = path
	}
	debug.DebugValue("[app] Normalized template URL", normalizedURL)

	prov, err := provider.NewProviderWithToken(normalizedURL, opts.GitHubToken)
	if err != nil {
		debug.Debug("[app] Failed to create provider: %v", err)
		return nil, NewCheckoutError("failed to create provider", err)
	}

	templateRef, err := prov.Resolve(normalizedURL)
	if err != nil {
		debug.Debug("[app] Failed to resolve template URL: %v", err)
		return nil, NewCheckoutError("failed to resolve template URL", err)
	}

	if opts.Source.Ref != "" {
		templateRef.Ref = opts.Source.Ref
	}
	if templateRef.Provider != "local" && opts.Source.Path != "" {
		templateRef.Path = opts.Source.Path
	}

	template, err := prov.Fetch(ctx, templateRef)
	if err != nil {
		debug.Debug("[app] Failed to fetch template: %v", err)
		return nil, NewTemplateFetchError("failed to fetch template", err)
	}

	return &trackedTemplateFetchResult{
		Template:      template,
		TemplateRef:   templateRef,
		NormalizedURL: normalizedURL,
	}, nil
}

func localProjectRoot(projectDir string) (string, error) {
	root, err := filepath.Abs(projectDir)
	if err != nil {
		return "", NewCheckoutError("resolve project directory", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", NewCheckoutError("resolve project directory links", err)
	}
	return root, nil
}

// projectTemplateSource stores a local template once, relative to its project.
// The explicit ./ prefix distinguishes nested directories from owner/repo URLs.
func projectTemplateSource(projectDir, url string, ref model.TemplateRef, template *model.Template) (model.TemplateSource, error) {
	source := model.TemplateSource{URL: url, Path: ref.Path, Ref: ref.Ref}
	if ref.Provider != "local" {
		return source, nil
	}
	root, err := localProjectRoot(projectDir)
	if err != nil {
		return model.TemplateSource{}, err
	}
	templateRoot := template.RootPath
	if templateRoot == "" {
		templateRoot, err = filepath.Abs(strings.TrimPrefix(url, "file://"))
		if err != nil {
			return model.TemplateSource{}, NewCheckoutError("resolve local template directory", err)
		}
	}
	// Resolve parent aliases on both sides, preserving a named template symlink.
	parent, err := filepath.EvalSymlinks(filepath.Dir(templateRoot))
	if err != nil {
		return model.TemplateSource{}, NewCheckoutError("resolve template parent directory", err)
	}
	relative, err := filepath.Rel(root, filepath.Join(parent, filepath.Base(templateRoot)))
	if err != nil {
		return model.TemplateSource{}, NewCheckoutError("make local template path project-relative", err)
	}
	path := filepath.ToSlash(relative)
	switch path {
	case ".", "..":
		path += "/"
	default:
		if !strings.HasPrefix(path, "../") {
			path = "./" + path
		}
	}
	source.URL = path
	source.Path = ""
	return source, nil
}
