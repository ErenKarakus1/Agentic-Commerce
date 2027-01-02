package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	defaultAgentID    = "11111111-1111-4111-8111-111111111111"
	defaultE2EAgentID = "22222222-2222-4222-8222-222222222222"
)

func main() {
	e2e := flag.Bool("e2e", false, "build and start the E2E Compose stack, run tests, then remove all E2E data and the E2E Agent container")
	e2eCleanup := flag.Bool("e2e-cleanup", false, "remove E2E data and the E2E Agent container after an interrupted run")
	flag.Parse()

	root, err := findRepositoryRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *e2eCleanup {
		if err := cleanupE2E(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *e2e {
		if err := validateE2EAgentIdentity(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		command := exec.Command("docker", "compose", "--profile", "e2e", "up", "-d", "--build", "--wait", "--wait-timeout", "120")
		command.Dir = root
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		command.Stdin = os.Stdin
		if err := command.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "could not start E2E Compose stack: %v\n", err)
			os.Exit(1)
		}
	}

	testErr := runTests(root, *e2e)
	if *e2e {
		if err := cleanupE2E(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			if testErr == nil {
				os.Exit(1)
			}
		}
	}
	if testErr != nil {
		fmt.Fprintln(os.Stderr, testErr)
		os.Exit(1)
	}
}

func runTests(root string, e2e bool) error {
	modules := []string{
		"apps/ecommerce",
		"apps/payment-provider",
		"apps/agent",
		"tests/e2e",
	}

	for _, module := range modules {
		fmt.Printf("Testing %s\n", module)
		args := []string{"test"}
		if module == "tests/e2e" && e2e {
			args = append(args, "-v", "-count=1")
		}
		args = append(args, "./...")
		command := exec.Command("go", args...)
		command.Dir = filepath.Join(root, module)
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		command.Stdin = os.Stdin
		if module == "tests/e2e" && e2e {
			command.Env = setEnvironment("RUN_E2E", "1")
		}
		if err := command.Run(); err != nil {
			return fmt.Errorf("tests failed in %s: %w", module, err)
		}
	}
	return nil
}

func cleanupE2E(root string) error {
	command := exec.Command("docker", "compose", "--profile", "e2e", "rm", "--stop", "--force", "agent-e2e")
	command.Dir = root
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("could not remove E2E Agent container: %w", err)
	}
	if err := cleanupE2ERecords(root); err != nil {
		return fmt.Errorf("could not remove E2E data: %w", err)
	}
	return nil
}

func cleanupE2ERecords(root string) error {
	if err := validateE2EAgentIdentity(root); err != nil {
		return err
	}
	e2eAgentID := configuredValue(root, "E2E_AGENT_ID", defaultE2EAgentID)

	keys, err := runPostgres(root, "payment_provider", e2eRedisKeysCleanupQuery(e2eAgentID))
	if err != nil {
		return fmt.Errorf("list E2E Redis keys: %w", err)
	}
	for _, key := range strings.Split(keys, "\n") {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		command := exec.Command("docker", "compose", "exec", "-T", "redis", "redis-cli", "DEL", key)
		command.Dir = root
		if output, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("remove E2E Redis key: %w: %s", err, strings.TrimSpace(string(output)))
		}
	}

	if _, err := runPostgres(root, "payment_provider", "DELETE FROM payments WHERE agent_id = '"+e2eAgentID+"';\nDELETE FROM agent_tokens WHERE agent_id = '"+e2eAgentID+"';"); err != nil {
		return fmt.Errorf("remove E2E payments and tokens: %w", err)
	}
	if _, err := runPostgres(root, "agent", "DELETE FROM agent_purchase_history WHERE agent_id = '"+e2eAgentID+"';"); err != nil {
		return fmt.Errorf("remove E2E purchase history: %w", err)
	}
	ecommerceCleanup := `BEGIN;
DELETE FROM orders
WHERE id IN (
    SELECT DISTINCT oi.order_id
    FROM order_items oi
    JOIN products p ON p.id = oi.product_id
    LEFT JOIN shops s ON s.id = p.shop_id
    WHERE p.name LIKE 'E2E Test Pan %' OR s.name LIKE 'E2E Shop %'
);
DELETE FROM shops WHERE name LIKE 'E2E Shop %';
DELETE FROM products WHERE name LIKE 'E2E Test Pan %';
COMMIT;`
	if _, err := runPostgres(root, "ecommerce", ecommerceCleanup); err != nil {
		return fmt.Errorf("remove E2E shops, products, and orders: %w", err)
	}
	fmt.Println("Removed E2E container, catalog, orders, purchase history, payments, tokens, and Redis keys.")
	return nil
}

func e2eRedisKeysCleanupQuery(agentID string) string {
	return "SELECT 'payment:agent-token:' || token_hash FROM agent_tokens WHERE agent_id = '" + agentID + "' " +
		"UNION ALL SELECT 'payment:reservation-release:' || id::text FROM payments WHERE agent_id = '" + agentID + "' " +
		"UNION ALL SELECT 'payment:reservation:' || payment_reference::text FROM payments WHERE agent_id = '" + agentID + "' " +
		"UNION ALL SELECT 'payment:reservation:' || idempotency_key::text FROM payments WHERE agent_id = '" + agentID + "' AND idempotency_key IS NOT NULL;"
}

func runPostgres(root, database, sql string) (string, error) {
	command := exec.Command("docker", "compose", "exec", "-T", "postgres", "sh", "-c", "psql -X -A -t -v ON_ERROR_STOP=1 -U \"$POSTGRES_USER\" -d "+database)
	command.Dir = root
	command.Stdin = strings.NewReader(sql)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("PostgreSQL cleanup command failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func validateE2EAgentIdentity(root string) error {
	e2eAgentID := configuredValue(root, "E2E_AGENT_ID", defaultE2EAgentID)
	agentID := configuredValue(root, "AGENT_ID", defaultAgentID)
	if !regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`).MatchString(e2eAgentID) {
		return fmt.Errorf("E2E_AGENT_ID must be a UUID")
	}
	if strings.EqualFold(e2eAgentID, agentID) {
		return fmt.Errorf("E2E_AGENT_ID must differ from AGENT_ID so test history remains isolated")
	}
	return nil
}

func configuredValue(root, name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	values, err := readDotEnv(filepath.Join(root, ".env"))
	if err == nil {
		if value := strings.TrimSpace(values[name]); value != "" {
			return value
		}
	}
	return fallback
}

func readDotEnv(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"'")
	}
	return values, nil
}

func setEnvironment(name, value string) []string {
	prefix := name + "="
	environment := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, prefix) {
			environment = append(environment, entry)
		}
	}
	return append(environment, prefix+value)
}

func findRepositoryRoot() (string, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "compose.yaml")); err == nil {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("could not find repository root containing compose.yaml")
		}
		directory = parent
	}
}
