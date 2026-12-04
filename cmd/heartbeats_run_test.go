package cmd

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestRunCommandPassesTheExitCodeThrough(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"sh", "-c", "exit 0"}, 0},
		{[]string{"sh", "-c", "exit 3"}, 3},
		{[]string{"sh", "-c", "kill -TERM $$"}, 143},
		{[]string{"uptimyctl-no-such-command"}, 127},
	} {
		if got := runCommand(tc.args[0], tc.args[1:]); got != tc.want {
			t.Errorf("%v exited %d; want %d", tc.args, got, tc.want)
		}
	}
}

func TestRunPingURLAddsExitCodeAndStep(t *testing.T) {
	got, err := runPingURL("https://ping.upti.my/abc?env=prod", "code", 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://ping.upti.my/abc?env=prod&exit_code=2&stepKey=code"; got != want {
		t.Errorf("got %s; want %s", got, want)
	}
}

func TestPingExitCodeRetriesServerErrorsOnly(t *testing.T) {
	runPingBackoff = time.Millisecond
	var mu sync.Mutex
	var hits int
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		hits++
		if hits == 3 && status == http.StatusServiceUnavailable {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	if err := pingExitCode(srv.URL+"/abc", "", 1); err != nil || hits != 3 {
		t.Errorf("err %v after %d requests; want success on the third", err, hits)
	}
	hits, status = 0, http.StatusNotFound
	if err := pingExitCode(srv.URL+"/abc", "", 1); err == nil || hits != 1 {
		t.Errorf("err %v after %d requests; want one request and an error for a 404", err, hits)
	}
}

func TestAddExitCodeRule(t *testing.T) {
	simple := map[string]interface{}{"name": "Agent run"}
	addExitCodeRule(simple)
	steps := simple["steps"].([]interface{})
	if len(steps) != 1 || steps[0].(map[string]interface{})["key"] != "run" {
		t.Fatalf("steps = %v; want one step, run", steps)
	}
	rule := steps[0].(map[string]interface{})["rules"].([]interface{})[0].(map[string]interface{})
	if rule["field"] != "exit_code" || rule["operator"] != "equals" || rule["expectedValue"] != "0" || rule["required"] != true || rule["source"] != "query" {
		t.Errorf("rule = %v", rule)
	}

	stepped := map[string]interface{}{"steps": []interface{}{
		map[string]interface{}{"key": "plan", "rules": []interface{}{map[string]interface{}{"field": "exit_code", "operator": "equals", "expectedValue": "0"}}},
		map[string]interface{}{"key": "code", "rules": []interface{}{map[string]interface{}{"field": "branch", "operator": "exists"}}},
	}}
	addExitCodeRule(stepped)
	steps = stepped["steps"].([]interface{})
	if n := len(steps[0].(map[string]interface{})["rules"].([]interface{})); n != 1 {
		t.Errorf("plan has %d rules; it already checked exit_code", n)
	}
	if n := len(steps[1].(map[string]interface{})["rules"].([]interface{})); n != 2 {
		t.Errorf("code has %d rules; want its own plus exit_code", n)
	}
}
