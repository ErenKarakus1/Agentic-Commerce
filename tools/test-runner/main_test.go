package main

import (
	"os"
	"path/filepath"
	"strings"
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

func TestE2ERedisCleanupIncludesPaymentReservations(t *testing.T) {
	query := e2eRedisKeysCleanupQuery("22222222-2222-4222-8222-222222222222")
	if !strings.Contains(query, "'payment:reservation:' || idempotency_key::text") || !strings.Contains(query, "'payment:reservation:' || payment_reference::text") || !strings.Contains(query, "idempotency_key IS NOT NULL") {
		t.Fatalf("E2E Redis cleanup query does not include purchase and schedule reservations: %s", query)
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
