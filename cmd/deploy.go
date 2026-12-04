package cmd

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/uptimy/uptimyctl/internal/client"
	"github.com/uptimy/uptimyctl/internal/output"
)

var deployCmd = &cobra.Command{
	Use:     "deploy",
	Aliases: []string{"deploys"},
	Short:   "Record deploys, so incidents show the change that likely caused them",
	Long: `Record a deploy when your pipeline ships a change. An incident that opens on
one of the deploy's monitors within the hour after it is linked to it: the
incident, its alerts ({{event.deploy.*}}) and the "Investigate with AI" prompt
then name the deploy.

A failed deploy opens an incident for its service (one per service: retries
repeat on it), with --reason as its error, so whoever shipped it hears even
when the deploy ran after they left. The next successful deploy of the
service resolves it. It isn't an outage: the previous version kept serving.

Railway, Render and Vercel deploys of imported services are recorded on their
own; use this for everything else.

Examples:
  # One call after the deploy finished
  uptimyctl deploy start --service checkout-api --monitors tag:checkout --status succeeded

  # Around the deploy, so one still running counts too
  DEPLOY=$(uptimyctl deploy start --service checkout-api --url "$PR_URL" --monitors tag:checkout)
  ./deploy.sh && uptimyctl deploy finish "$DEPLOY" || uptimyctl deploy finish "$DEPLOY" --status failed --reason "deploy.sh exited $?"`,
}

var deployStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Record a deploy; prints its uuid",
	Long: `Record a deploy and print its uuid, for 'deploy finish'.

--version defaults to the current git commit and --author to
$UPTIMY_DEPLOY_AUTHOR, then the commit's author. Agents should set --author to
their own name (claude-code, codex, ...), so incidents say who shipped it.

--monitors names the monitors this deploy can affect: tag:<name>, a monitor or
cron monitor name, or a uuid; repeat or comma-separate for several. Without
it, the deploy covers every monitor in the workspace.`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		service, _ := cmd.Flags().GetString("service")
		version, _ := cmd.Flags().GetString("version")
		link, _ := cmd.Flags().GetString("url")
		author, _ := cmd.Flags().GetString("author")
		status, _ := cmd.Flags().GetString("status")
		refs, _ := cmd.Flags().GetStringSlice("monitors")
		reason, _ := cmd.Flags().GetString("reason")

		if strings.TrimSpace(service) == "" {
			exitErr(fmt.Errorf("--service is required"))
		}
		if reason != "" && status != "failed" {
			exitErr(fmt.Errorf("--reason is only for --status failed"))
		}
		if status != "started" && status != "succeeded" && status != "failed" {
			exitErr(fmt.Errorf("--status must be started, succeeded or failed"))
		}
		if !cmd.Flags().Changed("version") {
			version = gitOutput("rev-parse", "HEAD")
		}
		if !cmd.Flags().Changed("author") {
			author = os.Getenv("UPTIMY_DEPLOY_AUTHOR")
			if author == "" {
				author = gitOutput("log", "-1", "--format=%an")
			}
		}

		body := map[string]interface{}{"service": service, "status": status}
		if version != "" {
			body["version"] = version
		}
		if link != "" {
			body["url"] = link
		}
		if author != "" {
			body["author"] = author
		}
		if reason != "" {
			body["reason"] = reason
		}
		if len(refs) > 0 {
			monitors, err := resolveDeployMonitors(refs)
			if err != nil {
				exitErr(err)
			}
			body["monitorUuids"] = monitors
		}

		raw, err := newIncidentsClient().Post("/v1/api/deploys/", body)
		if err != nil {
			exitErr(err)
		}
		data, err := client.ParseDataField(raw)
		if err != nil {
			exitErr(err)
		}
		if output.IsJSON() {
			output.PrintRawJSON(data)
			return
		}
		var deploy struct {
			UUID string `json:"uuid"`
		}
		if err := json.Unmarshal(data, &deploy); err != nil {
			exitErr(err)
		}
		// Only the uuid on stdout, so DEPLOY=$(uptimyctl deploy start ...) works.
		fmt.Println(deploy.UUID)
	},
}

var deployFinishCmd = &cobra.Command{
	Use:   "finish <uuid>",
	Short: "Mark a deploy succeeded or failed",
	Long: `Mark a deploy succeeded (the default) or failed. A failed deploy opens an
incident for its service with --reason as its error (the next successful
deploy resolves it); monitors' incidents are never linked to it, since the
previous version kept serving.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		status, _ := cmd.Flags().GetString("status")
		reason, _ := cmd.Flags().GetString("reason")
		if status != "succeeded" && status != "failed" {
			exitErr(fmt.Errorf("--status must be succeeded or failed"))
		}
		if reason != "" && status != "failed" {
			exitErr(fmt.Errorf("--reason is only for --status failed"))
		}
		body := map[string]interface{}{"status": status}
		if reason != "" {
			body["reason"] = reason
		}
		raw, err := newIncidentsClient().Patch("/v1/api/deploys/"+url.PathEscape(args[0]), body)
		if err != nil {
			exitErr(err)
		}
		if output.IsJSON() {
			data, _ := client.ParseDataField(raw)
			output.PrintRawJSON(data)
			return
		}
		printActionResult(status, "deploy", args[0])
	},
}

var deployListCmd = &cobra.Command{
	Use:   "list",
	Short: "List recent deploys, newest first",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		monitor, _ := cmd.Flags().GetString("monitor")
		since, _ := cmd.Flags().GetString("since")
		limit, _ := cmd.Flags().GetInt("limit")

		query := url.Values{}
		if monitor != "" {
			monitors, err := resolveDeployMonitors([]string{monitor})
			if err != nil {
				exitErr(err)
			}
			if len(monitors) != 1 {
				exitErr(fmt.Errorf("--monitor must name one monitor"))
			}
			query.Set("monitor", monitors[0])
		}
		if since != "" {
			query.Set("since", since)
		}
		query.Set("limit", strconv.Itoa(limit))

		raw, err := newIncidentsClient().Get("/v1/api/deploys/", query)
		if err != nil {
			exitErr(err)
		}
		if output.IsJSON() {
			output.PrintJSONBytes(raw)
			return
		}
		results, err := client.ParseResultsField(raw)
		if err != nil {
			exitErr(err)
		}
		var deploys []struct {
			UUID         string   `json:"uuid"`
			Service      string   `json:"service"`
			Version      string   `json:"version"`
			Author       string   `json:"author"`
			Status       string   `json:"status"`
			Source       string   `json:"source"`
			MonitorUUIDs []string `json:"monitorUuids"`
			StartedAt    string   `json:"startedAt"`
		}
		if err := json.Unmarshal(results, &deploys); err != nil {
			exitErr(err)
		}
		rows := make([][]string, 0, len(deploys))
		for _, d := range deploys {
			monitors := "all"
			if d.MonitorUUIDs != nil {
				monitors = strconv.Itoa(len(d.MonitorUUIDs))
			}
			rows = append(rows, []string{
				d.UUID,
				output.Truncate(d.Service, 30),
				output.ValueOrDash(shortSHA(d.Version)),
				output.ValueOrDash(d.Author),
				d.Status,
				d.Source,
				monitors,
				d.StartedAt,
			})
		}
		output.PrintTable([]string{"UUID", "Service", "Version", "Author", "Status", "Source", "Monitors", "Started"}, rows)
	},
}

var fullSHA = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

func shortSHA(version string) string {
	if fullSHA.MatchString(version) {
		return version[:7]
	}
	return version
}

// gitOutput runs git and returns its trimmed output, or "" outside a
// repository or without git: the defaults it feeds are optional.
func gitOutput(args ...string) string {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// deployMonitor is a monitor as incidents name it: a website/API monitor by
// its application's uuid, a cron monitor by its own.
type deployMonitor struct {
	UUID   string
	Name   string
	TagIDs []int
	// Check is set for website/API monitors: what 'verify' runs.
	Check *checkTarget
}

// checkTarget is a website/API monitor's healthcheck, as 'verify' runs it.
type checkTarget struct {
	HealthcheckUUID string
	Regions         []checkRegion
	// InAgent: an Uptimy Agent runs it, so it can't be triggered from Cloud.
	InAgent bool
}

type checkRegion struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// resolveDeployMonitors turns tag:<name|id>, monitor names and uuids into the
// uuids incidents carry. The workspace's monitors and tags are read only when
// a ref isn't a uuid.
func resolveDeployMonitors(refs []string) ([]string, error) {
	var monitors []deployMonitor
	var tags []workspaceTag
	for _, ref := range refs {
		if r := strings.TrimSpace(ref); r != "" && !uuidPattern.MatchString(r) {
			var err error
			if monitors, err = fetchDeployMonitors(); err != nil {
				return nil, err
			}
			if tags, err = fetchTags(); err != nil {
				return nil, err
			}
			break
		}
	}
	return matchDeployMonitors(refs, monitors, tags)
}

// matchDeployMonitors resolves refs against the workspace's monitors and
// tags, each uuid once and in the order given. Uuids are taken as they are;
// an unknown name or a tag no monitor has is an error.
func matchDeployMonitors(refs []string, monitors []deployMonitor, tags []workspaceTag) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	add := func(uuid string) {
		if !seen[uuid] {
			seen[uuid] = true
			out = append(out, uuid)
		}
	}

	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		switch {
		case ref == "":
			continue
		case uuidPattern.MatchString(ref):
			add(strings.ToLower(ref))
		case strings.HasPrefix(ref, "tag:"):
			name := strings.TrimPrefix(ref, "tag:")
			ids, err := resolveTagIDs([]string{name}, tags)
			if err != nil {
				return nil, err
			}
			matched := false
			for _, m := range monitors {
				if slices.Contains(m.TagIDs, ids[0]) {
					add(m.UUID)
					matched = true
				}
			}
			if !matched {
				return nil, fmt.Errorf("no monitor has the tag %q", name)
			}
		default:
			matched := false
			for _, m := range monitors {
				if strings.EqualFold(m.Name, ref) {
					add(m.UUID)
					matched = true
				}
			}
			if !matched {
				return nil, fmt.Errorf("no monitor or cron monitor is named %q (use tag:<name> for a tag)", ref)
			}
		}
	}
	return out, nil
}

// fetchDeployMonitors lists the workspace's website/API monitors (api) and
// cron monitors (heartbeat) with their tags.
func fetchDeployMonitors() ([]deployMonitor, error) {
	raw, err := newClient().Get("/v1/api/healthchecks/", nil)
	if err != nil {
		return nil, err
	}
	results, err := client.ParseResultsField(raw)
	if err != nil {
		return nil, err
	}
	var checks []struct {
		UUID            string        `json:"uuid"`
		ManagedBy       *string       `json:"managedByLocationUuid"`
		Schedulers      []checkRegion `json:"schedulers"`
		ApplicationUUID string        `json:"applicationUuid"`
		Application     struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"application"`
		Tags []struct {
			ID int `json:"id"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(results, &checks); err != nil {
		return nil, err
	}
	monitors := make([]deployMonitor, 0, len(checks))
	for _, c := range checks {
		uuid := c.Application.UUID
		if uuid == "" {
			uuid = c.ApplicationUUID
		}
		m := deployMonitor{UUID: uuid, Name: c.Application.Name, Check: &checkTarget{
			HealthcheckUUID: c.UUID, Regions: c.Schedulers, InAgent: c.ManagedBy != nil && *c.ManagedBy != "",
		}}
		for _, t := range c.Tags {
			m.TagIDs = append(m.TagIDs, t.ID)
		}
		monitors = append(monitors, m)
	}

	raw, err = newHeartbeatsClient().Get("/v1/api/heartbeat-monitors/", nil)
	if err != nil {
		return nil, err
	}
	if results, err = client.ParseResultsField(raw); err != nil {
		return nil, err
	}
	var heartbeats []struct {
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		TagIDs []int  `json:"tagIds"`
	}
	if err := json.Unmarshal(results, &heartbeats); err != nil {
		return nil, err
	}
	for _, h := range heartbeats {
		monitors = append(monitors, deployMonitor{UUID: h.UUID, Name: h.Name, TagIDs: h.TagIDs})
	}
	return monitors, nil
}

func init() {
	deployStartCmd.Flags().String("service", "", "What was deployed, e.g. checkout-api (required)")
	deployStartCmd.Flags().String("version", "", "Commit SHA or tag (default: the current git commit)")
	deployStartCmd.Flags().String("url", "", "Link to the PR or commit")
	deployStartCmd.Flags().String("author", "", "Who shipped it, e.g. claude-code (default: $UPTIMY_DEPLOY_AUTHOR, then the commit author)")
	deployStartCmd.Flags().String("status", "started", "started, or succeeded/failed to record a finished deploy in one call")
	deployStartCmd.Flags().StringSlice("monitors", nil, "tag:<name>, monitor name or uuid; repeat or comma-separate (default: every monitor)")

	deployStartCmd.Flags().String("reason", "", "Why it failed (with --status failed), e.g. the CI error; shown on the incident")
	deployFinishCmd.Flags().String("status", "succeeded", "succeeded or failed")
	deployFinishCmd.Flags().String("reason", "", "Why it failed (with --status failed), e.g. the CI error; shown on the incident")

	deployListCmd.Flags().String("monitor", "", "Only deploys covering this monitor (name or uuid)")
	deployListCmd.Flags().String("since", "", "Only deploys started at or after this ISO 8601 time")
	deployListCmd.Flags().Int("limit", 20, "How many, at most 100")

	deployCmd.AddCommand(deployStartCmd, deployFinishCmd, deployListCmd)
	rootCmd.AddCommand(deployCmd)
}
