// Package gate evaluates print-release policies before automatic forwarding.
package gate

import (
	"context"
	"log"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/directory"
	"github.com/carlosrabelo/denali/server/server/internal/job"
)

const liveTimeout = 5 * time.Second

// SessionChecker reports whether a user has an active session on a workstation.
type SessionChecker interface {
	Allows(user, machine string) bool
}

// Gate evaluates whether a print job should be forwarded automatically or held.
type Gate struct {
	Dir      directory.Directory
	Book     *directory.Book
	Sessions SessionChecker
	Denied   func(user string) bool
	Quota    func(item job.Job) (bool, string)
}

// Allow decides whether item may be forwarded automatically, returning a hold
// reason tag when denied.
func (g *Gate) Allow(item job.Job) (bool, string) {
	if g == nil {
		return false, ""
	}
	if g.Denied != nil && g.Denied(item.User) {
		return false, "blocked"
	}
	if g.Quota != nil {
		ok, reason := g.Quota(item)
		if !ok {
			if reason == "" {
				reason = "quota"
			}
			return false, reason
		}
	}
	if g.Sessions != nil && g.Sessions.Allows(item.User, item.Machine) {
		return true, ""
	}
	if g.Book != nil {
		return g.Book.Allow(item.User)
	}
	if g.Dir != nil {
		ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
		defer cancel()

		ok, err := g.Dir.Enabled(ctx, item.User)
		if err != nil {
			log.Printf("directory check for %q: %v", item.User, err)
			return false, ""
		}
		return ok, ""
	}
	return false, ""
}
