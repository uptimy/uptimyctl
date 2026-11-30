package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/uptimy/uptimyctl/internal/client"
	"github.com/uptimy/uptimyctl/internal/output"
	"github.com/uptimy/uptimyctl/internal/workspace"
	"golang.org/x/term"
)

// workspaceSecret is a workspace secret as upti.my-api serves it: never its value.
type workspaceSecret struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	AllowedHosts []string `json:"allowedHosts"`
	UpdatedAt    string   `json:"updatedAt"`
	UsedBy       []struct {
		Name string `json:"name"`
	} `json:"usedBy"`
}

var secretNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

var secretsCmd = &cobra.Command{
	Use:   "secrets",
	Short: "Manage workspace secrets: passwords and tokens checks use as {{secret.NAME}}",
	Long: `Workspace secrets are passwords and tokens checks use as {{secret.NAME}} in
HTTP, GraphQL and MCP URLs, headers and bodies, and in browser check
environment variables. Values are stored encrypted, masked as *** in results,
and never shown again: there is no command that reads one back.`,
}

var secretsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List secrets: names, where they may be sent and the checks that use them",
	Run: func(cmd *cobra.Command, args []string) {
		raw, err := newClient().Get("/v1/api/secrets/", nil)
		if err != nil {
			exitErr(err)
		}
		if output.IsJSON() {
			output.PrintJSONBytes(raw)
			return
		}
		secrets, err := parseSecrets(raw)
		if err != nil {
			exitErr(err)
		}
		rows := make([][]string, 0, len(secrets))
		for _, s := range secrets {
			hosts := "any host"
			if len(s.AllowedHosts) > 0 {
				hosts = strings.Join(s.AllowedHosts, ", ")
			}
			used := "unused"
			if n := len(s.UsedBy); n > 0 {
				used = fmt.Sprintf("%d check", n)
				if n > 1 {
					used += "s"
				}
			}
			rows = append(rows, []string{s.Name, hosts, used, output.ValueOrDash(s.Description)})
		}
		output.PrintTable([]string{"Name", "Sent to", "Used by", "Description"}, rows)
	},
}

var secretsSetCmd = &cobra.Command{
	Use:   "set <NAME>",
	Short: "Create a secret or replace its value",
	Long: `Creates the secret, or replaces its value. The value is read from stdin, so it
never sits in your shell history; in a terminal you're asked for it without
echo. A trailing newline is dropped.

--allowed-host limits where the value may be sent (api.example.com, or
*.example.com for any subdomain); --any-host lifts the limit. A secret limited
to hosts can't be used in browser checks.

Examples:
  uptimyctl secrets set API_TOKEN
  printf %s "$TOKEN" | uptimyctl secrets set API_TOKEN --allowed-host api.example.com
  uptimyctl secrets set API_TOKEN --keep-value --description "Checkout API"`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		name := args[0]
		if !secretNamePattern.MatchString(name) {
			exitErr(fmt.Errorf("%q isn't a secret name: use A-Z, 0-9 and _, starting with a letter", name))
		}
		body := map[string]interface{}{}

		keep, _ := cmd.Flags().GetBool("keep-value")
		if !keep {
			value, err := readSecretValue(name)
			if err != nil {
				exitErr(err)
			}
			body["value"] = value
		}
		if cmd.Flags().Changed("description") {
			description, _ := cmd.Flags().GetString("description")
			body["description"] = description
		}
		hosts, _ := cmd.Flags().GetStringSlice("allowed-host")
		anyHost, _ := cmd.Flags().GetBool("any-host")
		switch {
		case anyHost && len(hosts) > 0:
			exitErr(fmt.Errorf("give --allowed-host or --any-host, not both"))
		case anyHost:
			body["allowedHosts"] = nil
		case len(hosts) > 0:
			body["allowedHosts"] = hosts
		}
		if keep && len(body) == 0 {
			exitErr(fmt.Errorf("--keep-value changes nothing on its own: add --description, --allowed-host or --any-host"))
		}

		if _, err := newClient().Put("/v1/api/secrets/"+url.PathEscape(name), body); err != nil {
			exitErr(err)
		}
		printActionResult("saved", "secret", name)
	},
}

var secretsDeleteCmd = &cobra.Command{
	Use:   "delete <NAME>",
	Short: "Delete a secret (refused while a check uses it)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if _, err := newClient().Delete("/v1/api/secrets/" + url.PathEscape(args[0])); err != nil {
			exitErr(err)
		}
		printActionResult("deleted", "secret", args[0])
	},
}

// readSecretValue reads the value from stdin: hidden in a terminal, as piped
// otherwise. One trailing newline is dropped, as `echo` adds one.
func readSecretValue(name string) (string, error) {
	var raw []byte
	var err error
	if isTerminal(os.Stdin) {
		fmt.Fprintf(os.Stderr, "Value for %s: ", name)
		raw, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	} else {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, 8192))
	}
	if err != nil {
		return "", fmt.Errorf("read the value: %w", err)
	}
	value := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if value == "" {
		return "", fmt.Errorf("no value given: pipe it on stdin, or use --keep-value to change only the description or hosts")
	}
	return value, nil
}

func parseSecrets(raw []byte) ([]workspaceSecret, error) {
	data, err := client.ParseDataField(raw)
	if err != nil {
		return nil, err
	}
	var secrets []workspaceSecret
	if err := json.Unmarshal(data, &secrets); err != nil {
		return nil, fmt.Errorf("parse secrets: %w", err)
	}
	return secrets, nil
}

var secretReference = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z0-9_]+)\s*\}\}`)

// checkSecretReferences fails plan and apply when the file's monitors use a
// secret the workspace doesn't have, with the command that creates it. The
// workspace's secrets are only read when the file references any.
func checkSecretReferences(f *workspace.File) error {
	b, err := json.Marshal(f.Monitors)
	if err != nil {
		return err
	}
	referenced := map[string]bool{}
	for _, m := range secretReference.FindAllStringSubmatch(string(b), -1) {
		referenced[m[1]] = true
	}
	if len(referenced) == 0 {
		return nil
	}
	raw, err := newClient().Get("/v1/api/secrets/", nil)
	if err != nil {
		return fmt.Errorf("read the workspace's secrets: %w", err)
	}
	secrets, err := parseSecrets(raw)
	if err != nil {
		return err
	}
	return missingSecretsError(referenced, secrets)
}

func missingSecretsError(referenced map[string]bool, secrets []workspaceSecret) error {
	have := map[string]bool{}
	for _, s := range secrets {
		have[s.Name] = true
	}
	var missing []string
	for name := range referenced {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	lines := make([]string, len(missing))
	for i, name := range missing {
		lines[i] = fmt.Sprintf("  secret %s doesn't exist: run `uptimyctl secrets set %s`", name, name)
	}
	return fmt.Errorf("%s", strings.Join(lines, "\n"))
}

func init() {
	secretsSetCmd.Flags().String("description", "", "What the secret is for")
	secretsSetCmd.Flags().StringSlice("allowed-host", nil, "Host the value may be sent to (api.example.com or *.example.com); repeat for several")
	secretsSetCmd.Flags().Bool("any-host", false, "Let the value be sent to any host")
	secretsSetCmd.Flags().Bool("keep-value", false, "Keep the current value: change only the description or hosts")
	secretsCmd.AddCommand(secretsListCmd, secretsSetCmd, secretsDeleteCmd)
	rootCmd.AddCommand(secretsCmd)
}
