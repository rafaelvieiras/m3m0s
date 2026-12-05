package project

import (
	"path/filepath"
	"regexp"
	"strings"
)

// worktreeInstance matches the directory names agent tools give to a
// disposable git worktree instance: pi-worktree-<uuid>-s0-0,
// agent-worktree-<id>, sub-worktree-1.
var worktreeInstance = regexp.MustCompile(`^(?:pi|agent|sub)-worktree-`)

// scratchAgent matches the working directory of an agent run that did not get
// a worktree, only a scratch directory named after the run: agent-<hash>,
// sub-<hash>. See WorktreeProject for what it costs if it is taken for a
// project name.
var scratchAgent = regexp.MustCompile(`^(agent|sub)-[0-9a-f]{8,}$`)

// tempRoots are the directories whose name says "scratch", so an agent-<hash>
// child of one of them has no project above it.
var tempRoots = map[string]bool{"tmp": true, "temp": true, "temporaryitems": true}

// worktreeParent is the directory that holds the instances of a project:
// <root>/worktrees/<project>/<instance>. Older layouts also use the singular.
var worktreeParents = map[string]bool{"worktrees": true, "worktree": true}

// WorktreeProject returns the project a working directory belongs to when the
// directory is a worktree instance instead of the repository itself, plus the
// instance directory name (kept for provenance).
//
// The bug this exists for (#54): a session running in
// <home>/worktrees/<project>/pi-worktree-<uuid>-s0-0 had its domain derived
// from filepath.Base(cwd), so every instance became its own project — 27
// phantom projects, 910 entries, in one real memory. The instance name carries
// nothing but a uuid, so the project can only be recovered from the path, and
// only where the path still has it (the write path); historical rows need an
// explicit remap.
//
// ok is false for a plain repository directory, for a directory that merely
// contains "worktree" in its name, and for a path that has no parent to fall
// back to.
func WorktreeProject(cwd string) (projectName, instance string, ok bool) {
	if strings.TrimSpace(cwd) == "" {
		return "", "", false
	}
	clean := filepath.Clean(cwd)
	if !filepath.IsAbs(clean) {
		// A relative path has no reliable parent: filepath.Base of "." is ".".
		if clean == "." || clean == string(filepath.Separator) {
			return "", "", false
		}
	}
	segments := strings.Split(strings.Trim(clean, string(filepath.Separator)), string(filepath.Separator))
	if len(segments) == 0 {
		return "", "", false
	}

	// Layout with an explicit worktrees/ parent wins: it names the project even
	// when the current directory is deeper inside the instance.
	for i := 0; i+1 < len(segments); i++ {
		if !worktreeParents[strings.ToLower(segments[i])] {
			continue
		}
		candidate := segments[i+1]
		if candidate == "" {
			continue
		}
		if i+2 < len(segments) {
			return candidate, segments[i+2], true
		}
		return candidate, candidate, true
	}

	// Fall back to the basename: <project>/<instance> where the instance is one
	// of the known disposable names. A directory that merely mentions
	// "worktree" (worktree-ideas) is not an instance.
	base := segments[len(segments)-1]
	lower := strings.ToLower(base)
	if m := scratchAgent.FindStringSubmatch(lower); m != nil {
		// <project>/agent-<hash> names the project in the parent. Under a scratch
		// root there is no project: the run is bucketed by its prefix, so the
		// memories stay searchable together instead of fragmenting into one
		// domain per run.
		if len(segments) < 2 {
			return m[1], base, true
		}
		parent := segments[len(segments)-2]
		if parent == "" || tempRoots[strings.ToLower(parent)] {
			return m[1], base, true
		}
		return parent, base, true
	}
	if !worktreeInstance.MatchString(lower) {
		return "", "", false
	}
	if len(segments) < 2 {
		return "", "", false // the instance is the root: no project to name
	}
	parent := segments[len(segments)-2]
	if parent == "" || worktreeParents[strings.ToLower(parent)] {
		// <root>/worktrees/pi-worktree-x: the parent is the container, not a project.
		return "", "", false
	}
	return parent, base, true
}
