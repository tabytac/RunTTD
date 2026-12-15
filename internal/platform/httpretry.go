package platform

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"runttd/internal/messages"
)

// downloadClient has no total timeout, so a slow archive transfer is never cut off.
// Transport timeouts and the caller's context deadline bound it instead.
var downloadClient = &http.Client{
	Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 15 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

var retryBackoffs = []time.Duration{1 * time.Second, 2 * time.Second}

func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

func retryAfterDelay(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}
	v := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if v == "" {
		return 0
	}
	// RFC 7231 allows Retry-After as either delay-seconds or an HTTP-date.
	if secs, err := strconv.Atoi(v); err == nil {
		if secs < 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// doGETWithRetry GETs url, retrying only transport errors, 429 and 5xx with
// context-aware backoff. Any other response, such as 404, is returned unchanged.
// The caller must close the returned Body.
func doGETWithRetry(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	var lastErr error
	totalAttempts := len(retryBackoffs) + 1

	var nextDelay time.Duration

	for attempt := 0; attempt < totalAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepCtx(ctx, nextDelay); err != nil {
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, err
			}
		}

		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}

		if attempt < len(retryBackoffs) {
			nextDelay = retryBackoffs[attempt]
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		if isRetryableStatus(resp.StatusCode) {
			lastErr = errors.New(messages.Text("download.request_http_status", messages.Values{"URL": url, "Status": resp.StatusCode}))
			if ra := retryAfterDelay(resp); ra > nextDelay {
				nextDelay = ra
			}
			resp.Body.Close()
			continue
		}

		return resp, nil
	}

	if lastErr == nil {
		lastErr = errors.New(messages.Text("download.retries_exhausted", messages.Values{"URL": url}))
	}
	return nil, lastErr
}
