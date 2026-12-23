package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const feature = "tests/feature/pay.feature"

// approved is the fixture in a repository, with its clock in the test's hands and one
// case approved in session s1.
func approved(t *testing.T) (*fixture, *time.Time) {
	t.Helper()
	f, at := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.write(t, f.svc, feature, "Scenario: pay\n  Then paid\n")
	f.stop("s1", "Two cases, both red.")
	if out := f.prompt("/specrig:redgreen"); !strings.Contains(out, "This switch is the approval of the specification handed over in spec mode ("+feature+").") {
		t.Fatalf("the approval:\n%s", out)
	}
	return f, at
}

func repository(t *testing.T) (*fixture, *time.Time) {
	t.Helper()
	f := newFixture(t)
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)
	f.h.now, f.h.self = func() time.Time { return at }, "/data/specrig-hook"
	f.git(t, f.root, "init", "-q", "-b", "main")
	f.commit(t)
	return f, &at
}

func (f *fixture) git(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (f *fixture) commit(t *testing.T) {
	t.Helper()
	f.git(t, f.root, "add", "-A")
	f.git(t, f.root, "commit", "-q", "-m", "x")
}

func (f *fixture) write(t *testing.T, svc, name, body string) {
	t.Helper()
	file := filepath.Join(svc, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) says(session, text string) string {
	return f.h.prompt(input{SessionID: session, Cwd: f.root, Prompt: text})
}

func (f *fixture) starts(session, cwd string) string {
	return f.h.sessionStart(input{SessionID: session, Cwd: cwd})
}

func (f *fixture) stop(session, message string) {
	f.h.stop(input{SessionID: session, Cwd: f.root, LastMessage: message})
}

func expect(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(out, part) {
			t.Errorf("no %q in:\n%s", part, out)
		}
	}
}

func TestAnotherSessionGoesOnFromTheApproval(t *testing.T) {
	f, _ := approved(t)

	for _, cwd := range []string{f.root, f.svc} {
		expect(t, f.starts("s2", cwd), "the specification approved on 2026-12-23 10:00 ("+feature+"), unchanged since. Where the human's task is that one, go on from step 3",
			"`/data/specrig-hook handover "+f.svc+"`")
	}
	expect(t, f.says("s2", "/specrig:redgreen ./services/kostej"), "This switch is not a new approval. The specification approved on 2026-12-23 10:00", "stands, unchanged:")
	if out, err := f.h.asked("handover", f.svc); err != nil || out != "Two cases, both red.\n" {
		t.Errorf("handover %q, %v", out, err)
	}
	if out := f.starts("s2", filepath.Join(f.root, "services", "shark")); strings.Contains(out, "kostej: ") {
		t.Errorf("a service the session is not on:\n%s", out)
	}
}

func TestTheApprovalMayBeGivenInAnotherSession(t *testing.T) {
	f, _ := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.write(t, f.svc, feature, "Scenario: pay\n")
	if out := f.starts("s2", f.root); strings.Contains(out, "waits") {
		t.Errorf("before the hand-over:\n%s", out)
	}
	f.stop("s1", "One case, red.")

	expect(t, f.starts("s2", f.root), "waits for the human's approval, which /specrig:redgreen ./services/kostej gives")
	expect(t, f.says("s2", "/specrig:redgreen ./services/kostej"), "This switch is the approval", "("+feature+")", "handed over in another session")
	expect(t, f.starts("s3", f.root), "go on from step 3")
}

func TestASwitchThatIsNoApprovalLeavesTheDraftWaiting(t *testing.T) {
	f, _ := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.stop("s1", "One case, red.")
	f.prompt("/specrig:platform")

	expect(t, f.prompt("/specrig:redgreen"), "This switch is not an approval")
	expect(t, f.starts("s2", f.root), "waits for the human's approval")

	f.prompt("/specrig:auto")
	if out := f.starts("s2", f.root); strings.Contains(out, "waits") {
		t.Errorf("auto mode needs no approval:\n%s", out)
	}
}

func TestAnApprovalOfNothingWrittenIsNoTask(t *testing.T) {
	f, _ := repository(t)
	f.prompt("/specrig:spec ./services/kostej")
	f.prompt("/specrig:redgreen")

	if out := f.starts("s2", f.root); strings.Contains(out, "kostej: ") {
		t.Errorf("context:\n%s", out)
	}
}

func TestTheNextHandOverLeadsWithWhatChanged(t *testing.T) {
	f, _ := approved(t)
	expect(t, f.prompt("/specrig:spec"), "The human last approved this specification on 2026-12-23 10:00", "`/data/specrig-hook changes "+f.svc+"`")
	if out, err := f.h.asked("changes", f.svc); err != nil || out != "Nothing changed since the approval of 2026-12-23 10:00.\n" {
		t.Errorf("changes %q, %v", out, err)
	}

	f.write(t, f.svc, feature, "Scenario: pay\n  Then paid once\n")
	f.write(t, f.svc, "tests/feature/возврат.feature", "Scenario: refund\n")
	f.write(t, f.svc, "tests/rules.md", "# Rules\n")
	f.write(t, f.svc, "tests/steps/pay.go", "package steps\n")

	out, err := f.h.asked("changes", f.svc)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, out, "Changed since the approval of 2026-12-23 10:00: tests/feature/pay.feature, tests/feature/возврат.feature, tests/rules.md.",
		"-  Then paid\n+  Then paid once\n", "+++ now/tests/feature/возврат.feature")
	if strings.Contains(out, "steps") {
		t.Errorf("a step is not the specification:\n%s", out)
	}
}

func TestACorrectionKeepsWhatTheFirstApprovalWasGivenFor(t *testing.T) {
	f, _ := approved(t)
	f.prompt("/specrig:spec")
	f.write(t, f.svc, "tests/feature/refund.feature", "Scenario: refund\n")
	f.stop("s1", "A refund too.")

	expect(t, f.prompt("/specrig:redgreen"), "("+feature+", tests/feature/refund.feature)")
	if out, _ := f.h.asked("handover", f.svc); out != "Two cases, both red.\n\n---\n\nA refund too.\n" {
		t.Errorf("handover %q", out)
	}
}

func TestAChangePastTheGuardIsNamedToTheNextSession(t *testing.T) {
	f, _ := approved(t)
	f.write(t, f.svc, feature, "Scenario: pay\n")

	expect(t, f.starts("s2", f.root), feature+" changed since. Where")
	expect(t, f.says("s2", "/specrig:redgreen ./services/kostej"), "stands, though "+feature+" changed since")
}

func TestOnlyWhatIsSaidInSpecModeIsHandedOver(t *testing.T) {
	f, _ := approved(t)
	f.stop("s1", "All green.")
	if out, _ := f.h.asked("handover", f.svc); out != "Two cases, both red.\n" {
		t.Errorf("handover %q", out)
	}
}

func TestAnApprovalFollowsItsFilesToAnotherBranch(t *testing.T) {
	f, _ := approved(t)
	f.commit(t)
	worktree := filepath.Join(t.TempDir(), "impl")
	f.git(t, f.root, "worktree", "add", "-q", "-b", "impl", worktree)
	svc := filepath.Join(worktree, "services", "kostej")
	f.rules[resolved(t, svc)] = f.rules[f.svc]
	f.write(t, svc, "tests/feature/other.feature", "Scenario: somebody else's\n")

	expect(t, f.starts("s2", worktree), "services/kostej: the specification approved on 2026-12-23 10:00 ("+feature+"), unchanged since. Where")
	if out, err := f.h.asked("handover", svc); err != nil || out != "Two cases, both red.\n" {
		t.Errorf("handover %q, %v", out, err)
	}
	out := f.h.prompt(input{SessionID: "s2", Cwd: worktree, Prompt: "/specrig:redgreen ./services/kostej"})
	expect(t, out, "This switch is not a new approval", "stands, unchanged:")

	f.write(t, svc, feature, "Scenario: pay\n")
	out, err := f.h.asked("changes", svc)
	if err != nil || !strings.HasPrefix(out, "Changed since the approval of 2026-12-23 10:00: "+feature+".\n") {
		t.Errorf("changes %q, %v", out, err)
	}
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnApprovalWhoseFilesDifferIsAnotherBranchs(t *testing.T) {
	f, _ := approved(t)
	f.git(t, f.root, "checkout", "-q", "-b", "other")
	f.write(t, f.svc, feature, "Scenario: something else\n")

	if out := f.starts("s2", f.root); strings.Contains(out, "kostej: ") {
		t.Errorf("context:\n%s", out)
	}
	expect(t, f.says("s2", "/specrig:redgreen ./services/kostej"), "This switch is not an approval")
}

func TestAnOldApprovalIsOnlyWhatTheHumanHasRead(t *testing.T) {
	f, at := approved(t)
	*at = at.AddDate(0, 1, 0)

	if out := f.starts("s2", f.root); strings.Contains(out, "kostej: ") {
		t.Errorf("context:\n%s", out)
	}
	expect(t, f.says("s2", "/specrig:redgreen ./services/kostej"), "This switch is not an approval")
	expect(t, f.says("s2", "/specrig:spec ./services/kostej"), "The human last approved this specification on 2026-12-23 10:00")
}

func TestOutsideARepositoryTheApprovalIsThePaths(t *testing.T) {
	f := newFixture(t)
	f.h.now = func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local) }
	f.prompt("/specrig:spec ./services/kostej")
	f.write(t, f.svc, feature, "Scenario: pay\n")
	f.stop("s1", "One case.")
	f.prompt("/specrig:redgreen")

	expect(t, f.starts("s2", f.root), "services/kostej: the specification approved on 2026-12-23 10:00 ("+feature+")")
}

func TestAServiceWithNoRulesKeepsNoApproval(t *testing.T) {
	f, _ := repository(t)
	f.rules[f.svc] = ""
	f.prompt("/specrig:spec ./services/kostej")
	f.stop("s1", "x")
	if _, err := os.Stat(filepath.Join(f.h.data, "approvals")); err == nil {
		t.Error("something was kept")
	}
}
