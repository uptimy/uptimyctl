package cmd

import (
	"strings"
	"testing"

	"github.com/uptimy/uptimyctl/internal/workspace"
)

func TestSecretNames(t *testing.T) {
	for _, ok := range []string{"API_TOKEN", "A", "DB_PASSWORD_2"} {
		if !secretNamePattern.MatchString(ok) {
			t.Errorf("%q should be a valid name", ok)
		}
	}
	for _, bad := range []string{"api_token", "1TOKEN", "_TOKEN", "API-TOKEN", strings.Repeat("A", 65)} {
		if secretNamePattern.MatchString(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestMissingSecretsError(t *testing.T) {
	secrets := []workspaceSecret{{Name: "API_TOKEN"}}
	if err := missingSecretsError(map[string]bool{"API_TOKEN": true}, secrets); err != nil {
		t.Fatalf("all present: %v", err)
	}
	err := missingSecretsError(map[string]bool{"API_TOKEN": true, "PASSWORD": true, "DB_URL": true}, secrets)
	want := "  secret DB_URL doesn't exist: run `uptimyctl secrets set DB_URL`\n  secret PASSWORD doesn't exist: run `uptimyctl secrets set PASSWORD`"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

func TestFileWithoutSecretsReadsNothing(t *testing.T) {
	// No references: the workspace's secrets aren't read (newClient would
	// need a key), so files without secrets plan exactly as before.
	f := &workspace.File{Version: 2, Monitors: []workspace.Monitor{{Name: "Website"}}}
	if err := checkSecretReferences(f); err != nil {
		t.Fatal(err)
	}
}

func TestSecretReferencePattern(t *testing.T) {
	got := secretReference.FindAllStringSubmatch(`{"Authorization":"Bearer {{ secret.API_TOKEN }}","x":"{{token}}","b":"{{secret.PASSWORD}}"}`, -1)
	if len(got) != 2 || got[0][1] != "API_TOKEN" || got[1][1] != "PASSWORD" {
		t.Fatalf("got %v", got)
	}
}
