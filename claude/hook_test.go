package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/specrig/specrig/service"
)

const (
	steps  = `{"name":"steps","paths":["tests/steps/"],"grant":["platform"]}`
	csproj = `{"name":"csproj","paths":["tests/Specs.csproj"],"modes":["platform"],"grant":["redgreen"]}`
	events = `{"name":"events","paths":["../../shared/api/events/"],"modes":["spec","platform"]}`
)

func rules(areas ...string) string {
	return `{"specrig":"rules/1","modes":[` +
		`{"name":"spec","opens":["cases"],"allows":"the cases","brief":"Write the cases, stop."},` +
		`{"name":"redgreen","opens":["tests","production"],"allows":"the steps and the code","brief":"Make them green, stop."},` +
		`{"name":"platform","opens":["platform","production"],"allows":"the harness","brief":"Change the harness, stop."},` +
		`{"name":"auto","opens":["cases","tests","production"],"includes":["spec","redgreen"],"offered":false,"allows":"both","brief":"The whole cycle, stop."}],` +
		`"classes":[{"name":"platform","patterns":["specrig.yaml","tests/internal/"]},{"name":"cases","patterns":["tests/feature/**/*.feature"]},` +
		`{"name":"tests","patterns":["tests/"]},{"name":"production"}],` +
		`"areas":[` + strings.Join(areas, ",") + `]}`
}

// A monorepo with two services, and a stand-in for their tools that prints the
// rules of each, none for a tool that has none, and records whose it was asked.
type fixture struct {
	root, svc, other string
	h                hook
	rules            map[string]string
	asked            []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{root: service.Resolve(root)}
	for _, name := range []string{"kostej", "shark"} {
		dir := filepath.Join(root, "services", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "specrig.yaml"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.svc = service.Resolve(filepath.Join(root, "services", "kostej"))
	f.other = service.Resolve(filepath.Join(root, "services", "shark"))
	f.rules = map[string]string{f.svc: rules(steps, csproj), f.other: rules(steps, csproj)}
	f.h = hook{data: t.TempDir(), now: time.Now, run: func(dir string) (string, error) {
		f.asked = append(f.asked, dir)
		if f.rules[dir] == "" {
			return `Unknown command "rules"`, errors.New("exit status 1")
		}
		return f.rules[dir], nil
	}}
	return f
}

func (f *fixture) prompt(text string) string {
	return f.h.prompt(input{SessionID: "s1", Cwd: f.root, Prompt: text})
}

func (f *fixture) edit(path string) *decision {
	in := input{SessionID: "s1", Cwd: f.root}
	in.ToolInput.FilePath = path
	return f.h.edit(in)
}

func refusal(d *decision) string {
	if d == nil || d.HookSpecificOutput == nil || d.HookSpecificOutput.PermissionDecision != "deny" {
		return ""
	}
	return d.HookSpecificOutput.PermissionDecisionReason
}

func TestPromptSwitchesTheServiceNamedByItsPath(t *testing.T) {
	f := newFixture(t)
	out := f.prompt("/specrig:spec ./services/kostej PROJ-1 fix the layout")

	st := f.h.load("s1")
	if st.Mode != "spec" || st.modeOf(f.svc) != "spec" || st.modeOf(f.other) != unswitched {
		t.Errorf("state %+v", st)
	}
	if !strings.Contains(out, "switched to spec mode, for services/kostej") ||
		!strings.Contains(out, "Mode: spec\nWrite the cases, stop.\nMay be edited: the cases.") {
		t.Errorf("context:\n%s", out)
	}
}

func TestASwitchNamesWhereTheServicesStepsAre(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.svc, "specrig"), 0o755); err != nil {
		t.Fatal(err)
	}

	out := f.prompt("/specrig:spec ./services/kostej ./services/shark")

	if !strings.Contains(out, "May be edited: the cases.\nThe files the mode names are in services/kostej/specrig/.") ||
		strings.Contains(out, "services/shark/specrig") {
		t.Errorf("context:\n%s", out)
	}
}

func TestAnAuditNamesEachServicesAuditAndChangesNoMode(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.svc, "specrig"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.svc, "specrig", "audit.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.prompt("/specrig:spec ./services/shark")

	out := f.prompt("/specrig:audit ./services/kostej ./services/shark the packing feature")

	if !strings.Contains(out, "services/kostej: work as services/kostej/specrig/audit.md says.") ||
		!strings.Contains(out, "services/shark has no specrig/audit.md") {
		t.Errorf("context:\n%s", out)
	}
	if st := f.h.load("s1"); st.Mode != "spec" || st.modeOf(f.other) != "spec" || st.modeOf(f.svc) != unswitched {
		t.Errorf("state %+v", st)
	}
	if len(f.asked) != 1 {
		t.Errorf("asked %v", f.asked)
	}
}

// No layout of a repository is assumed, so a bare name is the task's text even
// when a service directory carries it.
func TestPromptTakesAServiceOnlyByItsPath(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec kostej")
	if st := f.h.load("s1"); st.Mode != "" {
		t.Errorf("a bare name switched %+v", st)
	}
}

func TestPromptLeavesOtherTextAlone(t *testing.T) {
	f := newFixture(t)
	for _, text := range []string{"please fix specrig.yaml", "/other:spec ./services/kostej"} {
		if out := f.prompt(text); out != "" || len(f.asked) != 0 {
			t.Errorf("%q produced %q and asked %v", text, out, f.asked)
		}
	}
}

func TestPromptWithNoServiceSwitchesNothing(t *testing.T) {
	f := newFixture(t)
	out := f.prompt("/specrig:spec")
	if !strings.Contains(out, "Nothing was switched") || f.h.load("s1").Mode != "" {
		t.Errorf("context %q, state %+v", out, f.h.load("s1"))
	}
}

func TestACommandWithoutAPathActsOnTheServicesNamedBefore(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/kostej ./services/shark")
	f.prompt("/specrig:redgreen")
	st := f.h.load("s1")
	if st.modeOf(f.svc) != "redgreen" || st.modeOf(f.other) != "redgreen" {
		t.Errorf("state %+v", st)
	}
}

func TestNamingFewerServicesResetsTheRest(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/kostej ./services/shark")
	f.prompt("/specrig:redgreen ./services/kostej")
	st := f.h.load("s1")
	if st.modeOf(f.svc) != "redgreen" || st.modeOf(f.other) != unswitched {
		t.Errorf("state %+v", st)
	}
}

func TestEditIsCheckedInTheSessionsMode(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/shark")

	if d := f.edit(filepath.Join(f.other, "tests", "feature", "pay.feature")); d != nil {
		t.Errorf("a case: %+v", d)
	}
	if reason := refusal(f.edit(filepath.Join(f.other, "specrig.yaml"))); reason != "spec mode does not allow specrig.yaml; platform mode does — "+
		"stop and ask the human for it. The human switches with /specrig:<mode> ./services/shark." {
		t.Errorf("the marker: %q", reason)
	}
	if len(f.asked) != 1 {
		t.Errorf("asked %v", f.asked)
	}
}

// While a task is on, a service it does not name is closed whole — a grant or a
// platform mode for one service reaches no other.
func TestAServiceOutsideTheTaskIsClosed(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:platform ./services/kostej")
	f.prompt("/specrig:allow steps")
	if d := f.edit(filepath.Join(f.svc, "tests", "steps", "pay.go")); d != nil {
		t.Fatalf("a step on the grant: %+v", d)
	}

	if reason := refusal(f.edit(filepath.Join(f.other, "tests", "steps", "pay.go"))); !strings.Contains(reason, "services/shark is not in this task") {
		t.Errorf("reason = %q", reason)
	}
	if slices.Contains(f.asked, f.other) {
		t.Errorf("asked %v", f.asked)
	}
}

// An agent staging a commit copies files, a marker among them, into its
// scratchpad; that copy is not a service anyone reviews.
func TestACopyInATemporaryDirectoryIsNotChecked(t *testing.T) {
	f := newFixture(t)
	scratch := t.TempDir()
	copied := filepath.Join(scratch, "commit", "services", "dungeon")
	if err := os.MkdirAll(copied, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copied, "specrig.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.h.scratch = []string{service.Resolve(scratch)}
	f.prompt("/specrig:redgreen ./services/kostej")

	if d := f.edit(filepath.Join(copied, "Makefile")); d != nil || len(f.asked) != 1 {
		t.Errorf("decision %+v, asked %v", d, f.asked)
	}
}

func TestWithNoModeSwitchedEveryServiceIsInRedgreen(t *testing.T) {
	f := newFixture(t)
	if d := f.edit(filepath.Join(f.other, "src", "Orders.cs")); d != nil {
		t.Errorf("the code: %+v", d)
	}
	if reason := refusal(f.edit(filepath.Join(f.other, "tests", "feature", "pay.feature"))); !strings.HasPrefix(reason, "redgreen mode does not allow") {
		t.Errorf("a case: %q", reason)
	}
}

func TestDotDotDotNamesEveryServiceBelow(t *testing.T) {
	for _, arg := range []string{"./...", "./services/...", "services/..."} {
		t.Run(arg, func(t *testing.T) {
			f := newFixture(t)
			f.prompt("/specrig:platform " + arg)
			st := f.h.load("s1")
			if st.modeOf(f.svc) != "platform" || st.modeOf(f.other) != "platform" {
				t.Errorf("state %+v", st)
			}
		})
	}
}

// Even with a task already on, a selection that finds nothing says so rather than
// falling back to the task's services.
func TestDotDotDotBelowNoServiceSwitchesNothing(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/kostej")
	if err := os.MkdirAll(filepath.Join(f.root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := f.prompt("/specrig:platform ./docs/...")
	if !strings.Contains(out, "names no service") || f.h.load("s1").Mode != "spec" {
		t.Errorf("context %q, state %+v", out, f.h.load("s1"))
	}
}

func TestAGrantOpensItsAreaUntilTheModeChanges(t *testing.T) {
	f := newFixture(t)
	project := filepath.Join(f.other, "tests", "Specs.csproj")
	f.prompt("/specrig:redgreen ./services/shark")
	if reason := refusal(f.edit(project)); !strings.Contains(reason, "the csproj grant in redgreen mode") ||
		!strings.HasSuffix(reason, ", and grants with /specrig:allow <area>.") {
		t.Errorf("before the grant: %q", reason)
	}

	if out := f.prompt("/specrig:allow csproj"); !strings.Contains(out, "granted csproj") {
		t.Fatalf("allow: %q", out)
	}
	if d := f.edit(project); d != nil {
		t.Errorf("on the grant: %+v", d)
	}

	f.prompt("/specrig:spec")
	f.prompt("/specrig:redgreen")
	if refusal(f.edit(project)) == "" {
		t.Error("a grant outlived its mode")
	}
}

func TestAGrantTheRulesRejectIsNotKept(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/kostej")
	out := f.prompt("/specrig:allow csproj")
	if granted := f.h.load("s1").Granted; len(granted) != 0 || !strings.Contains(out, "not granted in spec mode") {
		t.Errorf("context %q, granted %v", out, granted)
	}
}

// A path in no service goes to every service the task names, and one that claims
// it decides.
func TestASharedPathIsAskedOfTheTasksServices(t *testing.T) {
	f := newFixture(t)
	f.rules[f.other] = rules(events)
	f.prompt("/specrig:redgreen ./services/kostej ./services/shark")

	reason := refusal(f.edit(filepath.Join(f.root, "shared", "api", "events", "price.go")))

	if !strings.Contains(reason, "spec mode, or platform mode does") {
		t.Errorf("reason = %q", reason)
	}
}

func TestASharedPathNoServiceClaimsIsNotChecked(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/kostej ./services/shark")
	if d := f.edit(filepath.Join(f.root, "docs", "readme.md")); d != nil {
		t.Errorf("decision = %+v", d)
	}
}

// A service whose tool has no rules, or that names none, must stay editable.
func TestAToolWithNoRulesIsWarnedAboutOnceAndNeverBlocks(t *testing.T) {
	f := newFixture(t)
	f.rules[f.other] = ""
	first := f.edit(filepath.Join(f.other, "specrig.yaml"))
	second := f.edit(filepath.Join(f.other, "specrig.yaml"))

	if first == nil || first.HookSpecificOutput != nil || !strings.Contains(first.SystemMessage, "no modes") {
		t.Errorf("first = %+v", first)
	}
	if second != nil {
		t.Errorf("second = %+v", second)
	}
}

// redgreen is also where every service is with no task, so its name alone does not
// tell the agent whether the specification was approved.
func TestSwitchingToRedgreenSaysWhetherItIsTheApproval(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:spec ./services/shark")
	if out := f.prompt("/specrig:redgreen"); !strings.Contains(out, "This switch is the approval") {
		t.Errorf("from spec mode:\n%s", out)
	}
	if out := f.prompt("/specrig:redgreen ./services/kostej"); !strings.Contains(out, "This switch is not an approval") {
		t.Errorf("with no task:\n%s", out)
	}
}

func TestSessionStartWithNoModeSaysNoTaskHasStarted(t *testing.T) {
	f := newFixture(t)
	if out := f.h.sessionStart(input{SessionID: "s1", Cwd: f.root}); !strings.Contains(out, "No mode is switched on: every service is in redgreen") {
		t.Errorf("context:\n%s", out)
	}
}

func TestSessionStartAnnouncesThePluginAndTheMode(t *testing.T) {
	f := newFixture(t)
	f.prompt("/specrig:redgreen ./services/kostej")
	out := f.h.sessionStart(input{SessionID: "s1", Cwd: f.root})
	if !strings.Contains(out, "specrig plugin active") || !strings.Contains(out, "redgreen, for services/kostej") {
		t.Errorf("context:\n%s", out)
	}
}
