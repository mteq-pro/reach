package check

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"time"
)

// HTTPRequest sends a GET over the connection and reads the status of
// the answer. A 5xx status fails the step. A 404 or a redirect
// doesn't, because the server answered.
type HTTPRequest struct{}

func (HTTPRequest) Name() string { return "http" }

func (HTTPRequest) Needed(*Attempt) bool { return true }

func (HTTPRequest) Run(ctx context.Context, attempt *Attempt) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, attempt.Target.String(), nil)
	if err != nil {
		return err
	}
	request.Close = true // "Connection: close": one request per connection

	// A connection takes no context. When ctx ends, a deadline in the
	// past makes the blocked write or read return at once.
	connection := attempt.Connection
	stopWatching := context.AfterFunc(ctx, func() { connection.SetDeadline(time.Now()) })
	defer stopWatching()

	if err := request.Write(connection); err != nil {
		return err
	}
	response, err := http.ReadResponse(bufio.NewReader(connection), request)
	if err != nil {
		return err
	}
	// The body is never read: closing the connection, at the end of the check, discards it.
	attempt.StatusCode = response.StatusCode
	if response.StatusCode >= 500 {
		return errors.New(response.Status)
	}
	return nil
}
