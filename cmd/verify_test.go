package cmd

import (
	"reflect"
	"strings"
	"testing"
)

var (
	fra = checkRegion{UUID: "AAAAAAAA-0000-4000-8000-00000000000F", Name: "Frankfurt"}
	sin = checkRegion{UUID: "aaaaaaaa-0000-4000-8000-00000000000a", Name: "Singapore"}
)

var verifyMonitors = []deployMonitor{
	{UUID: "app-checkout", Name: "Checkout API", TagIDs: []int{4}, Check: &checkTarget{HealthcheckUUID: "11111111-1111-4111-8111-111111111111", Regions: []checkRegion{fra, sin}}},
	{UUID: "app-agent", Name: "Intranet", TagIDs: []int{4}, Check: &checkTarget{HealthcheckUUID: "hc-agent", Regions: []checkRegion{fra}, InAgent: true}},
	{UUID: "hb-backup", Name: "Nightly backup", TagIDs: []int{4}},
	{UUID: "app-web", Name: "Website", Check: &checkTarget{HealthcheckUUID: "hc-web", Regions: []checkRegion{fra}}},
}

func TestVerifyTargetsSkipsWhatCloudCantRun(t *testing.T) {
	targets, skipped, err := verifyTargets([]string{"tag:production", "website", "11111111-1111-4111-8111-111111111111"}, verifyMonitors, testTags)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range targets {
		names = append(names, m.Name)
	}
	if !reflect.DeepEqual(names, []string{"Checkout API", "Website"}) {
		t.Errorf("targets = %v; want Checkout API and Website, each once (a healthcheck uuid names its monitor)", names)
	}
	if len(skipped) != 2 || !strings.Contains(skipped[0].Reason, "Agent") || !strings.Contains(skipped[1].Reason, "cron") {
		t.Errorf("skipped = %+v; want the agent monitor and the cron monitor, with reasons", skipped)
	}
}

func TestVerifyTargetsRefusesUnknownUUID(t *testing.T) {
	if _, _, err := verifyTargets([]string{"22222222-2222-4222-8222-222222222222"}, verifyMonitors, testTags); err == nil {
		t.Error("an unknown uuid must be an error")
	}
}

func TestFirstManualResultsTakesTheEarliestManualRunPerRegion(t *testing.T) {
	newest := []verifyRow{
		{CheckedAt: "t4", SchedulerUUID: fra.UUID, Trigger: "manual", Success: true},
		{CheckedAt: "t3", SchedulerUUID: sin.UUID, Trigger: "scheduled", Success: true},
		{CheckedAt: "t2", SchedulerUUID: strings.ToLower(fra.UUID), Trigger: "manual", Success: false},
		{CheckedAt: "t1", SchedulerUUID: "other-region", Trigger: "manual", Success: true},
	}
	got := firstManualResults(newest, []checkRegion{fra, sin})
	if len(got) != 1 {
		t.Fatalf("got %d regions; want only Frankfurt (Singapore's run was scheduled, other-region isn't the monitor's)", len(got))
	}
	if r := got[strings.ToLower(fra.UUID)]; r.CheckedAt != "t2" || r.Success {
		t.Errorf("Frankfurt = %+v; want the earliest manual run (t2, failed), uuids in any case", r)
	}
}

func TestBuildVerifyReport(t *testing.T) {
	ms, code, msg := 120.0, 502, "HTTP 502"
	targets := []deployMonitor{verifyMonitors[0], verifyMonitors[3]}
	got := map[string]map[string]verifyRow{
		"app-checkout": {
			strings.ToLower(fra.UUID): {Success: true, ResponseTimeMs: &ms},
			strings.ToLower(sin.UUID): {Success: false, StatusCode: &code, ErrorMessage: &msg},
		},
		"app-web": {strings.ToLower(fra.UUID): {Success: true}},
	}
	report := buildVerifyReport(targets, got, nil)
	if report.Passed || report.Monitors[0].Passed || !report.Monitors[1].Passed {
		t.Fatalf("report = %+v; want Checkout failed (Singapore), Website passed, overall failed", report)
	}
	if r := report.Monitors[0].Regions[1]; r.Result != "failed" || r.Error != "HTTP 502" || *r.StatusCode != 502 {
		t.Errorf("Singapore = %+v", r)
	}
	if report.Skipped == nil {
		t.Error("skipped must be an empty list, not null, in JSON")
	}

	delete(got["app-checkout"], strings.ToLower(sin.UUID))
	got["app-checkout"][strings.ToLower(sin.UUID)] = verifyRow{Success: true}
	if !buildVerifyReport(targets, got, nil).Passed {
		t.Error("every region passing must pass")
	}

	delete(got["app-web"], strings.ToLower(fra.UUID))
	report = buildVerifyReport(targets, got, nil)
	if report.Passed || report.Monitors[1].Regions[0].Result != "missing" {
		t.Errorf("a region with no result must fail as missing: %+v", report.Monitors[1])
	}
}
