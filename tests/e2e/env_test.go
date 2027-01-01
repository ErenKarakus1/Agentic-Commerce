package e2e

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	contents := "# comment\nAGENT_API_KEY=plain-secret\nPAYMENT_ADMIN_KEY=\"quoted-secret\"\nexport ECOMMERCE_ADMIN_KEY='single-quoted'\nOTHER=value # trailing note\nINVALID_LINE\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readDotEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"AGENT_API_KEY":       "plain-secret",
		"PAYMENT_ADMIN_KEY":   "quoted-secret",
		"ECOMMERCE_ADMIN_KEY": "single-quoted",
		"OTHER":               "value",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readDotEnv() = %#v, want %#v", got, want)
	}
}
