package workspace

import (
	"fmt"
	"net/url"
	"strings"
)

// Fix workflows are template workflows in workflows (utils/alert_template.ts):
// new incidents go to a coding agent, which opens a pull request with the
// fix, and a person is paged when the incident is still open after
// notFixedMinutes or maxFixAttempts deploys. Connecting GitHub and making
// on-call schedules stay in the app; the file names them.

const (
	defaultNotFixedMinutes = 30
	defaultMaxFixAttempts  = 3
	onCallAppURL           = "https://app.upti.my/on-call"
)

type liveFix struct {
	Dispatch struct {
		Type            string `json:"type"`
		IntegrationUUID string `json:"integrationUuid"`
		URL             string `json:"url"`
	} `json:"dispatch"`
	Page struct {
		Type               string   `json:"type"`
		OnCallScheduleUUID string   `json:"onCallScheduleUuid"`
		Recipients         []string `json:"recipients"`
	} `json:"page"`
	NotFixedMinutes int      `json:"notFixedMinutes"`
	MaxFixAttempts  int      `json:"maxFixAttempts"`
	TagIDs          []int    `json:"tagIds"`
	Severities      []string `json:"severities"`
	SourceUUIDs     []string `json:"sourceUuids"`
}

type schedule struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

func (f Fix) notFixedMinutes() int {
	if f.NotFixedMinutes == 0 {
		return defaultNotFixedMinutes
	}
	return f.NotFixedMinutes
}

func (f Fix) maxFixAttempts() int {
	if f.MaxFixAttempts == 0 {
		return defaultMaxFixAttempts
	}
	return f.MaxFixAttempts
}

// pickGitHub finds the GitHub integration a fix workflow opens issues in.
func pickGitHub(st *State, want string) (integration, error) {
	var githubs []integration
	for _, i := range st.Integrations {
		match := i.UUID == want || strings.EqualFold(i.Label(), want) || strings.EqualFold(i.Name, want)
		if i.Provider != "github" {
			if match {
				return i, fmt.Errorf("%s isn't a GitHub integration", i.Label())
			}
			continue
		}
		if match {
			return i, nil
		}
		githubs = append(githubs, i)
	}
	switch {
	case len(githubs) == 0:
		return integration{}, fmt.Errorf("no GitHub integration is connected; connect GitHub in the Uptimy app (Settings → Integrations)")
	case strings.EqualFold(want, "github") && len(githubs) == 1:
		return githubs[0], nil
	}
	labels := make([]string, 0, len(githubs))
	for _, i := range githubs {
		labels = append(labels, i.Label())
	}
	return integration{}, fmt.Errorf("no GitHub integration %q; connected: %s", want, strings.Join(labels, ", "))
}

// pickSchedule finds the on-call schedule a fix workflow pages.
func pickSchedule(st *State, want string) (schedule, error) {
	for _, s := range st.Schedules {
		if s.UUID == want || strings.EqualFold(s.Name, want) {
			return s, nil
		}
	}
	if len(st.Schedules) == 0 {
		return schedule{}, fmt.Errorf("the workspace has no on-call schedule; create one at %s, or page emails instead", onCallAppURL)
	}
	names := make([]string, 0, len(st.Schedules))
	for _, s := range st.Schedules {
		names = append(names, s.Name)
	}
	return schedule{}, fmt.Errorf("no on-call schedule %q; the workspace has %s", want, strings.Join(names, ", "))
}

func (st *State) scheduleName(uuid string) string {
	for _, s := range st.Schedules {
		if s.UUID == uuid {
			return s.Name
		}
	}
	return uuid
}

// fixBody is what workflows' fix workflow routes take.
func fixBody(f Fix, st *State) (map[string]any, error) {
	var dispatch map[string]any
	if f.Agent.GitHub != "" {
		i, err := pickGitHub(st, f.Agent.GitHub)
		if err != nil {
			return nil, err
		}
		dispatch = map[string]any{"type": "github", "integrationUuid": i.UUID}
	} else {
		dispatch = map[string]any{"type": "webhook", "url": f.Agent.Webhook}
	}
	var page map[string]any
	if f.Page.OnCall != "" {
		s, err := pickSchedule(st, f.Page.OnCall)
		if err != nil {
			return nil, err
		}
		page = map[string]any{"type": "onCall", "onCallScheduleUuid": s.UUID}
	} else {
		page = map[string]any{"type": "email", "recipients": f.Page.Emails}
	}
	tags, err := tagIDsFor(st, f.Tags)
	if err != nil {
		return nil, err
	}
	sources := []string{}
	for _, name := range f.Monitors {
		_, uuid, ok := st.subject(name)
		switch {
		case ok:
			sources = append(sources, uuid)
		case isUUID(name):
			sources = append(sources, name)
		default:
			return nil, fmt.Errorf("no monitor or heartbeat named %q", name)
		}
	}
	severities := f.Severities
	if severities == nil {
		severities = []string{}
	}
	return map[string]any{"name": f.Name, "dispatch": dispatch, "page": page,
		"notFixedMinutes": f.notFixedMinutes(), "maxFixAttempts": f.maxFixAttempts(),
		"tagIds": tags, "severities": severities, "sourceUuids": sources, "enabled": !f.Paused}, nil
}

func exportFix(w liveWorkflow, st *State) Fix {
	lf := w.Fix
	out := Fix{Name: w.Name, Tags: st.tagNames(lf.TagIDs), Severities: lf.Severities, Paused: !w.Enabled}
	if lf.Dispatch.Type == "github" {
		out.Agent.GitHub = lf.Dispatch.IntegrationUUID
		for _, i := range st.Integrations {
			if i.UUID == lf.Dispatch.IntegrationUUID {
				out.Agent.GitHub = i.Label()
			}
		}
	} else {
		out.Agent.Webhook = lf.Dispatch.URL
	}
	if lf.Page.Type == "onCall" {
		out.Page.OnCall = st.scheduleName(lf.Page.OnCallScheduleUUID)
	} else {
		out.Page.Emails = lf.Page.Recipients
	}
	if lf.NotFixedMinutes != defaultNotFixedMinutes {
		out.NotFixedMinutes = lf.NotFixedMinutes
	}
	if lf.MaxFixAttempts != defaultMaxFixAttempts {
		out.MaxFixAttempts = lf.MaxFixAttempts
	}
	out.Monitors = sourceNames(lf.SourceUUIDs, st)
	return out
}

func describeAgent(a FixAgent) string {
	if a.GitHub != "" {
		return "agent issues in " + a.GitHub
	}
	return "agent webhook " + a.Webhook
}

func describePage(p FixPage) string {
	if p.OnCall != "" {
		return "page on call in " + p.OnCall
	}
	return "page " + strings.Join(p.Emails, ", ")
}

func fixChanges(f Fix, w liveWorkflow, st *State) []string {
	var d []string
	lf := w.Fix
	if f.Agent.GitHub != "" {
		i, err := pickGitHub(st, f.Agent.GitHub)
		if err != nil || lf.Dispatch.Type != "github" || lf.Dispatch.IntegrationUUID != i.UUID {
			d = append(d, describeAgent(f.Agent))
		}
	} else if lf.Dispatch.Type != "webhook" || lf.Dispatch.URL != f.Agent.Webhook {
		d = append(d, describeAgent(f.Agent))
	}
	if f.Page.OnCall != "" {
		s, err := pickSchedule(st, f.Page.OnCall)
		if err != nil || lf.Page.Type != "onCall" || lf.Page.OnCallScheduleUUID != s.UUID {
			d = append(d, describePage(f.Page))
		}
	} else if lf.Page.Type != "email" || setDiff("", lf.Page.Recipients, f.Page.Emails) != "" || len(lf.Page.Recipients) != len(f.Page.Emails) {
		d = append(d, describePage(f.Page))
	}
	if lf.NotFixedMinutes != f.notFixedMinutes() {
		d = append(d, fmt.Sprintf("page after %d min", f.notFixedMinutes()))
	}
	if lf.MaxFixAttempts != f.maxFixAttempts() {
		d = append(d, fmt.Sprintf("page after %d fix attempts", f.maxFixAttempts()))
	}
	if diff := setDiff("tags", st.tagNames(lf.TagIDs), f.Tags); diff != "" {
		d = append(d, diff)
	}
	if diff := setDiff("severities", lf.Severities, f.Severities); diff != "" {
		d = append(d, diff)
	}
	if diff := setDiff("monitors", sourceNames(lf.SourceUUIDs, st), f.Monitors); diff != "" {
		d = append(d, diff)
	}
	if w.Enabled == f.Paused {
		if f.Paused {
			d = append(d, "pause")
		} else {
			d = append(d, "resume")
		}
	}
	return d
}

func createFix(s Services, st *State, f Fix) error {
	b, err := fixBody(f, st)
	if err != nil {
		return err
	}
	_, err = s.Workflows.Post("/v1/api/fix-workflows/", b)
	return err
}

func updateFix(s Services, st *State, f Fix, w liveWorkflow) error {
	b, err := fixBody(f, st)
	if err != nil {
		return err
	}
	_, err = s.Workflows.Put("/v1/api/fix-workflows/"+url.PathEscape(w.UUID), b)
	return err
}
