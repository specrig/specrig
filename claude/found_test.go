package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTheFindsOfHandOversAddUp(t *testing.T) {
	f, at := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.stop("s1", "Two cases.\n\n`found: questions 2, readers 0`")
	*at = at.Add(time.Hour)
	f.prompt("/specrig:redgreen")
	f.stop("s1", "Green.\n\n`found: unexpected red 1, breaks 3`")
	f.says("s2", "/specrig:spec ./services/shark")
	f.stop("s2", "found: questions 1, readers 4, escaped 1")

	before := f.h.load("s1")
	out := f.prompt("/specrig:found")
	expect(t, out, "3 hand-overs of this repository since 2026-12-23",
		"| questions | 2 | 2 | 3 |", "| readers | 2 | 1 | 4 |", "| unexpected red | 1 | 1 | 1 |", "| breaks | 1 | 1 | 3 |",
		"people met first: 1")
	if strings.Contains(out, "coverage") || strings.Contains(out, "all") {
		t.Errorf("a check nobody ran, or other repositories, in:\n%s", out)
	}
	if after := f.h.load("s1"); after.Mode != before.Mode || !after.Since.Equal(before.Since) {
		t.Errorf("the mode moved: %+v, then %+v", before, after)
	}

	out = f.prompt("/specrig:found ./services/shark")
	expect(t, out, "1 hand-over of services/shark", "| readers | 1 | 1 | 4 |")
	if strings.Contains(out, "breaks") {
		t.Errorf("another service's finds in:\n%s", out)
	}
}

func TestACorrectedHandOverIsCountedOnce(t *testing.T) {
	f, at := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.stop("s1", "found: questions 1, readers 2")
	*at = at.Add(time.Minute)
	f.stop("s1", "found: questions 3, readers 2")
	f.stop("s1", "Shall I shorten the title?")
	expect(t, f.prompt("/specrig:found"), "1 hand-over of", "| questions | 1 | 1 | 3 |", "| readers | 1 | 1 | 2 |")
}

func TestWithNoModeOnEachTurnIsAHandOver(t *testing.T) {
	f, at := repository(t)
	for range 2 {
		f.h.stop(input{SessionID: "s1", Cwd: f.svc, LastMessage: "Fixed, with a test.\n\nfound: escaped 1"})
		*at = at.Add(time.Minute)
	}
	expect(t, f.prompt("/specrig:found ./services/kostej"), "2 hand-overs of services/kostej", "people met first: 2")
}

func TestFindsOfOtherRepositoriesAreATableOfTheirOwn(t *testing.T) {
	f, _ := repository(t)
	f.prompt("/specrig:redgreen ./services/kostej")
	f.stop("s1", "found: breaks 1")
	there := t.TempDir()
	f.git(t, there, "init", "-q")
	f.h.stop(input{SessionID: "s2", Cwd: there, LastMessage: "found: breaks 4"})
	expect(t, f.prompt("/specrig:found"), "1 hand-over of this repository", "| breaks | 1 | 1 | 1 |",
		"2 hand-overs of all 2 repositories", "| breaks | 2 | 2 | 5 |")
}

func TestNothingCountedIsSaid(t *testing.T) {
	f, _ := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.stop("s1", "I found: 3 files.")
	expect(t, f.prompt("/specrig:found"), "No hand-over of this repository has ended with a `found:` line yet")
	if _, err := os.Stat(filepath.Join(f.h.data, "found.jsonl")); err == nil {
		t.Error("something was written")
	}
}

func TestASwitchAsksForTheLineOfItsStep(t *testing.T) {
	f, _ := repository(t)
	for mode, want := range map[string]string{
		"spec":     "`found: questions 0, readers 0, coverage 0`",
		"redgreen": "`found: unexpected red 0, breaks 0, bare answers 0`",
		"auto":     "`found: questions 0, readers 0, coverage 0, unexpected red 0, breaks 0, bare answers 0`",
	} {
		out := f.prompt("/specrig:" + mode + " ./services/kostej")
		expect(t, out, want)
		if got := counted(strings.Trim(want, "`")); len(got) != strings.Count(want, " 0") {
			t.Errorf("%s asks for %s and reads %v", mode, want, got)
		}
		if asked := strings.Contains(out, "`escaped 1`"); asked != (mode != "redgreen") {
			t.Errorf("%s, a defect people met asked for: %v", mode, asked)
		}
	}
	if out := f.prompt("/specrig:platform ./services/kostej"); strings.Contains(out, "found:") {
		t.Errorf("platform mode has no such checks:\n%s", out)
	}
	expect(t, f.starts("s2", f.root), "`found: escaped 1`")
	if out := f.starts("s1", f.root); strings.Contains(out, "found:") {
		t.Errorf("asked for in a mode, which asked already:\n%s", out)
	}
}

func TestTheLineIsReadAsAgentsWriteIt(t *testing.T) {
	both := map[string]int{"questions": 2, "unexpected red": 0}
	for text, want := range map[string]map[string]int{
		"found: questions 2, unexpected red 0":                                              both,
		"`found: questions 2, unexpected red 0`":                                            both,
		"**found:** questions 2, unexpected red 0.":                                         both,
		"- **Found: questions 2, unexpected red 0**":                                        both,
		"found: question 2, unexpected red 0":                                               both,
		"found: breaks 9\n\nCorrected:\nfound: questions 2, unexpected red 0\nOver to you.": both,
		"found: coverage 1, breaks 0, escaped 1":                                            {"coverage": 1, "breaks": 0, "escaped": 1},
		"found: line 43":                                                                    nil,
		"found: 3 files":                                                                    nil,
		"the reader found: questions 2 about it":                                            nil,
		"":                                                                                  nil,
	} {
		if got := counted(text); !maps.Equal(got, want) {
			t.Errorf("%q: %v, not %v", text, got, want)
		}
	}
}
