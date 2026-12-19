package app

import (
	_ "embed"
	"fmt"
	"strings"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/getlantern/systray"
	"github.com/mlc911/mlcsshtrayagent/internal/monitor"
)

//go:embed assets/icon.ico
var trayIcon []byte

//go:embed assets/icon.png
var notificationIcon []byte

const pollInterval = 10 * time.Second

// historySize is the number of ended sessions the menu keeps.
const historySize = 3

// endedSession is a session that is no longer active. EndedAt is the time the
// agent noticed it, so it can be up to one poll interval late.
type endedSession struct {
	monitor.Session
	EndedAt time.Time
}

type App struct {
	provider monitor.Provider
	done     chan struct{}
	labels   labels
	hosts    *hostResolver
}

func New(provider monitor.Provider) *App {
	return &App{provider: provider, done: make(chan struct{}), labels: newLabels(), hosts: newHostResolver()}
}

func (a *App) Run() {
	release, acquired, err := acquireSingleInstance()
	if err != nil || !acquired {
		return
	}
	defer release()

	enableNativeDarkMode()
	systray.Run(a.onReady, func() {})
}

func (a *App) onReady() {
	beeep.AppName = "MLC SSH Tray Agent"
	systray.SetIcon(trayIcon)
	systray.SetTitle("SSH/RDP")
	systray.SetTooltip(a.labels.tooltip)

	status := systray.AddMenuItem(a.labels.search, a.labels.searchTooltip)
	status.Disable()
	sessionItems := make([]*systray.MenuItem, 4)
	sessionItems[0] = systray.AddMenuItem(a.labels.empty, a.labels.emptyTooltip)
	sessionItems[0].Disable()
	for index := 1; index < len(sessionItems); index++ {
		sessionItems[index] = systray.AddMenuItem("", "")
		sessionItems[index].Hide()
	}
	systray.AddSeparator()
	historyHeader := systray.AddMenuItem(a.labels.recentlyEnded, a.labels.recentlyEndedTooltip)
	historyHeader.Disable()
	historyItems := make([]*systray.MenuItem, historySize)
	historyItems[0] = systray.AddMenuItem(a.labels.noneEnded, a.labels.recentlyEndedTooltip)
	historyItems[0].Disable()
	for index := 1; index < len(historyItems); index++ {
		historyItems[index] = systray.AddMenuItem("", "")
		historyItems[index].Hide()
	}
	systray.AddSeparator()
	aboutTitle, aboutTooltip, aboutMessage := aboutContent(a.labels)
	about := systray.AddMenuItem(aboutTitle, aboutTooltip)
	go func() {
		<-about.ClickedCh
		showAbout(aboutTitle, aboutMessage)
	}()
	systray.AddSeparator()
	quit := systray.AddMenuItem(a.labels.quit, a.labels.quitTooltip)

	go a.monitor(status, sessionItems, historyItems)
	go func() {
		<-quit.ClickedCh
		close(a.done)
		systray.Quit()
	}()
}

func (a *App) monitor(status *systray.MenuItem, sessionItems, historyItems []*systray.MenuItem) {
	var previous monitor.Snapshot
	var history []endedSession
	first := true
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		snapshot, err := a.provider.Snapshot()
		if err != nil {
			status.SetTitle("Fehler: " + err.Error())
		} else {
			a.hosts.fill(&snapshot)
			status.SetTitle(formatSnapshot(snapshot, a.labels))
			updateSessionItems(sessionItems, snapshot, a.labels)
			if !first {
				history = updateHistory(history, previous, snapshot, historySize)
			}
			updateHistoryItems(historyItems, history, snapshot.At, a.labels)
			if !first {
				if err := notifyNewSessions(previous, snapshot, a.labels); err != nil {
					status.SetTitle(a.labels.notificationFailed)
				}
			}
			previous = snapshot
			first = false
		}

		select {
		case <-ticker.C:
		case <-a.done:
			return
		}
	}
}

func formatSnapshot(snapshot monitor.Snapshot, text labels) string {
	if len(snapshot.Sessions) == 0 {
		return text.empty
	}
	return fmt.Sprintf("%d %s", len(snapshot.Sessions), text.activeSessions)
}

func updateSessionItems(items []*systray.MenuItem, snapshot monitor.Snapshot, text labels) {
	if len(snapshot.Sessions) == 0 {
		items[0].SetTitle(text.empty)
		items[0].Disable()
		items[0].Show()
	}
	for index, item := range items {
		if index >= len(snapshot.Sessions) {
			if index > 0 {
				item.SetTitle("")
				item.Hide()
			}
			continue
		}
		session := snapshot.Sessions[index]
		title := string(session.Kind) + ": " + session.User
		if origin := sessionOrigin(session); origin != "" {
			title += " (" + origin + ")"
		}
		if !session.StartedAt.IsZero() {
			title += " [" + formatDuration(time.Since(session.StartedAt)) + "]"
		}
		item.SetTitle(title)
		item.Show()
		item.Enable()
	}
}

func formatDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	if duration < time.Minute {
		return fmt.Sprintf("%ds", int(duration/time.Second))
	}
	if duration < time.Hour {
		return fmt.Sprintf("%dm", int(duration/time.Minute))
	}
	return fmt.Sprintf("%dh %02dm", int(duration/time.Hour), int(duration/time.Minute)%60)
}

func notifyNewSessions(previous, current monitor.Snapshot, text labels) error {
	known := make(map[string]struct{}, len(previous.Sessions))
	for _, session := range previous.Sessions {
		known[session.Key()] = struct{}{}
	}

	for _, session := range current.Sessions {
		if _, exists := known[session.Key()]; exists {
			continue
		}
		message := notificationMessage(session, current.At, text)
		if err := beeep.Notify(text.newSession, message, notificationIcon); err != nil {
			return err
		}
	}
	return nil
}

// notificationMessage names the session and when it started. Windows holds
// notifications back while the screen is off and shows them on wake-up, so
// without the time an old, already closed session looks like a current one.
func notificationMessage(session monitor.Session, now time.Time, text labels) string {
	message := string(session.Kind) + ": " + session.User
	if origin := sessionOrigin(session); origin != "" {
		message += " " + text.from + " " + origin
	}
	if now.IsZero() {
		now = time.Now()
	}
	startedAt := session.StartedAt
	if startedAt.IsZero() {
		startedAt = now
	}
	return message + " · " + text.since + " " + formatClock(startedAt, now, text)
}

// sessionOrigin says where a session comes from: the computer name and the
// address when they are known, otherwise the service that reported it.
func sessionOrigin(session monitor.Session) string {
	var parts []string
	if session.ClientName != "" && !strings.EqualFold(session.ClientName, session.Address) {
		parts = append(parts, session.ClientName)
	}
	if session.Address != "" {
		parts = append(parts, session.Address)
	}
	if len(parts) == 0 {
		return session.Source
	}
	if session.Source == "WSL" {
		parts = append([]string{session.Source}, parts...)
	}
	return strings.Join(parts, ", ")
}

// formatClock gives the time of day, with the date when it is not today.
func formatClock(value, now time.Time, text labels) string {
	value = value.In(now.Location())
	if value.Format("2006-01-02") != now.Format("2006-01-02") {
		return value.Format(text.dateTimeLayout)
	}
	return value.Format("15:04")
}

// updateHistory puts the sessions that ended between two snapshots at the
// front of the history, newest first, and keeps at most limit entries. A
// session that is active again was only missed by one poll and is taken out.
func updateHistory(history []endedSession, previous, current monitor.Snapshot, limit int) []endedSession {
	active := make(map[string]struct{}, len(current.Sessions))
	for _, session := range current.Sessions {
		active[session.Key()] = struct{}{}
	}

	updated := make([]endedSession, 0, limit)
	for _, session := range previous.Sessions {
		if _, exists := active[session.Key()]; !exists {
			updated = append(updated, endedSession{Session: session, EndedAt: current.At})
		}
	}
	for _, entry := range history {
		if _, exists := active[entry.Key()]; !exists {
			updated = append(updated, entry)
		}
	}
	if len(updated) > limit {
		updated = updated[:limit]
	}
	return updated
}

func formatEndedSession(entry endedSession, now time.Time, text labels) string {
	title := string(entry.Kind) + ": " + entry.User
	if origin := sessionOrigin(entry.Session); origin != "" {
		title += " (" + origin + ")"
	}
	if now.IsZero() {
		now = time.Now()
	}
	ended := formatClock(entry.EndedAt, now, text)
	if entry.StartedAt.IsZero() {
		return title + " " + text.until + " " + ended
	}
	return title + " " + formatClock(entry.StartedAt, now, text) + "–" + ended
}

func updateHistoryItems(items []*systray.MenuItem, history []endedSession, now time.Time, text labels) {
	if len(history) == 0 {
		items[0].SetTitle(text.noneEnded)
		items[0].Disable()
		items[0].Show()
	}
	for index, item := range items {
		if index >= len(history) {
			if index > 0 {
				item.SetTitle("")
				item.Hide()
			}
			continue
		}
		item.SetTitle(formatEndedSession(history[index], now, text))
		item.Show()
		item.Enable()
	}
}
