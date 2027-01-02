package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateE2EAgentIdentity(t *testing.T) {
	root := t.TempDir()
	t.Setenv("E2E_AGENT_ID", "22222222-2222-4222-8222-222222222222")
	t.Setenv("AGENT_ID", "11111111-1111-4111-8111-111111111111")
	if err := validateE2EAgentIdentity(root); err != nil {
		t.Fatalf("distinct valid identities rejected: %v", err)
	}

	t.Setenv("E2E_AGENT_ID", "11111111-1111-4111-8111-111111111111")
	if err := validateE2EAgentIdentity(root); err == nil {
		t.Fatal("matching E2E and main Agent IDs were accepted")
	}

	t.Setenv("E2E_AGENT_ID", "not-a-uuid")
	if err := validateE2EAgentIdentity(root); err == nil {
		t.Fatal("invalid E2E Agent ID was accepted")
	}
}

func TestConfiguredValueReadsRepositoryEnv(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("E2E_AGENT_ID=22222222-2222-4222-8222-222222222222\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("E2E_AGENT_ID", "")
	if got := configuredValue(root, "E2E_AGENT_ID", "fallback"); got != "22222222-2222-4222-8222-222222222222" {
		t.Fatalf("configured E2E Agent ID = %q, want .env value", got)
	}
}
