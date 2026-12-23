package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/specrig/specrig/approval"
	"github.com/specrig/specrig/service"
)

const escaped = "escaped"

// checks are in the order a task runs them, each with the mode that runs it.
var checks = []struct{ name, mode, finds string }{
	{"questions", "spec", "answers of the owner that changed a case"},
	{"readers", "spec", "situations the readers raised and nobody else had that changed a case"},
	{"coverage", "spec", "places no case ran that got a case or are to come out"},
	{"unexpected red", "redgreen", "cases red that nobody expected to be, never a new one red as planned"},
	{"breaks", "redgreen", "breaks no case noticed that got a case or came out"},
	{"bare answers", "redgreen", "fields an app broke without that got a case"},
}

const item = `(?:questions?|readers?|coverage|unexpected reds?|breaks?|bare answers?|escaped) \d+`

var (
	foundLine = regexp.MustCompile("(?im)^[ \t*`>-]*found:[ *`]*(" + item + "(?:[ *`,]+" + item + ")*)")
	foundItem = regexp.MustCompile(`(?i)(question|reader|coverage|unexpected red|break|bare answer|escaped)s? (\d+)`)
)

type handover struct {
	At       time.Time      `json:"at"`
	Session  string         `json:"session"`
	Since    time.Time      `json:"since"` // the switch of its mode: a later hand-over in one mode corrects the earlier
	Repo     string         `json:"repo"`
	Services []string       `json:"services"`
	Found    map[string]int `json:"found"`
}

func counted(message string) map[string]int {
	lines := foundLine.FindAllStringSubmatch(message, -1)
	if lines == nil {
		return nil
	}
	found := map[string]int{}
	for _, m := range foundItem.FindAllStringSubmatch(lines[len(lines)-1][1], -1) {
		name := strings.ToLower(m[1])
		for _, c := range checks {
			if c.name == name+"s" {
				name = c.name
			}
		}
		found[name], _ = strconv.Atoi(m[2])
	}
	return found
}

func asks(mode string) string {
	var line, finds []string
	for _, c := range checks {
		if c.mode == mode || mode == "auto" {
			line, finds = append(line, c.name+" 0"), append(finds, c.name+": "+c.finds)
		}
	}
	if line == nil {
		return ""
	}
	out := fmt.Sprintf("End the hand-over with this line, in these words whatever the language: `found: %s`. Put in place of "+
		"each nought what that check found, leave a nought where it found nothing, and leave out a check that did not run: %s.",
		strings.Join(line, ", "), strings.Join(finds, "; "))
	if mode != unswitched {
		out += " Where the task began with a defect people met, add `escaped 1`."
	}
	return out + "\n"
}

func (h hook) handovers() string { return filepath.Join(h.data, "found.jsonl") }

func (h hook) count(in input, st state) {
	found := counted(in.LastMessage)
	if found == nil {
		return
	}
	services := st.Services
	if svc := service.Of(in.Cwd); len(services) == 0 && svc != "" {
		services = []string{svc}
	}
	o := handover{At: h.now(), Session: in.SessionID, Since: st.Since, Repo: repoOf(approval.At(in.Cwd)), Found: found}
	if st.Mode == "" {
		o.Since = o.At
	}
	for _, svc := range services {
		p := approval.At(svc)
		o.Repo, o.Services = repoOf(p), append(o.Services, p.Path)
	}
	body, err := json.Marshal(o)
	if err != nil || os.MkdirAll(h.data, 0o755) != nil {
		return
	}
	if f, err := os.OpenFile(h.handovers(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.Write(append(body, '\n'))
		_ = f.Close()
	}
}

func repoOf(p approval.Place) string {
	if p.Repo == "" {
		return p.Path
	}
	return p.Repo
}

func (h hook) counts() []handover {
	body, _ := os.ReadFile(h.handovers())
	var all []handover
	at := map[string]int{}
	for lines := bufio.NewScanner(bytes.NewReader(body)); lines.Scan(); {
		o := handover{}
		if json.Unmarshal(lines.Bytes(), &o) != nil {
			continue
		}
		key := o.Session + o.Since.UTC().String()
		if i, ok := at[key]; ok {
			all[i] = o
			continue
		}
		at[key] = len(all)
		all = append(all, o)
	}
	return all
}

// tally answers /specrig:found.
func (h hook) tally(cwd string, services []string) string {
	here, whose := repoOf(approval.At(cwd)), "this repository"
	var paths []string
	for _, svc := range services {
		p := approval.At(svc)
		here, paths = repoOf(p), append(paths, p.Path)
	}
	if len(services) > 0 {
		whose = h.names(cwd, services)
	}
	all, own, repos := h.counts(), []handover{}, map[string]bool{}
	for _, o := range all {
		repos[o.Repo] = true
		if o.Repo == here && (len(paths) == 0 || slices.ContainsFunc(o.Services, func(p string) bool { return slices.Contains(paths, p) })) {
			own = append(own, o)
		}
	}
	out := "No mode changes.\n\n"
	if len(own) == 0 {
		out += fmt.Sprintf("No hand-over of %s has ended with a `found:` line yet, on this machine.\n", whose)
	} else {
		out += table(own, whose)
	}
	if len(paths) == 0 && len(all) > len(own) {
		out += "\n" + table(all, fmt.Sprintf("all %d repositories", len(repos)))
	}
	return out
}

func table(handovers []handover, whose string) string {
	since := handovers[0].At
	ran, with, finds := map[string]int{}, map[string]int{}, map[string]int{}
	for _, o := range handovers {
		if o.At.Before(since) {
			since = o.At
		}
		for name, n := range o.Found {
			ran[name]++
			finds[name] += n
			if n > 0 {
				with[name]++
			}
		}
	}
	noun := "hand-overs"
	if len(handovers) == 1 {
		noun = "hand-over"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d %s of %s since %s, each with the checks it ran:\n\n| check | ran in | found something in | finds |\n|---|---|---|---|\n",
		len(handovers), noun, whose, since.Local().Format(time.DateOnly))
	for _, c := range checks {
		if ran[c.name] > 0 {
			fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", c.name, ran[c.name], with[c.name], finds[c.name])
		}
	}
	fmt.Fprintf(&b, "\nDefects people met first: %d.\n", finds[escaped])
	return b.String()
}
