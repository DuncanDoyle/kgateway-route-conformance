package kind

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/httpstream"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
)

// maxBody caps how much of a response body the runner reads.
const maxBody = 1 << 20

// errorStreamWait is how long the runner waits for the error stream after a request got no response.
const errorStreamWait = 5 * time.Second

// exchange is the result of one request over its own port-forward connection.
type exchange struct {
	// Response is set when the remote side answered.
	Response *http.Response
	Body     []byte
	// StreamErr is a failure to dial, upgrade or create the streams.
	StreamErr error
	// ReadErr is the failure to read a response from the data stream.
	ReadErr error
	// ErrorStream is the text the error stream carried; empty if none.
	ErrorStream string
}

// forwarder opens port-forward connections to Pods.
type forwarder struct {
	cfg  *rest.Config
	core rest.Interface
}

// dial opens one port-forward connection to pod, WebSocket first and SPDY as
// fallback, as kubectl does. The dialers take no context, so the upgrade runs
// in the background and a cancelled ctx abandons it.
func (f forwarder) dial(ctx context.Context, namespace, pod string) (httpstream.Connection, error) {
	type result struct {
		conn httpstream.Connection
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		conn, err := f.upgrade(namespace, pod)
		ch <- result{conn, err}
	}()
	select {
	case r := <-ch:
		return r.conn, r.err
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.conn != nil {
				r.conn.Close()
			}
		}()
		return nil, fmt.Errorf("port-forward upgrade: %w", ctx.Err())
	}
}

func (f forwarder) upgrade(namespace, pod string) (httpstream.Connection, error) {
	u := f.core.Post().Resource("pods").Namespace(namespace).Name(pod).SubResource("portforward").URL()
	tr, up, err := spdy.RoundTripperFor(f.cfg)
	if err != nil {
		return nil, err
	}
	spdyDialer := spdy.NewDialer(up, &http.Client{Transport: tr}, http.MethodPost, u)
	wsDialer, err := portforward.NewSPDYOverWebsocketDialer(u, f.cfg)
	if err != nil {
		return nil, err
	}
	d := portforward.NewFallbackDialer(wsDialer, spdyDialer, func(err error) bool {
		return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
	})
	conn, proto, err := d.Dial(portforward.PortForwardProtocolV1Name)
	if err != nil {
		return nil, err
	}
	if proto != portforward.PortForwardProtocolV1Name {
		conn.Close()
		return nil, fmt.Errorf("port-forward negotiated protocol %q", proto)
	}
	return conn, nil
}

// do sends raw as one HTTP/1.1 request to port in pod on a new connection and
// reads the first response. Each call has its own connection, because any
// error-stream message closes the whole connection (D-030).
func (f forwarder) do(ctx context.Context, namespace, pod string, port int, raw []byte, method string) exchange {
	conn, err := f.dial(ctx, namespace, pod)
	if err != nil {
		return exchange{StreamErr: err}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	h := http.Header{}
	h.Set(corev1.StreamType, corev1.StreamTypeError)
	h.Set(corev1.PortHeader, strconv.Itoa(port))
	h.Set(corev1.PortForwardRequestIDHeader, "0")
	errStream, err := conn.CreateStream(h)
	if err != nil {
		return exchange{StreamErr: fmt.Errorf("create error stream: %w", err)}
	}
	errStream.Close()
	errText := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(errStream)
		errText <- strings.TrimSpace(string(b))
	}()

	h.Set(corev1.StreamType, corev1.StreamTypeData)
	data, err := conn.CreateStream(h)
	if err != nil {
		return exchange{StreamErr: fmt.Errorf("create data stream: %w", err)}
	}
	if _, err := data.Write(raw); err != nil {
		return f.noResponse(ctx, fmt.Errorf("write request: %w", err), errText)
	}
	resp, err := http.ReadResponse(bufio.NewReader(data), &http.Request{Method: method})
	if err != nil {
		data.Reset()
		return f.noResponse(ctx, err, errText)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	resp.Body.Close()
	data.Reset()
	if err != nil {
		return exchange{Response: resp, ReadErr: fmt.Errorf("read body: %w", err)}
	}
	return exchange{Response: resp, Body: body}
}

// noResponse waits a short time for the error stream to report why there was no response.
func (f forwarder) noResponse(ctx context.Context, readErr error, errText <-chan string) exchange {
	ex := exchange{ReadErr: readErr}
	t := time.NewTimer(errorStreamWait)
	defer t.Stop()
	select {
	case s := <-errText:
		ex.ErrorStream = s
	case <-t.C:
	case <-ctx.Done():
	}
	return ex
}

// get sends a GET for path to port in pod and returns a 200 body.
func (f forwarder) get(ctx context.Context, namespace, pod string, port int, path string) ([]byte, error) {
	ex := f.do(ctx, namespace, pod, port, rawRequest(http.MethodGet, "localhost", path, nil), http.MethodGet)
	switch {
	case ex.StreamErr != nil:
		return nil, ex.StreamErr
	case ex.Response == nil:
		return nil, fmt.Errorf("GET %s: %v %s", path, ex.ReadErr, ex.ErrorStream)
	case ex.ReadErr != nil:
		return nil, ex.ReadErr
	case ex.Response.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GET %s: status %d", path, ex.Response.StatusCode)
	}
	return ex.Body, nil
}

// rawRequest writes an HTTP/1.1 request with the path exactly as given.
func rawRequest(method, host, path string, headers map[string]string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\nHost: %s\r\n", method, path, host)
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(&b, "%s: %s\r\n", k, headers[k])
	}
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		b.WriteString("Content-Length: 0\r\n")
	}
	b.WriteString("Connection: close\r\n\r\n")
	return []byte(b.String())
}

// errNoServingPod means the Gateway does not have exactly one ready proxy Pod.
var errNoServingPod = errors.New("no single ready proxy Pod")
