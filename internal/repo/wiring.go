package repo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// hasHook reports whether a hook script already runs the kis check, whether
// kis is invoked by name or by absolute path.
func hasHook(script string) bool {
	return strings.Contains(script, "kis") && strings.Contains(script, " precommit")
}

// Binary returns how git should invoke kis: plain "kis" when that resolves to
// the running executable, otherwise its absolute path.
func Binary() string {
	exe, err := os.Executable()
	if err != nil {
		return "kis"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if lp, err := exec.LookPath("kis"); err == nil {
		if resolved, err := filepath.EvalSymlinks(lp); err == nil && resolved == exe {
			return "kis"
		}
	}
	return "'" + strings.ReplaceAll(filepath.ToSlash(exe), "'", `'\''`) + "'"
}

// ConfigureGit registers the kis filter and diff driver in .git/config.
func (r *Repo) ConfigureGit() error {
	bin := Binary()
	for _, kv := range [][2]string{
		{"filter.kis.process", bin + " filter-process"},
		{"filter.kis.clean", bin + " clean %f"},
		{"filter.kis.smudge", bin + " smudge %f"},
		{"filter.kis.required", "true"},
		{"diff.kis.textconv", bin + " textconv"},
		{"merge.kis.name", "kis: merge encrypted files as text"},
		{"merge.kis.driver", bin + " merge %O %A %B %L %P"},
	} {
		if _, err := r.Git("config", "--local", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) GitConfigured() bool {
	v, err := r.Git("config", "--local", "--get", "filter.kis.process")
	return err == nil && v != ""
}

// hooks are the git hooks that run `kis precommit`: pre-commit for commits,
// and pre-merge-commit for the commit git makes by itself when a merge has
// no conflict, which skips pre-commit and the clean filter (#8).
var hooks = []string{"pre-commit", "pre-merge-commit"}

func (r *Repo) hookPath(name string) (string, error) {
	p, err := r.Git("rev-parse", "--git-path", "hooks/"+name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Root, p)
	}
	return p, nil
}

// HookInstalled reports whether every kis hook runs the check.
func (r *Repo) HookInstalled() bool {
	for _, h := range hooks {
		p, err := r.hookPath(h)
		if err != nil {
			return false
		}
		data, err := os.ReadFile(p)
		if err != nil || !hasHook(string(data)) {
			return false
		}
	}
	return true
}

// InstallHook writes the pre-commit and pre-merge-commit safety checks. An
// existing hook is left alone and a warning describing the line to add is
// returned instead.
func (r *Repo) InstallHook() (warning string, err error) {
	line := Binary() + " precommit || exit 1"
	var warnings []string
	for _, h := range hooks {
		p, err := r.hookPath(h)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(p)
		if err == nil {
			if !hasHook(string(data)) {
				warnings = append(warnings, fmt.Sprintf("%s already exists; add this line to it so plaintext secrets are blocked:\n    %s", p, line))
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", err
		}
		script := "#!/bin/sh\n# Installed by kis: blocks commits that would store secrets in plaintext or with an old key.\n" + line + "\n"
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			return "", err
		}
	}
	return strings.Join(warnings, "\n"), nil
}
