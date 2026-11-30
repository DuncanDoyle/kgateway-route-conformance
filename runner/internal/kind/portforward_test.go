package kind

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestDialCancelClosesStalledUpgrade(t *testing.T) {
	// An API server that accepts the upgrade request and never answers.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	closed := make(chan struct{})
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		io.Copy(io.Discard, c) // returns when the client closes the connection
		close(closed)
	}()
	cfg := &rest.Config{Host: "http://" + l.Addr().String()}
	kube, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	f := forwarder{cfg: cfg, core: kube.CoreV1().RESTClient()}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	ex := f.do(ctx, "ns", "pod", 8080, rawRequest("GET", "example.com", "/", nil), "GET")
	if ex.StreamErr == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("stream error %v after %s", ex.StreamErr, time.Since(start))
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the stalled upgrade connection was not closed")
	}
}
