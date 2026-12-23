package approval

import (
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// Place is where a service stands: the same in every worktree of a repository, and
// its own on every branch.
type Place struct {
	Repo   string `json:"repo"`   // the directory the worktrees share, empty outside git
	Path   string `json:"path"`   // from the repository's root, or absolute outside git
	Branch string `json:"branch"` // empty outside git and on a detached HEAD
	root   string
}

func At(dir string) Place {
	out, err := git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--show-toplevel", "--show-prefix")
	lines := strings.Split(out, "\n")
	if err != nil || len(lines) < 3 {
		return Place{Path: filepath.ToSlash(dir)}
	}
	branch, _ := git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	return Place{Repo: lines[0], Path: path.Clean(lines[2]), Branch: strings.TrimSpace(branch), root: lines[1]}
}

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	return string(out), err
}

// Dir is where p of the same repository is in this worktree.
func (here Place) Dir(p Place) string {
	if here.Repo == "" {
		return filepath.FromSlash(p.Path)
	}
	return filepath.Join(here.root, filepath.FromSlash(p.Path))
}

func (here Place) sees(p Place) bool {
	return here.Repo == p.Repo && (below(here.Path, p.Path) || below(p.Path, here.Path))
}

func below(dir, p string) bool {
	return dir == "." || p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}
