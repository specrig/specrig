// Package approval keeps the specification a human approved, per service and branch,
// on the machine it was approved on: another session goes on from it, and a
// hand-over shows what has changed since.
package approval

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	fresh = 14 * 24 * time.Hour // how long a session is told of it
	kept  = 90 * 24 * time.Hour
	said  = 5
)

// Text is what each file of a specification says, by its path from the service.
type Text map[string]string

type Sums map[string]string

func (t Text) Sums() Sums {
	s := Sums{}
	for name, body := range t {
		s[name] = sum(body)
	}
	return s
}

func sum(body string) string {
	h := sha256.Sum256([]byte(body))
	return hex.EncodeToString(h[:12])
}

func (s Sums) Against(now Sums) []string {
	var names []string
	for name, was := range s {
		if now[name] != was {
			names = append(names, name)
		}
	}
	for name := range now {
		if _, ok := s[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

type Draft struct {
	From   Sums      `json:"from"`
	Opened time.Time `json:"opened"`
	Handed time.Time `json:"handed"`
	Said   []string  `json:"said"` // the agent's last messages in spec mode
}

// Say keeps every message a turn ended with: which of them is the hand-over, nothing tells.
func (d *Draft) Say(message string, at time.Time) {
	d.Handed = at
	d.Said = last(append(d.Said, message))
}

func last(messages []string) []string { return messages[max(0, len(messages)-said):] }

type Approval struct {
	At      time.Time `json:"at"`
	Session string    `json:"session"`
	Sums    Sums      `json:"sums"`
	Wrote   []string  `json:"wrote"` // what changed between spec mode and the approval
	Said    []string  `json:"said"`
}

type Record struct {
	Place    Place     `json:"place"`
	Draft    *Draft    `json:"draft,omitempty"`
	Approved *Approval `json:"approved,omitempty"`
}

func (r *Record) Open(now Sums, at time.Time) {
	if r.Draft == nil || at.Sub(r.Draft.Opened) > fresh {
		r.Draft = &Draft{From: now, Opened: at}
	}
}

func (r Record) Waits(at time.Time) bool {
	return r.Draft != nil && len(r.Draft.Said) > 0 && at.Sub(r.Draft.Handed) <= fresh
}

func (r Record) Stands(at time.Time) bool {
	return r.Approved != nil && len(r.Approved.Wrote) > 0 && at.Sub(r.Approved.At) <= fresh
}

type Store struct{ Dir string }

func (s Store) file(p Place, ext string) string {
	return filepath.Join(s.Dir, sum(p.Repo+"\x00"+p.Path+"\x00"+p.Branch)+ext)
}

func (s Store) Of(p Place) Record {
	r := Record{}
	read(s.file(p, ".json"), &r)
	r.Place = p
	return r
}

func (s Store) Save(r Record) { write(s.file(r.Place, ".json"), r) }

func (s Store) Text(r Record) Text {
	t := Text{}
	read(s.file(r.Place, ".text"), &t)
	return t
}

// Approve takes a second approval in one session as a correction of the first: what
// the first was given for stands with it.
func (s Store) Approve(r *Record, now Text, session string, at time.Time) {
	a := &Approval{At: at, Session: session, Sums: now.Sums()}
	if r.Approved != nil && r.Approved.Session == session {
		a.Wrote, a.Said = r.Approved.Wrote, r.Approved.Said
	}
	if r.Draft != nil {
		a.Wrote = append(a.Wrote, r.Draft.From.Against(a.Sums)...)
		slices.Sort(a.Wrote)
		a.Wrote = slices.Compact(a.Wrote)
		a.Said = last(append(a.Said, r.Draft.Said...))
	}
	r.Approved, r.Draft = a, nil
	write(s.file(r.Place, ".text"), now)
	s.Save(*r)
	s.forget(at)
}

// Adopt gives a place with no approval of its own one given on another branch,
// where every file it was given for is here as it was approved.
func (s Store) Adopt(r *Record, now Text) {
	if r.Approved != nil {
		return
	}
	sums := now.Sums()
	came := s.came(r.Place, func(name string) string { return sums[name] })
	if came == nil {
		return
	}
	r.Approved = &Approval{At: came.At, Sums: sums, Wrote: came.Wrote, Said: came.Said}
	write(s.file(r.Place, ".text"), now)
	s.Save(*r)
}

func (s Store) came(p Place, sumOf func(string) string) *Approval {
	var latest *Approval
	for _, r := range s.all() {
		a := r.Approved
		if r.Place.Repo == "" || r.Place.Repo != p.Repo || r.Place.Path != p.Path || a == nil || len(a.Wrote) == 0 ||
			latest != nil && !a.At.After(latest.At) {
			continue
		}
		if !slices.ContainsFunc(a.Wrote, func(name string) bool { return sumOf(name) != a.Sums[name] }) {
			latest = a
		}
	}
	return latest
}

// Seen are the records a session started in here is told of. It reads only the
// files they name: asking every service's tool for its rules takes too long at a start.
func (s Store) Seen(here Place) []Record {
	found := map[string]Record{}
	for _, r := range s.all() {
		if !here.sees(r.Place) {
			continue
		}
		p := r.Place
		p.Branch = here.Branch
		own := s.Of(p)
		if own.Approved == nil {
			own.Approved = s.came(p, func(name string) string { return sumAt(here.Dir(p), name) })
			if own.Approved != nil {
				own.Approved.Sums = nil // the rest of that branch is not this one's
			}
		}
		if own.Approved != nil || own.Draft != nil {
			found[p.Path] = own
		}
	}
	records := make([]Record, 0, len(found))
	for _, name := range slices.Sorted(maps.Keys(found)) {
		records = append(records, found[name])
	}
	return records
}

func (a Approval) Changed(dir string) []string {
	var names []string
	for name, was := range a.Sums {
		if sumAt(dir, name) != was {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func sumAt(dir, name string) string {
	body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return ""
	}
	return sum(string(body))
}

func (s Store) all() []Record {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	var records []Record
	for _, file := range files {
		r := Record{}
		if read(file, &r) {
			records = append(records, r)
		}
	}
	return records
}

func (s Store) forget(now time.Time) {
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > kept {
			_ = os.Remove(filepath.Join(s.Dir, e.Name()))
		}
	}
}

func read(file string, into any) bool {
	body, err := os.ReadFile(file)
	return err == nil && json.Unmarshal(body, into) == nil
}

// Written through a rename: two sessions can write at once.
func write(file string, v any) {
	body, err := json.Marshal(v)
	if err != nil || os.MkdirAll(filepath.Dir(file), 0o700) != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d", file, os.Getpid())
	if os.WriteFile(tmp, body, 0o600) == nil {
		_ = os.Rename(tmp, file)
	}
}

func Diff(was, now Text) (string, error) {
	dir, err := os.MkdirTemp("", "specrig-approval-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	for side, text := range map[string]Text{"approved": was, "now": now} {
		if err := os.MkdirAll(filepath.Join(dir, side), 0o700); err != nil {
			return "", err
		}
		for _, name := range was.Sums().Against(now.Sums()) {
			body, ok := text[name]
			if !ok {
				continue
			}
			file := filepath.Join(dir, side, filepath.FromSlash(strings.ReplaceAll(name, "../", "up/")))
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				return "", err
			}
			if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
				return "", err
			}
		}
	}
	out, err := git(dir, "-c", "core.quotepath=off", "diff", "--no-index", "--no-color", "--no-ext-diff", "--src-prefix=", "--dst-prefix=", "approved", "now")
	if out == "" && err != nil {
		return "", fmt.Errorf("git diff: %w", err)
	}
	return out, nil
}
