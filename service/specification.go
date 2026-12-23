package service

import (
	"os"
	"path/filepath"
)

const (
	specifying = "spec"
	// Generated, so no mode opens it, and the first thing the human reads.
	page = "tests/rules.md"
)

// Specification is what a human approves: the files spec mode opens and the page of
// rules, each file's text by its path from svc.
func (g Guard) Specification(svc string) (map[string]string, bool) {
	r, v, _ := g.rules(svc)
	if v != OK {
		return nil, false
	}
	m, err := r.Mode(specifying)
	if err != nil {
		return nil, false
	}
	files := r.Files(m)
	files[page] = filepath.Join(svc, filepath.FromSlash(page))
	text := map[string]string{}
	for name, at := range files {
		if body, err := os.ReadFile(at); err == nil {
			text[name] = string(body)
		}
	}
	return text, true
}
