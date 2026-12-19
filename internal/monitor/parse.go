package monitor

import (
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"time"
)

const wslOutputSeparator = "---"

func isInteractiveUser(user string) bool {
	if user == "" {
		return false
	}
	upper := strings.ToUpper(user)
	return upper != "SYSTEM" && upper != "LOCAL SERVICE" && upper != "NETWORK SERVICE" && !strings.HasPrefix(upper, "DWM-") && !strings.HasPrefix(upper, "UMFD-")
}

// normalizeAddress gives an IP address in its shortest form, without zone and
// without the IPv4-in-IPv6 prefix. Anything else, such as a host name, is
// returned unchanged.
func normalizeAddress(value string) string {
	value = strings.TrimSpace(value)
	host := value
	if zone := strings.IndexByte(host, '%'); zone >= 0 {
		host = host[:zone]
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return value
}

// parseWindowsSSHLine reads one "user|address|port|start" line of the
// OpenSSH query.
func parseWindowsSSHLine(line string, now time.Time) (Session, bool) {
	fields := strings.SplitN(strings.TrimSpace(line), "|", 4)
	if len(fields) != 4 || !isInteractiveUser(fields[0]) {
		return Session{}, false
	}
	startedAt, err := time.Parse(time.RFC3339Nano, fields[3])
	if err != nil {
		startedAt = now
	}
	return Session{
		Kind:      SessionKindSSH,
		User:      fields[0],
		Source:    "OpenSSH",
		Address:   normalizeAddress(fields[1]),
		ID:        "WindowsSSH:" + fields[1] + ":" + fields[2],
		StartedAt: startedAt,
	}, true
}

// parseWTSClientAddress reads a WTS_CLIENT_ADDRESS structure: a 32-bit address
// family followed by 20 address bytes. Windows documents the layout only for
// IPv4, where the address starts at offset 2; other families give "".
func parseWTSClientAddress(data []byte) string {
	const afInet = 2
	if len(data) < 4+6 || binary.LittleEndian.Uint32(data) != afInet {
		return ""
	}
	ip := net.IP(data[4+2 : 4+6])
	if ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

// parseWSLSessions reads the output of "ps -eo user=,pid=,etimes=,args=",
// then a separator line, then "who". ps names the SSH sessions, who adds the
// host each terminal was opened from.
func parseWSLSessions(output string, now time.Time) []Session {
	processes, logins, _ := strings.Cut(output, "\n"+wslOutputSeparator)
	hosts := parseWhoHosts(logins)

	var sessions []Session
	for _, line := range strings.Split(processes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		user, terminal := wslSSHLogin(strings.Join(fields[3:], " "))
		if user == "" {
			continue
		}
		elapsedSeconds, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		sessions = append(sessions, Session{
			Kind:      SessionKindSSH,
			User:      user,
			Source:    "WSL",
			Address:   hosts[terminal],
			ID:        "WSL:" + fields[1],
			StartedAt: now.Add(-time.Duration(elapsedSeconds) * time.Second),
		})
	}
	return sessions
}

// wslSSHLogin finds "sshd: user@pts/N" in a command line.
func wslSSHLogin(commandLine string) (user, terminal string) {
	const marker = "sshd: "
	start := strings.Index(commandLine, marker)
	if start < 0 {
		return "", ""
	}
	value := commandLine[start+len(marker):]
	separator := strings.Index(value, "@pts/")
	if separator <= 0 {
		return "", ""
	}
	user = strings.TrimSpace(value[:separator])
	if !isInteractiveUser(user) {
		return "", ""
	}
	terminal = value[separator+1:]
	if end := strings.IndexAny(terminal, " \t"); end >= 0 {
		terminal = terminal[:end]
	}
	return user, terminal
}

// parseWhoHosts maps a terminal such as "pts/0" to the host in parentheses at
// the end of its "who" line.
func parseWhoHosts(output string) map[string]string {
	hosts := make(map[string]string)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		host := fields[len(fields)-1]
		if !strings.HasPrefix(host, "(") || !strings.HasSuffix(host, ")") {
			continue
		}
		if host = normalizeAddress(host[1 : len(host)-1]); host != "" {
			hosts[fields[1]] = host
		}
	}
	return hosts
}
