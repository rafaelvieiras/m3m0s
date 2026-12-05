package project

import "testing"

// A worktree session runs in a disposable directory whose basename says
// nothing about the project (#54):
//
//	<home>/worktrees/<project>/pi-worktree-<uuid>-s0-0
//
// Using the basename as the domain created 27 phantom projects in production
// (910 entries, one per day). WorktreeProject recovers the real project from
// the path so the hook can scope captures correctly.
func TestWorktreeProject(t *testing.T) {
	cases := []struct {
		name     string
		cwd      string
		project  string
		instance string
		ok       bool
	}{
		{
			name:     "worktrees segment then instance",
			cwd:      "/home/u/worktrees/acme/pi-worktree-52f2bd17-81e9-4adf-bebf-aca4255d79f1-s0-0",
			project:  "acme",
			instance: "pi-worktree-52f2bd17-81e9-4adf-bebf-aca4255d79f1-s0-0",
			ok:       true,
		},
		{
			name:     "deeper inside the instance",
			cwd:      "/home/u/worktrees/acme/pi-worktree-52f2bd17-s0-0/internal/store",
			project:  "acme",
			instance: "pi-worktree-52f2bd17-s0-0",
			ok:       true,
		},
		{
			name:     "basename only, no worktrees segment",
			cwd:      "/home/u/repos/acme/agent-worktree-9b0c",
			project:  "acme",
			instance: "agent-worktree-9b0c",
			ok:       true,
		},
		{
			name:     "sub prefix",
			cwd:      "/srv/sub-worktree-1",
			project:  "srv",
			instance: "sub-worktree-1",
			ok:       true,
		},
		{
			name: "plain repository root is not a worktree",
			cwd:  "/home/u/repos/acme",
			ok:   false,
		},
		{
			name: "directory that merely mentions worktree",
			cwd:  "/home/u/notes/worktree-ideas",
			ok:   false,
		},
		{
			name: "worktree instance as the home directory",
			cwd:  "/pi-worktree-1",
			ok:   false,
		},
		{name: "empty", cwd: "", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotProject, gotInstance, ok := WorktreeProject(tc.cwd)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if gotProject != tc.project || gotInstance != tc.instance {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotProject, gotInstance, tc.project, tc.instance)
			}
		})
	}
}
