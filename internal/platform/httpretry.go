package platform

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"runttd/internal/messages"
)

// Transport timeouts bound connection setup and headers. The downloader times
// out only an idle body so a slow transfer can finish.
var downloadClient = &http.Client{
	Transport: newReconnectTransport(&http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 15 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}),
	CheckRedirect: refuseInsecureRedirect,
}

const maxRedirects = 10

// insecureURLError reports a URL that RunTTD refuses to fetch over plain http.
type insecureURLError struct{ url string }

func (e *insecureURLError) Error() string {
	return messages.Text("download.insecure_url", messages.Values{"URL": e.url})
}

// isSecureURL reports whether u may be fetched: https, or http to a loopback IP,
// which never leaves the machine and is what the plain httptest servers use.
func isSecureURL(u *url.URL) bool {
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && ip != nil && ip.IsLoopback()
}

// refuseInsecureRedirect is the redirect policy of every RunTTD client: no hop may
// leave https, and plain http is followed only between loopback addresses.
func refuseInsecureRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New(messages.Text("download.too_many_redirects", messages.Values{"Count": maxRedirects}))
	}
	if !isSecureURL(req.URL) || (req.URL.Scheme != "https" && via[len(via)-1].URL.Scheme == "https") {
		return &insecureURLError{url: req.URL.String()}
	}
	return nil
}

var retryBackoffs = []time.Duration{1 * time.Second, 2 * time.Second}

// maxRetryAfter caps a server's Retry-After. A headless run has no Cancel, so an
// hour-long request must not park a launch; two capped waits add at most 30 s.
var maxRetryAfter = 15 * time.Second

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
		// Compare in seconds first so a huge value cannot overflow the Duration.
		if secs >= int(maxRetryAfter/time.Second) {
			return maxRetryAfter
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return min(d, maxRetryAfter)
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

// isConnectionFailure reports whether a GET failed because no server answered it. A
// failed body read is never a *url.Error, so a timeout there does not count.
func isConnectionFailure(err error) bool {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return false
	}
	var opErr *net.OpError
	return urlErr.Timeout() || (errors.As(err, &opErr) && (opErr.Op == "dial" || opErr.Op == "proxyconnect"))
}

// doGETWithRetry GETs url, retrying only transport errors, 429 and 5xx with
// context-aware backoff. Any other response, such as 404, is returned unchanged, and
// an insecure URL or redirect fails at once. So does a timeout before any connection:
// a host that drops packets would cost every attempt its full wait. The caller must
// close the returned Body.
func doGETWithRetry(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	var lastErr error
	totalAttempts := len(retryBackoffs) + 1

	var nextDelay time.Duration

	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { connected.Store(false) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})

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
		// Only plain http is refused here; any other scheme fails in the transport.
		if req.URL.Scheme == "http" && !isSecureURL(req.URL) {
			return nil, &insecureURLError{url: url}
		}

		if attempt < len(retryBackoffs) {
			nextDelay = retryBackoffs[attempt]
		}

		resp, err := client.Do(req)
		if err != nil {
			var insecure *insecureURLError
			if errors.As(err, &insecure) {
				return nil, err
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() && !connected.Load() {
				return nil, err
			}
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
