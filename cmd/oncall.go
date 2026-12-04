package cmd

import (
	"encoding/json"
	"time"

	"github.com/spf13/cobra"
	"github.com/uptimy/uptimyctl/internal/client"
	"github.com/uptimy/uptimyctl/internal/output"
)

type onCallPerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type onCallShift struct {
	Person    onCallPerson  `json:"person"`
	From      time.Time     `json:"from"`
	Until     *time.Time    `json:"until"`
	CoversFor *onCallPerson `json:"coversFor"`
}

type onCallSchedule struct {
	Name     string        `json:"name"`
	Timezone string        `json:"timezone"`
	Now      *onCallShift  `json:"now"`
	Shifts   []onCallShift `json:"shifts"`
}

var onCallCmd = &cobra.Command{
	Use:   "on-call",
	Short: "Show who is on call now and who's next",
	Long: `Show every on-call schedule: who is on call now, until when, and who
takes over next. Times are in this computer's time zone; -o json lists the
next 7 days of shifts.

Schedules are set up in the Uptimy app.`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		c := newIncidentsClient()
		raw, err := c.Get("/v1/api/on-call", nil)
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
		var schedules []onCallSchedule
		if err := json.Unmarshal(results, &schedules); err != nil {
			exitErr(err)
		}
		output.PrintTable([]string{"Schedule", "On call now", "Until", "Next"}, onCallRows(schedules, time.Local))
	},
}

func onCallRows(schedules []onCallSchedule, loc *time.Location) [][]string {
	at := func(t time.Time) string { return t.In(loc).Format("Mon 2 Jan 15:04") }
	rows := make([][]string, 0, len(schedules))
	for _, s := range schedules {
		now, until, next := "-", "-", "-"
		upcoming := s.Shifts
		if s.Now != nil {
			now = s.Now.Person.Name
			if s.Now.CoversFor != nil {
				now += " (covering " + s.Now.CoversFor.Name + ")"
			}
			if s.Now.Until != nil {
				until = at(*s.Now.Until)
			}
			if len(upcoming) > 0 {
				upcoming = upcoming[1:]
			}
		}
		if len(upcoming) > 0 {
			next = upcoming[0].Person.Name
			if s.Now == nil {
				next += " from " + at(upcoming[0].From)
			}
		}
		rows = append(rows, []string{s.Name, now, until, next})
	}
	return rows
}

func init() {
	rootCmd.AddCommand(onCallCmd)
}
