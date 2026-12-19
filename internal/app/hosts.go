package app

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/mlc911/mlcsshtrayagent/internal/monitor"
)

const (
	hostLookupTimeout = 2 * time.Second
	// hostRetryAfter is how long an address without a name is left alone
	// before the name server is asked again.
	hostRetryAfter = 5 * time.Minute
)

type hostEntry struct {
	name      string
	checkedAt time.Time
}

// hostResolver finds the computer name for an IP address by reverse DNS and
// remembers the answer, so each address costs one query. It is used from the
// monitor goroutine only.
type hostResolver struct {
	cache  map[string]hostEntry
	lookup func(ctx context.Context, address string) ([]string, error)
	now    func() time.Time
}

func newHostResolver() *hostResolver {
	return &hostResolver{
		cache:  make(map[string]hostEntry),
		lookup: net.DefaultResolver.LookupAddr,
		now:    time.Now,
	}
}

// fill sets ClientName on the sessions that have an IP address but no name.
func (r *hostResolver) fill(snapshot *monitor.Snapshot) {
	for index := range snapshot.Sessions {
		session := &snapshot.Sessions[index]
		if session.ClientName == "" && net.ParseIP(session.Address) != nil {
			session.ClientName = r.name(session.Address)
		}
	}
}

func (r *hostResolver) name(address string) string {
	now := r.now()
	if entry, known := r.cache[address]; known && (entry.name != "" || now.Sub(entry.checkedAt) < hostRetryAfter) {
		return entry.name
	}

	ctx, cancel := context.WithTimeout(context.Background(), hostLookupTimeout)
	defer cancel()
	name := ""
	if names, err := r.lookup(ctx, address); err == nil && len(names) > 0 {
		name = strings.TrimSuffix(names[0], ".")
	}
	r.cache[address] = hostEntry{name: name, checkedAt: now}
	return name
}
