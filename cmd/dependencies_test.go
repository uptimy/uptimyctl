package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/uptimy/uptimyctl/internal/client"
)

func TestFetchAvailability(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/public/workspaces/availability" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":{"days":[],"workspaces":[{"workspaceId":369,"uptime":{"d1":97,"d7":99,"d30":99.4},"daily":[],"sources":[{"sourceUuid":"p-api","uptime":{"d1":97,"d7":98.5,"d30":99.5},"daily":[]}]}]}}`))
	}))
	defer srv.Close()

	a := fetchAvailability(client.New(srv.URL, "upt_test"))
	if u := a.service(369); u == nil || u.D30 != 99.4 {
		t.Errorf("service = %+v", u)
	}
	if u := a.probe(369, "p-api"); u == nil || u.D7 != 98.5 {
		t.Errorf("probe = %+v", u)
	}
	if u := a.probe(369, "p-web"); u == nil || u.D7 != 100 {
		t.Errorf("a probe without incidents was up throughout: %+v", u)
	}
	if a.service(1) != nil || a.probe(1, "p-api") != nil {
		t.Error("an unknown service has no uptime")
	}
}

// A workflows service without the endpoint must never read as 0% or 100%.
func TestFetchAvailabilityUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	a := fetchAvailability(client.New(srv.URL, "upt_test"))
	if a.service(369) != nil || a.probe(369, "p-api") != nil {
		t.Errorf("availability = %+v, want unknown", a)
	}
	if got := uptimeLabel(nil); got != "-" {
		t.Errorf("label = %q", got)
	}
}
