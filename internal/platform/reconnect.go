package platform

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

// reusedConnWait is how long a reused connection may stay silent before the request
// goes out again on a new one.
var reusedConnWait = 3 * time.Second

// reconnectTransport replaces a reused connection that died while idle, which otherwise
// looks like a slow server and costs a full timeout. The second try has no such limit, so
// a live but slow server still gets all its time.
type reconnectTransport struct {
	base atomic.Pointer[http.Transport] // nil means http.DefaultTransport
}

func newReconnectTransport(base *http.Transport) *reconnectTransport {
	t := &reconnectTransport{}
	t.base.Store(base)
	return t
}

func (t *reconnectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	held := t.base.Load()
	base := held
	if base == nil {
		base = http.DefaultTransport.(*http.Transport)
	}
	ctx, abandon := context.WithCancel(req.Context())
	var silence atomic.Pointer[time.Timer]
	resp, err := base.RoundTrip(req.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(conn httptrace.GotConnInfo) {
			if conn.Reused && silence.Load() == nil {
				silence.Store(time.AfterFunc(reusedConnWait, abandon))
			}
		},
	})))
	if timer := silence.Load(); timer == nil || timer.Stop() {
		return resp, err
	}
	if err == nil {
		resp.Body.Close()
	}
	// HTTP/2 would send the second try down the same connection, so start a new pool. It
	// fails to swap only when another request has already done so.
	t.base.CompareAndSwap(held, base.Clone())
	base.CloseIdleConnections()
	return t.base.Load().RoundTrip(req)
}
