//go:build windows

package monitor

import (
	"bufio"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32                       = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformation = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory              = wtsapi32.NewProc("WTSFreeMemory")
)

const (
	wtsClientName    = 10
	wtsClientAddress = 14
)

// NewProvider discovers RDP sessions with quser and SSH sessions from sshd processes.
func NewProvider() Provider {
	return windowsProvider{}
}

type windowsProvider struct{}

func (windowsProvider) Snapshot() (Snapshot, error) {
	sessions := make([]Session, 0)
	rdpSessions, err := rdpSessions()
	if err != nil {
		return Snapshot{}, err
	}
	sessions = append(sessions, rdpSessions...)
	sessions = append(sessions, windowsSSHSessions()...)
	sessions = append(sessions, wslSessions()...)
	return Snapshot{Sessions: sessions, At: time.Now()}, nil
}

func rdpSessions() ([]Session, error) {
	output, err := runHidden("quser")
	if err != nil {
		return nil, fmt.Errorf("quser: %w", err)
	}

	now := time.Now()
	var sessions []Session
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(scanner.Text(), ">")))
		if len(fields) < 4 || strings.EqualFold(fields[0], "USERNAME") || !strings.HasPrefix(strings.ToLower(fields[1]), "rdp-tcp") {
			continue
		}
		startedAt := now
		if len(fields) > 5 {
			startedAt = parseQuserTime(strings.Join(fields[5:], " "), now)
		}
		session := Session{
			Kind:      SessionKindRDP,
			User:      fields[0],
			Source:    fields[1],
			ID:        fields[2],
			StartedAt: startedAt,
		}
		if id, err := strconv.ParseUint(fields[2], 10, 32); err == nil {
			session.Address, session.ClientName = rdpClient(uint32(id))
		}
		sessions = append(sessions, session)
	}
	return sessions, scanner.Err()
}

func parseQuserTime(value string, fallback time.Time) time.Time {
	for _, layout := range []string{
		"02.01.2006 15:04",
		"1/2/2006 3:04 PM",
		"01/02/2006 3:04 PM",
		"1/2/2006 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed
		}
	}
	return fallback
}

// rdpClient asks Windows for the address and computer name of the client of
// a Remote Desktop session. Both are what the client reports about itself, so
// behind a router the address is the client's own, not the router's.
func rdpClient(sessionID uint32) (address, name string) {
	if data := wtsQuery(sessionID, wtsClientAddress); data != nil {
		address = parseWTSClientAddress(data)
	}
	if data := wtsQuery(sessionID, wtsClientName); len(data) >= 2 {
		name = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2))
	}
	return address, strings.TrimSpace(name)
}

func wtsQuery(sessionID uint32, class uintptr) []byte {
	var buffer *byte
	var size uint32
	result, _, _ := procWTSQuerySessionInformation.Call(0, uintptr(sessionID), class, uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&size)))
	if result == 0 || buffer == nil {
		return nil
	}
	defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(buffer)))
	data := make([]byte, size)
	copy(data, unsafe.Slice(buffer, size))
	return data
}

func windowsSSHSessions() []Session {
	command := `$logins = @{}
Get-WinEvent -LogName 'OpenSSH/Operational' -MaxEvents 2000 | Sort-Object TimeCreated | ForEach-Object {
    $message = $_.Message
    if ($message -match 'Accepted .* for (?<user>\S+) from (?<source>\S+) port (?<port>\d+)') {
        $key = "$($matches['source']):$($matches['port'])"
		$logins[$key] = "$($matches['user'])|$($_.TimeCreated.ToUniversalTime().ToString('o'))"
    }
}
$connections = Get-NetTCPConnection -State Established | Where-Object { $_.LocalPort -eq 22 }
foreach ($connection in $connections) {
	$key = "$($connection.RemoteAddress):$($connection.RemotePort)"
	if ($logins.ContainsKey($key)) {
		$parts = $logins[$key] -split '\|', 2
		"$($parts[0])|$($connection.RemoteAddress)|$($connection.RemotePort)|$($parts[1])"
	}
}`
	output, err := runHidden("powershell.exe", "-NoProfile", "-Command", command)
	if err != nil {
		return nil
	}

	now := time.Now()
	var sessions []Session
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		if session, ok := parseWindowsSSHLine(scanner.Text(), now); ok {
			sessions = append(sessions, session)
		}
	}
	return sessions
}

func wslSessions() []Session {
	output, err := runHidden("wsl.exe", "-e", "sh", "-c", "ps -eo user=,pid=,etimes=,args=; echo "+wslOutputSeparator+"; who")
	if err != nil {
		return nil
	}
	return parseWSLSessions(string(output), time.Now())
}

func runHidden(name string, args ...string) ([]byte, error) {
	command := exec.Command(name, args...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return command.Output()
}
