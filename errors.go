package tbapi

import "errors"

// Errors that clients can check for with errors.Is.
var (
	// ErrNotAuthenticated means Tabroom did not accept the session and logging
	// in again did not fix it, e.g. because the credentials were rejected.
	ErrNotAuthenticated = errors.New("tabroom: not authenticated")
	// ErrAccessDenied means the logged-in user is not allowed to see the
	// requested resource.
	ErrAccessDenied = errors.New("tabroom: access denied")
)
