package cmd

import (
	"reflect"
	"strings"
	"testing"
)

var testDeployMonitors = []deployMonitor{
	{UUID: "app-checkout", Name: "Checkout API", TagIDs: []int{4, 9}},
	{UUID: "app-web", Name: "Website", TagIDs: []int{4}},
	{UUID: "hb-backup", Name: "Nightly backup", TagIDs: []int{9}},
}

func TestMatchDeployMonitorsByTagNameAndUUID(t *testing.T) {
	got, err := matchDeployMonitors(
		[]string{"tag:api", "website", "  ", "AAAAAAAA-1111-4111-8111-111111111111", "Checkout API"},
		testDeployMonitors, testTags)
	want := []string{"app-checkout", "hb-backup", "app-web", "aaaaaaaa-1111-4111-8111-111111111111"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v; want %v (tags cover monitors and cron monitors, names any case, each once)", got, err, want)
	}
}

func TestMatchDeployMonitorsRefusesTheUnknown(t *testing.T) {
	if _, err := matchDeployMonitors([]string{"tag:nope"}, testDeployMonitors, testTags); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown tag: err = %v", err)
	}
	if _, err := matchDeployMonitors([]string{"tag:Staging"}, testDeployMonitors, testTags); err == nil || !strings.Contains(err.Error(), "no monitor has the tag") {
		t.Errorf("tag on no monitor: err = %v", err)
	}
	if _, err := matchDeployMonitors([]string{"checkout"}, testDeployMonitors, testTags); err == nil || !strings.Contains(err.Error(), "tag:<name>") {
		t.Errorf("unknown name: err = %v", err)
	}
}

func TestShortSHA(t *testing.T) {
	if got := shortSHA("a94a8fe5ccb19ba61c4c0873d391e987982fbbd3"); got != "a94a8fe" {
		t.Errorf("full SHA: got %q", got)
	}
	if got := shortSHA("v1.4.0"); got != "v1.4.0" {
		t.Errorf("tag: got %q", got)
	}
}
