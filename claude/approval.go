package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/specrig/specrig/approval"
	"github.com/specrig/specrig/service"
)

func (h hook) approvals() approval.Store {
	return approval.Store{Dir: filepath.Join(h.data, "approvals")}
}

func (h hook) switching(in input, st state, svc, command string) string {
	fromSpec := st.modeOf(svc) == "spec"
	text, ok := h.guard(in.SessionID).Specification(svc)
	if !ok {
		return ""
	}
	now, at, store := approval.Text(text), h.now(), h.approvals()
	r := store.Of(approval.At(svc))
	store.Adopt(&r, now)

	switch command {
	case "spec":
		r.Open(now.Sums(), at)
		store.Save(r)
		if r.Approved == nil {
			return ""
		}
		return fmt.Sprintf("\nThe human last approved this specification on %s. At the hand-over lead with what has "+
			"changed since, which `%s` prints: the rest was approved.", day(r.Approved.At), h.command("changes", svc))
	case "auto":
		if r.Draft != nil {
			r.Draft = nil
			store.Save(r)
		}
		return ""
	case unswitched:
		earlier := !fromSpec && st.Mode == "" && r.Waits(at)
		if !fromSpec && !earlier {
			if !r.Stands(at) {
				return "\nThis switch is not an approval: the service was not in spec mode."
			}
			return fmt.Sprintf("\nThis switch is not a new approval. The specification approved on %s%s stands%s: "+
				"where that is the task, go on with step 3 — `%s` prints what was handed over. It approves nothing else.",
				day(r.Approved.At), named(r.Approved.Wrote), h.since(*r.Approved, now.Sums(), svc), h.command("handover", svc))
		}
		handed := ""
		if earlier {
			handed = fmt.Sprintf(" It was handed over in another session, on %s: tell the human first which one they "+
				"approved, in case they meant another task. `%s` prints what was handed over.", day(r.Draft.Handed), h.command("handover", svc))
		}
		store.Approve(&r, now, in.SessionID, at)
		return fmt.Sprintf("\nThis switch is the approval of the specification handed over in spec mode%s.%s "+
			"When you hand over, say whether it has changed since: `%s` prints how.",
			named(r.Approved.Wrote), handed, h.command("changes", svc))
	}
	return ""
}

func (h hook) since(a approval.Approval, now approval.Sums, svc string) string {
	changed := a.Sums.Against(now)
	if len(changed) == 0 {
		return ", unchanged"
	}
	return fmt.Sprintf(", though %s changed since, as `%s` prints", list(changed), h.command("changes", svc))
}

func (h hook) seen(cwd string) string {
	here, at := approval.At(service.Resolve(cwd)), h.now()
	var b strings.Builder
	for _, r := range h.approvals().Seen(here) {
		svc := here.Dir(r.Place)
		if !service.Marked(svc) {
			continue
		}
		name := display(cwd, svc)
		switch {
		case r.Waits(at):
			fmt.Fprintf(&b, "%s: a specification handed over on %s, in another session, waits for the human's approval, "+
				"which %sredgreen%s gives; until then there is no production code for it.\n",
				name, day(r.Draft.Handed), prefix, argument(cwd, svc))
		case r.Stands(at):
			changed := ", unchanged since"
			if files := r.Approved.Changed(svc); len(files) > 0 {
				changed = "; " + list(files) + " changed since"
			}
			fmt.Fprintf(&b, "%s: the specification approved on %s%s%s. Where the human's task is that one, go on from "+
				"step 3 and ask for no second approval: `%s` prints what was handed over. It approves nothing else.\n",
				name, day(r.Approved.At), named(r.Approved.Wrote), changed, h.command("handover", svc))
		}
	}
	return b.String()
}

func (h hook) stop(in input) {
	st, store := h.load(in.SessionID), h.approvals()
	h.count(in, st)
	if st.Mode != "spec" || in.LastMessage == "" {
		return
	}
	for _, svc := range st.Services {
		if r := store.Of(approval.At(svc)); r.Draft != nil {
			r.Draft.Say(in.LastMessage, h.now())
			store.Save(r)
		}
	}
}

func (h hook) asked(command, dir string) (string, error) {
	svc := service.Of(dir)
	if svc == "" {
		return "", fmt.Errorf("%s is not in a service", dir)
	}
	store := h.approvals()
	r := store.Of(approval.At(svc))
	text, ok := service.Guard{Run: h.run}.Specification(svc)
	if ok {
		store.Adopt(&r, text)
	}
	if command == "handover" {
		switch {
		case r.Draft != nil && len(r.Draft.Said) > 0:
			return strings.Join(r.Draft.Said, "\n\n---\n\n") + "\n", nil
		case r.Approved != nil && len(r.Approved.Said) > 0:
			return strings.Join(r.Approved.Said, "\n\n---\n\n") + "\n", nil
		}
		return "", errors.New("nothing was handed over in spec mode on this branch")
	}
	if r.Approved == nil {
		return "", errors.New("no specification was approved on this branch")
	}
	if !ok {
		return "", errors.New("the service's tool did not print its rules")
	}
	was, now := store.Text(r), approval.Text(text)
	changed := was.Sums().Against(now.Sums())
	if len(changed) == 0 {
		return fmt.Sprintf("Nothing changed since the approval of %s.\n", day(r.Approved.At)), nil
	}
	diff, err := approval.Diff(was, now)
	return fmt.Sprintf("Changed since the approval of %s: %s.\n\n%s", day(r.Approved.At), list(changed), diff), err
}

func (h hook) command(name, svc string) string {
	return fmt.Sprintf("%s %s %s", quoted(h.self), name, quoted(svc))
}

func quoted(s string) string {
	if !unsafePath.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func day(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

func named(files []string) string {
	if len(files) == 0 {
		return ""
	}
	return " (" + list(files) + ")"
}

const shown = 8

func list(files []string) string {
	if len(files) > shown {
		return fmt.Sprintf("%s and %d more", strings.Join(files[:shown], ", "), len(files)-shown)
	}
	return strings.Join(files, ", ")
}
