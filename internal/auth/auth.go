// Package auth is the single point where the current user is resolved.
//
// There is no login yet: the app serves one local user. When authentication
// is added later, only this package (and the middleware feeding its context)
// must change — everything else already receives a user id.
package auth

import "context"

// LocalUserID is the id of the built-in local user, created on first startup.
const LocalUserID int64 = 1

// CurrentUser returns the id of the user performing the request.
// Today it is a constant; later it will read the authenticated identity
// from the context.
func CurrentUser(_ context.Context) int64 {
	return LocalUserID
}
