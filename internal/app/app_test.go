package app

import (
	"testing"
	"time"

	"github.com/mlc911/mlcsshtrayagent/internal/monitor"
)

func TestNotificationMessage(t *testing.T) {
	text := labels{from: "von", since: "seit", dateTimeLayout: "02.01. 15:04"}
	now := time.Date(2026, 12, 19, 8, 30, 0, 0, time.Local)
	session := monitor.Session{Kind: monitor.SessionKindSSH, User: "anna", Source: "OpenSSH"}

	tests := []struct {
		name      string
		startedAt time.Time
		want      string
	}{
		{"same day", time.Date(2026, 12, 19, 3, 12, 0, 0, time.Local), "SSH: anna von OpenSSH \u00b7 seit 03:12"},
		{"earlier day", time.Date(2026, 12, 18, 23, 5, 0, 0, time.Local), "SSH: anna von OpenSSH \u00b7 seit 18.12. 23:05"},
		{"unknown start", time.Time{}, "SSH: anna von OpenSSH \u00b7 seit 08:30"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			session.StartedAt = test.startedAt
			if got := notificationMessage(session, now, text); got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestUpdateHistory(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 19, 3, minute, 0, 0, time.Local) }
	ssh := func(id string) monitor.Session {
		return monitor.Session{Kind: monitor.SessionKindSSH, User: "anna", ID: id, StartedAt: at(0)}
	}
	snapshot := func(minute int, ids ...string) monitor.Snapshot {
		result := monitor.Snapshot{At: at(minute)}
		for _, id := range ids {
			result.Sessions = append(result.Sessions, ssh(id))
		}
		return result
	}
	ids := func(history []endedSession) string {
		result := ""
		for _, entry := range history {
			result += entry.ID
		}
		return result
	}

	history := updateHistory(nil, snapshot(1, "a", "b"), snapshot(2, "b"), 3)
	if ids(history) != "a" || !history[0].EndedAt.Equal(at(2)) {
		t.Fatalf("ended session not recorded: %+v", history)
	}
	history = updateHistory(history, snapshot(2, "b"), snapshot(3), 3)
	if ids(history) != "ba" {
		t.Fatalf("newest must come first, got %q", ids(history))
	}
	history = updateHistory(history, snapshot(3), snapshot(4, "a"), 3)
	if ids(history) != "b" {
		t.Fatalf("session that is active again must leave the history, got %q", ids(history))
	}
	history = updateHistory(history, snapshot(4, "c", "d", "e"), snapshot(5), 3)
	if ids(history) != "cde" {
		t.Fatalf("history must be capped at the limit, got %q", ids(history))
	}
}

func TestFormatEndedSession(t *testing.T) {
	text := labels{until: "bis", dateTimeLayout: "02.01. 15:04"}
	now := time.Date(2026, 12, 19, 8, 30, 0, 0, time.Local)
	entry := endedSession{
		Session: monitor.Session{Kind: monitor.SessionKindSSH, User: "anna", Source: "OpenSSH", StartedAt: time.Date(2026, 12, 18, 23, 58, 0, 0, time.Local)},
		EndedAt: time.Date(2026, 12, 19, 0, 4, 0, 0, time.Local),
	}
	if got, want := formatEndedSession(entry, now, text), "SSH: anna (OpenSSH) 18.12. 23:58\u201300:04"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	entry.StartedAt = time.Time{}
	if got, want := formatEndedSession(entry, now, text), "SSH: anna (OpenSSH) bis 00:04"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
