package guard

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// Files are the files on disk that mode opens on its own, with no grant, by their
// path from the service.
func (r Rules) Files(mode Mode) map[string]string {
	var open []pattern
	for _, k := range r.kinds {
		if mode.opens(k.class) {
			open = append(open, k.patterns...)
		}
	}
	for _, c := range r.claims {
		if slices.ContainsFunc(c.area.Modes, mode.actsAs) {
			open = append(open, c.pattern)
		}
	}
	root := filepath.FromSlash("/" + strings.Join(r.root, "/"))
	files := map[string]string{}
	for _, p := range open {
		base := filepath.FromSlash("/" + strings.Join(p.literal, "/"))
		_ = filepath.WalkDir(base, func(at string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return nil
			case d.IsDir() && at != base && slices.Contains([]string{".git", "node_modules", "vendor"}, d.Name()):
				return filepath.SkipDir
			case !d.Type().IsRegular():
				return nil
			}
			if v, _, _ := r.Check(mode, filepath.ToSlash(at), nil); v != Allowed {
				return nil
			}
			if rel, err := filepath.Rel(root, at); err == nil {
				files[filepath.ToSlash(rel)] = at
			}
			return nil
		})
	}
	return files
}
