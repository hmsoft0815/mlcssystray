package monitor

import (
	"testing"
	"time"
)

func TestNormalizeAddress(t *testing.T) {
	for input, want := range map[string]string{
		"192.168.3.20":        "192.168.3.20",
		"::ffff:192.168.3.20": "192.168.3.20",
		"fe80::1%12":          "fe80::1",
		" a8max.fritz.box ":   "a8max.fritz.box",
	} {
		if got := normalizeAddress(input); got != want {
			t.Errorf("normalizeAddress(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseWindowsSSHLine(t *testing.T) {
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	session, ok := parseWindowsSSHLine("anna|192.168.3.20|51234|2026-12-19T03:12:00.0000000Z\r", now)
	if !ok {
		t.Fatal("line not accepted")
	}
	if session.User != "anna" || session.Address != "192.168.3.20" || session.ID != "WindowsSSH:192.168.3.20:51234" {
		t.Errorf("unexpected session: %+v", session)
	}
	if want := time.Date(2026, 12, 19, 3, 12, 0, 0, time.UTC); !session.StartedAt.Equal(want) {
		t.Errorf("StartedAt = %v, want %v", session.StartedAt, want)
	}
	if session, ok = parseWindowsSSHLine("anna|fe80::1%12|51234|x", now); !ok || session.Address != "fe80::1" || !session.StartedAt.Equal(now) {
		t.Errorf("IPv6 line: %+v, %v", session, ok)
	}
	if _, ok = parseWindowsSSHLine("SYSTEM|192.168.3.20|51234|x", now); ok {
		t.Error("service account accepted")
	}
	if _, ok = parseWindowsSSHLine("anna|192.168.3.20:51234|x", now); ok {
		t.Error("line with three fields accepted")
	}
}

func TestParseWTSClientAddress(t *testing.T) {
	data := make([]byte, 24)
	data[0] = 2
	copy(data[6:], []byte{192, 168, 3, 197})
	if got := parseWTSClientAddress(data); got != "192.168.3.197" {
		t.Errorf("IPv4: got %q", got)
	}
	data[0] = 23
	if got := parseWTSClientAddress(data); got != "" {
		t.Errorf("IPv6 must be left out, got %q", got)
	}
	if got := parseWTSClientAddress(make([]byte, 24)); got != "" {
		t.Errorf("console session: got %q", got)
	}
	if got := parseWTSClientAddress([]byte{2, 0}); got != "" {
		t.Errorf("short buffer: got %q", got)
	}
}

func TestParseWSLSessions(t *testing.T) {
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	output := "root         212    4000 sshd: /usr/sbin/sshd -D [listener] 0 of 10-100 startups\n" +
		"root         900     120 sshd: anna [priv]\n" +
		"anna         905     120 sshd: anna@pts/0\n" +
		"bob          950      30 sshd: bob@pts/1\n" +
		"mlc         1000       0 sh -c ps -eo user=,pid=,etimes=,args=; echo ---; who\n" +
		"---\n" +
		"anna     pts/0        2026-12-19 08:58 (192.168.3.20)\n" +
		"bob      pts/1        2026-12-19 08:59 (a8max.fritz.box)\n" +
		"mlc      tty1         2026-12-19 07:00\n"

	sessions := parseWSLSessions(output, now)
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	if s := sessions[0]; s.User != "anna" || s.ID != "WSL:905" || s.Address != "192.168.3.20" || !s.StartedAt.Equal(now.Add(-2*time.Minute)) {
		t.Errorf("first session: %+v", s)
	}
	if s := sessions[1]; s.User != "bob" || s.Address != "a8max.fritz.box" {
		t.Errorf("second session: %+v", s)
	}

	withoutWho := parseWSLSessions("anna         905     120 sshd: anna@pts/0\n", now)
	if len(withoutWho) != 1 || withoutWho[0].Address != "" {
		t.Errorf("without who output: %+v", withoutWho)
	}
}
