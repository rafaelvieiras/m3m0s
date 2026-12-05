package main

import "testing"

// The capture hook derives the domain from the working directory (#54). A
// worktree instance must scope to its project, and the instance name must
// survive as provenance instead of becoming a project of its own.
func TestHookDomainFromCwdWorktree(t *testing.T) {
	t.Setenv("M3M0S_HOOK_DOMAIN", "")

	got := hookDomainFromCwd("/home/u/worktrees/acme/pi-worktree-52f2bd17-81e9-4adf-bebf-aca4255d79f1-s0-0")
	if got.Domain != "code:acme" {
		t.Fatalf("Domain = %q, want code:acme", got.Domain)
	}
	if got.Origin != "code:pi-worktree-52f2bd17-81e9-4adf-bebf-aca4255d79f1-s0-0" {
		t.Fatalf("Origin = %q, want the worktree instance domain", got.Origin)
	}
}

func TestHookDomainFromCwdPlainRepo(t *testing.T) {
	t.Setenv("M3M0S_HOOK_DOMAIN", "")

	got := hookDomainFromCwd("/home/u/repos/Acme API")
	if got.Domain != "code:acme-api" {
		t.Fatalf("Domain = %q, want code:acme-api", got.Domain)
	}
	if got.Origin != "" {
		t.Fatalf("Origin = %q, want empty when the cwd is the project itself", got.Origin)
	}
}

func TestHookDomainFromCwdExplicitOverride(t *testing.T) {
	t.Setenv("M3M0S_HOOK_DOMAIN", "personal:routines")

	got := hookDomainFromCwd("/home/u/worktrees/acme/pi-worktree-x-s0-0")
	if got.Domain != "personal:routines" || got.Origin != "" {
		t.Fatalf("got %+v, want the override and no origin", got)
	}
}

// A subagent that runs in a scratch directory (agent-<hash>) has no project in
// its path. The capture lands in the "agent" bucket and keeps the directory
// name in origin_domain, instead of creating a new domain per run.
func TestHookDomainFromCwdScratchAgentDir(t *testing.T) {
	t.Setenv("M3M0S_HOOK_DOMAIN", "")

	got := hookDomainFromCwd("/tmp/agent-ac13704f4d577a4e0")
	if got.Domain != "code:agent" {
		t.Fatalf("Domain = %q, want code:agent", got.Domain)
	}
	if got.Origin != "code:agent-ac13704f4d577a4e0" {
		t.Fatalf("Origin = %q, want the scratch directory", got.Origin)
	}
}
