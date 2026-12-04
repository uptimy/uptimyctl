package cmd

import (
	"reflect"
	"testing"
	"time"
)

func TestOnCallRows(t *testing.T) {
	jane := onCallPerson{Name: "Jane Doe"}
	john := onCallPerson{Name: "John Roe"}
	from := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	now := onCallShift{Person: jane, From: from, Until: &until}

	rows := onCallRows([]onCallSchedule{
		{Name: "Primary", Now: &now, Shifts: []onCallShift{now, {Person: john, From: until}}},
		{Name: "Weekend", Shifts: []onCallShift{{Person: john, From: until}}},
		{Name: "Empty"},
		{Name: "Cover", Now: &onCallShift{Person: john, From: from, CoversFor: &jane}, Shifts: []onCallShift{{Person: john}}},
	}, time.UTC)
	want := [][]string{
		{"Primary", "Jane Doe", "Fri 4 Dec 17:00", "John Roe"},
		{"Weekend", "-", "-", "John Roe from Fri 4 Dec 17:00"},
		{"Empty", "-", "-", "-"},
		{"Cover", "John Roe (covering Jane Doe)", "-", "-"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("got %v\nwant %v", rows, want)
	}
}

func TestAcknowledgementMessage(t *testing.T) {
	john := "John Roe"
	cases := map[string]acknowledgement{
		"Acknowledged as Jane Doe; escalation stops.":        {Acknowledged: true, AcknowledgedAs: "Jane Doe", Status: "Acknowledged"},
		"Already acknowledged by John Roe; nothing changed.": {AcknowledgedBy: &john, Status: "Investigating"},
		"Already resolved; nothing changed.":                 {AcknowledgedBy: &john, Status: "Resolved"},
	}
	for want, in := range cases {
		if got := in.message(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
