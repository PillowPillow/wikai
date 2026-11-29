package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PillowPillow/wikai/internal/testrepo"
)

func runHook(t *testing.T, dir, stdin string, env map[string]string) (code int, out, errOut string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code = Execute([]string{"guard", "hook"}, Env{
		Dir:    dir,
		Stdin:  strings.NewReader(stdin),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(k string) string { return env[k] },
		Now:    func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) },
	})
	return code, stdout.String(), stderr.String()
}

func guardVault(t *testing.T) string {
	t.Helper()
	cfg, err := os.ReadFile(filepath.Join("..", "config", "testdata", "brain.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return testrepo.New(t, map[string]string{
		"wikai.yaml":            string(cfg),
		"CLAUDE.md":             "# rules\n",
		"10-raw/web/a.md":       "a\n",
		"_meta/manifest.jsonl":  "L1\n",
		"20-wiki/concepts/A.md": "A\n",
	})
}

func editEvent(file, cwd string) string {
	return fmt.Sprintf(`{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":{"file_path":%q},"cwd":%q}`, file, cwd)
}

func TestHookCLI(t *testing.T) {
	vault := guardVault(t)
	elsewhere := t.TempDir()
	claude := filepath.Join(vault, "CLAUDE.md")
	cases := []struct {
		name, dir, stdin string
		env              map[string]string
		code             int
		errOut           string
	}{
		{"protected", vault, editEvent(claude, vault), nil, 2, "CLAUDE.md: protected path, propose the change to the human\n"},
		{"case variant of a missing protected file", vault, editEvent(filepath.Join(vault, "Agents.MD"), vault), nil, 2, "Agents.MD: protected path, propose the change to the human\n"},
		{"allowed", vault, editEvent(filepath.Join(vault, "20-wiki/concepts/A.md"), vault), nil, 0, ""},
		{"not json", vault, "not json", nil, 2, "error: "},
		{"json null", vault, "null", nil, 2, "error: "},
		{"json array", vault, "[]", nil, 2, "error: "},
		{"trailing garbage", vault, editEvent(claude, vault) + "x", nil, 2, "error: "},
		{"wrong field type", vault, `{"tool_input":{"file_path":3}}`, nil, 2, "error: "},
		{"no wikai.yaml", elsewhere, editEvent(filepath.Join(elsewhere, "CLAUDE.md"), elsewhere), nil, 0, ""},
		{"project dir", elsewhere, editEvent(claude, elsewhere), map[string]string{"CLAUDE_PROJECT_DIR": vault}, 2, "CLAUDE.md: protected path, propose the change to the human\n"},
		{"event cwd", elsewhere, editEvent(claude, vault), nil, 2, "CLAUDE.md: protected"},
		{"no cwd uses the start folder", vault, `{"tool_name":"Edit","tool_input":{"file_path":"CLAUDE.md"}}`, nil, 2, "CLAUDE.md: protected"},
		{"no target", vault, `{"tool_name":"Edit","tool_input":{},"cwd":"` + vault + `"}`, nil, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runHook(t, c.dir, c.stdin, c.env)
			exact := strings.HasSuffix(c.errOut, "\n") && errOut != c.errOut
			if code != c.code || out != "" || exact || !strings.HasPrefix(errOut, c.errOut) || (c.errOut == "") != (errOut == "") {
				t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
			}
		})
	}
}

func TestHookCLILetsTheWriteThroughWhenWikaiYamlDoesNotLoad(t *testing.T) {
	broken := t.TempDir()
	testrepo.Write(t, broken, map[string]string{"wikai.yaml": "version: 1\ncolour: blue\n"})
	vault := guardVault(t)
	testrepo.Write(t, vault, map[string]string{"10-raw/web/wikai.yaml": "version: [\n"})
	cases := []struct {
		name, project, file string
		code                int
		errOut, warn        string
	}{
		{"unknown key", broken, filepath.Join(broken, "x.md"), 0, "", "field colour not found"},
		{"outside the broken base", broken, filepath.Join(t.TempDir(), "y.md"), 0, "", "field colour not found"},
		{"a sound base above the broken one still denies", filepath.Join(vault, "10-raw", "web"), filepath.Join(vault, "10-raw", "web", "a.md"), 2, "10-raw/web/a.md: frozen file, existing files are never modified\n", ""},
		{"the .git rule still holds", broken, filepath.Join(broken, ".git", "config"), 2, ".git/config: protected path, propose the change to the human\n", ""},
		{"the broken wikai.yaml stays protected", broken, filepath.Join(broken, "wikai.yaml"), 2, "wikai.yaml: protected path, propose the change to the human\n", ""},
		{"the .claude folder stays protected", broken, filepath.Join(broken, ".claude", "settings.json"), 2, ".claude/settings.json: protected path, propose the change to the human\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runHook(t, c.project, editEvent(c.file, c.project), map[string]string{"CLAUDE_PROJECT_DIR": c.project})
			if code != c.code || errOut != c.errOut {
				t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
			}
			if c.warn == "" {
				if out != "" {
					t.Fatalf("out=%q", out)
				}
				return
			}
			var msg struct {
				SystemMessage string `json:"systemMessage"`
			}
			if err := json.Unmarshal([]byte(out), &msg); err != nil {
				t.Fatalf("stdout is not one JSON object: %q", out)
			}
			for _, want := range []string{"wikai guard is off", "wikai.yaml", c.warn} {
				if !strings.Contains(msg.SystemMessage, want) {
					t.Fatalf("systemMessage %q lacks %q", msg.SystemMessage, want)
				}
			}
		})
	}
}

func TestHookCLIGuardsEveryBaseOnThePath(t *testing.T) {
	const frozen = "10-raw/web/a.md: frozen file, existing files are never modified\n"
	const permissive = "version: 1\nroot: kb\ntypes:\n  note:\n    folders: [notes]\n"
	brain, err := os.ReadFile(filepath.Join("..", "config", "testdata", "brain.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	vault := guardVault(t)
	target := filepath.Join(vault, "10-raw", "web", "a.md")
	other := testrepo.New(t, map[string]string{"wikai.yaml": permissive, "kb/notes/n.md": "n\n"})
	if err := os.Symlink(filepath.Join(vault, "10-raw", "web"), filepath.Join(other, "web")); err != nil {
		t.Fatal(err)
	}
	outer := t.TempDir()
	testrepo.Write(t, outer, map[string]string{"wiki/wikai.yaml": string(brain), "wiki/10-raw/web/a.md": "a\n"})
	shadowed := guardVault(t)
	testrepo.Write(t, shadowed, map[string]string{"10-raw/wikai.yaml": permissive})
	plain := t.TempDir()
	cases := []struct {
		name, project, file string
		code                int
		errOut              string
	}{
		{"sibling base", other, target, 2, frozen},
		{"symlink into a sibling base", other, filepath.Join(other, "web", "a.md"), 2, frozen},
		{"nested base below the project", outer, filepath.Join(outer, "wiki", "10-raw", "web", "a.md"), 2, frozen},
		{"base shadowed by a nested wikai.yaml", filepath.Join(shadowed, "10-raw"), filepath.Join(shadowed, "10-raw", "web", "a.md"), 2, frozen},
		{"no base on the path", other, filepath.Join(plain, "a.md"), 0, ""},
		{"allowed in the project base", other, filepath.Join(other, "kb", "notes", "n.md"), 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runHook(t, c.project, editEvent(c.file, c.project), map[string]string{"CLAUDE_PROJECT_DIR": c.project})
			if code != c.code || out != "" || errOut != c.errOut {
				t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
			}
		})
	}
}

func TestCommitCLI(t *testing.T) {
	vault := guardVault(t)
	code, out, errOut := run(t, vault, "guard", "commit", "--staged")
	if code != 0 || out != "guard: OK\n" || errOut != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	testrepo.Write(t, vault, map[string]string{"10-raw/web/a.md": "a2\n", "_meta/manifest.jsonl": "X\n"})
	testrepo.Git(t, vault, "add", "-A")
	code, out, errOut = run(t, filepath.Join(vault, "20-wiki"), "guard", "commit", "--staged")
	want := "guard: changes refused\nM 10-raw/web/a.md: frozen file\nM _meta/manifest.jsonl: append-only file: existing lines changed\n"
	if code != 1 || out != "" || errOut != want {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	testrepo.Git(t, vault, "commit", "-q", "-m", "change")
	code, _, errOut = run(t, vault, "guard", "commit", "HEAD~1", "HEAD")
	if code != 1 || errOut != want {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	code, out, _ = run(t, vault, "guard", "commit", "HEAD", "HEAD")
	if code != 0 || out != "guard: OK\n" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCommitCLIUsage(t *testing.T) {
	vault := guardVault(t)
	for _, args := range [][]string{
		{"guard", "commit"}, {"guard", "commit", "--staged", "a", "b"}, {"guard", "commit", "HEAD"},
		{"guard", "commit", "HEAD", "nope"}, {"guard", "commit", "--staged", "--agent", "x"},
	} {
		code, out, errOut := run(t, vault, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errOut, "error: ") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
	code, _, errOut := run(t, t.TempDir(), "guard", "commit", "--staged")
	if code != 2 || !strings.Contains(errOut, "no wikai.yaml") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	broken := testrepo.New(t, map[string]string{"wikai.yaml": "version: 1\ncolour: blue\n"})
	code, _, errOut = run(t, broken, "guard", "commit", "--staged")
	if code != 2 || !strings.Contains(errOut, "field colour not found") {
		t.Fatalf("a commit with a broken wikai.yaml must be refused: code=%d err=%q", code, errOut)
	}
}
