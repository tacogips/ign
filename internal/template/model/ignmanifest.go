package model

// IgnManifest records files created by ign so they can be removed later.
type IgnManifest struct {
	// Files holds project-relative paths on disk and resolved paths after loading.
	Files []string `json:"files"`
}
