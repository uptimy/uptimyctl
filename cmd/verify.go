package cmd

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/uptimy/uptimyctl/internal/client"
	"github.com/uptimy/uptimyctl/internal/output"
)

// verifyClockSlack covers clock skew between this machine and the checkers:
// results are read from this long before the runs were triggered. Only manual
// runs count, so a scheduled run in the slack is never taken for one.
const verifyClockSlack = 5 * time.Second

const verifyPollInterval = 5 * time.Second

var verifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Run monitors now and fail if any region fails: a deploy gate for CI",
	Long: `Run the given website/API monitors now, from every region each one runs in,
wait for the results and exit 1 if any region failed or sent no result in
time. Use it right after a deploy so the pipeline (or the agent driving it)
stops, or rolls back, before customers notice.

A failure is already confirmed: the checker rechecks a failed run before it
reports it, as it does for scheduled runs. Verify only reports: it opens no
incident (normal monitoring does that if the outage is real) and changes no
monitor.

--monitors takes tag:<name>, monitor names or uuids; repeat or comma-separate.
Cron monitors (heartbeats) can't be run on demand and monitors run by an
Uptimy Agent can't be triggered from Cloud: both are skipped, with a note.

Examples:
  uptimyctl verify --monitors tag:checkout
  uptimyctl verify --monitors "Checkout API,Website" --within 3m -o json

  # After a deploy, with deploy markers
  DEPLOY=$(uptimyctl deploy start --service checkout-api --monitors tag:checkout)
  ./deploy.sh
  if uptimyctl verify --monitors tag:checkout; then
    uptimyctl deploy finish "$DEPLOY"
  else
    ./rollback.sh
  fi`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		refs, _ := cmd.Flags().GetStringSlice("monitors")
		within, _ := cmd.Flags().GetDuration("within")
		if len(refs) == 0 {
			exitErr(fmt.Errorf("--monitors is required, e.g. --monitors tag:checkout"))
		}
		if within <= 0 {
			exitErr(fmt.Errorf("--within must be positive, e.g. 5m"))
		}

		monitors, err := fetchDeployMonitors()
		if err != nil {
			exitErr(err)
		}
		tags, err := fetchTags()
		if err != nil {
			exitErr(err)
		}
		targets, skipped, err := verifyTargets(refs, monitors, tags)
		if err != nil {
			exitErr(err)
		}
		for _, s := range skipped {
			fmt.Fprintf(os.Stderr, "Skipped %s: %s\n", s.Name, s.Reason)
		}
		if len(targets) == 0 {
			exitErr(fmt.Errorf("nothing to verify: none of those is a website/API monitor Cloud can run"))
		}

		since := time.Now().UTC().Add(-verifyClockSlack)
		api := newClient()
		regions := 0
		for _, t := range targets {
			if _, err := api.Patch("/v1/api/healthchecks/"+url.PathEscape(t.Check.HealthcheckUUID)+"/trigger", nil); err != nil {
				exitErr(fmt.Errorf("running %s: %w", t.Name, err))
			}
			regions += len(t.Check.Regions)
		}
		fmt.Fprintf(os.Stderr, "Running %d monitor(s) from %d region(s); waiting up to %s for the results...\n", len(targets), regions, within)

		analytics := newAnalyticsClient()
		got := map[string]map[string]verifyRow{}
		deadline := time.Now().Add(within)
		for {
			time.Sleep(verifyPollInterval)
			for _, t := range targets {
				if len(got[t.UUID]) == len(t.Check.Regions) {
					continue
				}
				rows, err := fetchResultsSince(analytics, t.Check.HealthcheckUUID, since)
				if err != nil {
					// Analytics briefly unreachable: try again on the next round.
					fmt.Fprintf(os.Stderr, "Reading results for %s: %v\n", t.Name, err)
					continue
				}
				got[t.UUID] = firstManualResults(rows, t.Check.Regions)
			}
			if allReported(targets, got) || time.Now().After(deadline) {
				break
			}
		}

		report := buildVerifyReport(targets, got, skipped)
		if output.IsJSON() {
			output.PrintJSON(report)
		} else {
			printVerifyReport(report, within)
		}
		if !report.Passed {
			exit(1)
		}
	},
}

// verifySkip is a monitor verify can't run, and why.
type verifySkip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// verifyTargets resolves refs to the website/API monitors verify runs, each
// once and in the order given; cron monitors, agent monitors and checks with
// no region are skipped. A uuid may name the monitor (application) or its
// healthcheck.
func verifyTargets(refs []string, monitors []deployMonitor, tags []workspaceTag) ([]deployMonitor, []verifySkip, error) {
	uuids, err := matchDeployMonitors(refs, monitors, tags)
	if err != nil {
		return nil, nil, err
	}
	byUUID := map[string]deployMonitor{}
	for _, m := range monitors {
		byUUID[strings.ToLower(m.UUID)] = m
		if m.Check != nil {
			byUUID[strings.ToLower(m.Check.HealthcheckUUID)] = m
		}
	}
	var targets []deployMonitor
	var skipped []verifySkip
	seen := map[string]bool{}
	for _, uuid := range uuids {
		m, ok := byUUID[uuid]
		if !ok {
			return nil, nil, fmt.Errorf("no monitor has the uuid %s", uuid)
		}
		if seen[m.UUID] {
			continue
		}
		seen[m.UUID] = true
		switch {
		case m.Check == nil:
			skipped = append(skipped, verifySkip{m.Name, "cron monitors can't be run on demand"})
		case m.Check.InAgent:
			skipped = append(skipped, verifySkip{m.Name, "an Uptimy Agent runs it, so Cloud can't trigger it"})
		case len(m.Check.Regions) == 0:
			skipped = append(skipped, verifySkip{m.Name, "it runs in no region"})
		default:
			targets = append(targets, m)
		}
	}
	return targets, skipped, nil
}

// verifyRow is one check result as analytics returns it.
type verifyRow struct {
	CheckedAt      string   `json:"checkedAt"`
	SchedulerUUID  string   `json:"schedulerUuid"`
	Trigger        string   `json:"trigger"`
	Success        bool     `json:"success"`
	Attempts       int      `json:"attempts"`
	ResponseTimeMs *float64 `json:"responseTimeMs"`
	StatusCode     *int     `json:"statusCode"`
	ErrorClass     *string  `json:"errorClass"`
	ErrorMessage   *string  `json:"errorMessage"`
}

// fetchResultsSince reads a healthcheck's results from since on, newest first.
func fetchResultsSince(c *client.Client, healthcheckUUID string, since time.Time) ([]verifyRow, error) {
	q := url.Values{"from": {since.Format(time.RFC3339Nano)}, "limit": {"200"}}
	raw, err := c.Get("/v1/api/healthchecks/"+url.PathEscape(healthcheckUUID)+"/results", q)
	if err != nil {
		return nil, err
	}
	data, err := client.ParseDataField(raw)
	if err != nil {
		return nil, err
	}
	var page struct {
		Results []verifyRow `json:"results"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		return nil, err
	}
	return page.Results, nil
}

// firstManualResults keeps, per region the monitor runs in, the earliest
// manual result: the run verify asked for. Rows come newest first.
func firstManualResults(rows []verifyRow, regions []checkRegion) map[string]verifyRow {
	wanted := map[string]bool{}
	for _, r := range regions {
		wanted[strings.ToLower(r.UUID)] = true
	}
	out := map[string]verifyRow{}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		region := strings.ToLower(row.SchedulerUUID)
		if row.Trigger != "manual" || !wanted[region] {
			continue
		}
		if _, ok := out[region]; !ok {
			out[region] = row
		}
	}
	return out
}

func allReported(targets []deployMonitor, got map[string]map[string]verifyRow) bool {
	for _, t := range targets {
		if len(got[t.UUID]) < len(t.Check.Regions) {
			return false
		}
	}
	return true
}

type verifyReport struct {
	Passed   bool                  `json:"passed"`
	Monitors []verifyMonitorReport `json:"monitors"`
	Skipped  []verifySkip          `json:"skipped"`
}

type verifyMonitorReport struct {
	Name            string               `json:"name"`
	MonitorUUID     string               `json:"monitorUuid"`
	HealthcheckUUID string               `json:"healthcheckUuid"`
	Passed          bool                 `json:"passed"`
	Regions         []verifyRegionReport `json:"regions"`
}

type verifyRegionReport struct {
	Region        string `json:"region"`
	SchedulerUUID string `json:"schedulerUuid"`
	// Result is passed, failed or missing (no result in time).
	Result         string   `json:"result"`
	CheckedAt      string   `json:"checkedAt,omitempty"`
	ResponseTimeMs *float64 `json:"responseTimeMs,omitempty"`
	StatusCode     *int     `json:"statusCode,omitempty"`
	Error          string   `json:"error,omitempty"`
}

// buildVerifyReport judges each monitor: it passes only if every region it
// runs in sent a successful manual result.
func buildVerifyReport(targets []deployMonitor, got map[string]map[string]verifyRow, skipped []verifySkip) verifyReport {
	report := verifyReport{Passed: true, Monitors: []verifyMonitorReport{}, Skipped: skipped}
	if report.Skipped == nil {
		report.Skipped = []verifySkip{}
	}
	for _, t := range targets {
		m := verifyMonitorReport{Name: t.Name, MonitorUUID: t.UUID, HealthcheckUUID: t.Check.HealthcheckUUID, Passed: true}
		for _, region := range t.Check.Regions {
			r := verifyRegionReport{Region: region.Name, SchedulerUUID: region.UUID, Result: "missing"}
			if row, ok := got[t.UUID][strings.ToLower(region.UUID)]; ok {
				r.CheckedAt, r.ResponseTimeMs, r.StatusCode = row.CheckedAt, row.ResponseTimeMs, row.StatusCode
				if row.Success {
					r.Result = "passed"
				} else {
					r.Result = "failed"
					switch {
					case row.ErrorMessage != nil:
						r.Error = *row.ErrorMessage
					case row.ErrorClass != nil:
						r.Error = *row.ErrorClass
					}
				}
			}
			if r.Result != "passed" {
				m.Passed = false
			}
			m.Regions = append(m.Regions, r)
		}
		if !m.Passed {
			report.Passed = false
		}
		report.Monitors = append(report.Monitors, m)
	}
	return report
}

func printVerifyReport(report verifyReport, within time.Duration) {
	rows := [][]string{}
	var failed []string
	for _, m := range report.Monitors {
		var bad []string
		for _, r := range m.Regions {
			result, ms, status := r.Result, "-", "-"
			if r.ResponseTimeMs != nil {
				ms = strconv.Itoa(int(*r.ResponseTimeMs))
			}
			if r.StatusCode != nil {
				status = strconv.Itoa(*r.StatusCode)
			}
			errText := r.Error
			switch r.Result {
			case "failed":
				result = "FAILED"
				bad = append(bad, r.Region)
			case "missing":
				result = "NO RESULT"
				errText = "no result within " + within.String()
				bad = append(bad, r.Region)
			}
			rows = append(rows, []string{m.Name, r.Region, result, ms, status, output.Truncate(errText, 60)})
		}
		if len(bad) > 0 {
			failed = append(failed, fmt.Sprintf("%s (%s)", m.Name, strings.Join(bad, ", ")))
		}
	}
	output.PrintTable([]string{"Monitor", "Region", "Result", "ms", "Status", "Error"}, rows)
	if report.Passed {
		fmt.Printf("\nPassed: %d monitor(s), every region.\n", len(report.Monitors))
		return
	}
	fmt.Printf("\nFailed: %s\n", strings.Join(failed, "; "))
}

func init() {
	verifyCmd.Flags().StringSlice("monitors", nil, "tag:<name>, monitor name or uuid; repeat or comma-separate (required)")
	verifyCmd.Flags().Duration("within", 5*time.Minute, "How long to wait for every region's result")
	rootCmd.AddCommand(verifyCmd)
}
