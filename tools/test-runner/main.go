package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	e2e := flag.Bool("e2e", false, "build and start the E2E Compose stack, run tests, then remove the E2E Agent container")
	e2eCleanup := flag.Bool("e2e-cleanup", false, "remove the E2E-only Agent container after an interrupted run")
	flag.Parse()

	root, err := findRepositoryRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *e2eCleanup {
		if err := cleanupE2EAgent(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *e2e {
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
		if err := cleanupE2EAgent(root); err != nil {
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

func cleanupE2EAgent(root string) error {
	command := exec.Command("docker", "compose", "--profile", "e2e", "rm", "--stop", "--force", "agent-e2e")
	command.Dir = root
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("could not remove E2E Agent container: %w", err)
	}
	return nil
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
