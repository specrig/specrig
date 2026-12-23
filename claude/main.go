// Command specrig-hook is the Claude Code side of Rule #11's modes. It keeps
// which mode the human switched the services to, per session, and checks every
// edit against each service's rules, which the tool its marker names prints — so
// the rules come from the tool version the service depends on. What the human
// approved it keeps past the session.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/specrig/specrig/service"
)

type input struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Prompt    string `json:"prompt"`
	// What a turn ended with, for Stop.
	LastMessage string `json:"last_assistant_message"`
	ToolInput   struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
}

func main() {
	h := hook{data: dataDir(), run: service.Tool, scratch: temporaryDirs(), self: self(), now: time.Now}
	if len(os.Args) == 3 && (os.Args[1] == "changes" || os.Args[1] == "handover") {
		out, err := h.asked(os.Args[1], os.Args[2])
		fmt.Print(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 2 {
		// Not 2: for PreToolUse that exit code would block the edit.
		fmt.Fprintln(os.Stderr, "usage: specrig-hook session-start|prompt|edit|stop, or changes|handover <service>")
		os.Exit(1)
	}
	var in input
	_ = json.NewDecoder(os.Stdin).Decode(&in)

	switch os.Args[1] {
	case "session-start":
		fmt.Print(h.sessionStart(in))
	case "prompt":
		fmt.Print(h.prompt(in))
	case "edit":
		if out := h.edit(in); out != nil {
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(out)
		}
	case "stop":
		h.stop(in)
	}
}

// On macOS /tmp is a link to /private/tmp and TMPDIR sits under /var, a link
// to /private/var, so each is kept as written and as resolved.
func temporaryDirs() []string {
	var dirs []string
	for _, d := range []string{os.TempDir(), "/tmp"} {
		for _, form := range []string{filepath.Clean(d), service.Resolve(d)} {
			if !slices.Contains(dirs, form) {
				dirs = append(dirs, form)
			}
		}
	}
	return dirs
}

func dataDir() string {
	if dir := os.Getenv("CLAUDE_PLUGIN_DATA"); dir != "" {
		return dir
	}
	// An agent runs it by the path a hook gave, with no such variable.
	return filepath.Dir(self())
}

func self() string {
	path, err := os.Executable()
	if err != nil {
		return "specrig-hook"
	}
	return path
}
