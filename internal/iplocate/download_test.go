package iplocate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type slowReader struct {
	data  []byte
	delay time.Duration
}

func (r *slowReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	time.Sleep(r.delay)
	p[0] = r.data[0]
	r.data = r.data[1:]
	return 1, nil
}

func TestCopyWithStallKeepsSlowTransfer(t *testing.T) {
	var buf bytes.Buffer
	n, err := copyWithStall(context.Background(), &buf, &slowReader{data: []byte("abcdef"), delay: 20 * time.Millisecond}, 80*time.Millisecond, nil, 6, time.Second)
	if err != nil || n != 6 || buf.String() != "abcdef" {
		t.Fatalf("n=%d err=%v buf=%q", n, err, buf.String())
	}
}

func TestCopyWithStallDetectsIdleBody(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	<-started
	start := time.Now()
	_, err = copyWithStall(context.Background(), io.Discard, resp.Body, 50*time.Millisecond, resp.Body, 0, time.Second)
	if err == nil {
		t.Fatal("expected stall error")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("stall detection took too long: %s", time.Since(start))
	}
	if mapped := stallError(context.Background(), err); mapped == nil || mapped.Error() != "database download stalled" {
		t.Fatalf("mapped=%v from %v", mapped, err)
	}
}

func TestGeoDownloadMessage(t *testing.T) {
	if got := geoDownloadMessage(context.Canceled); got != "下载已中断" {
		t.Fatalf("canceled=%q", got)
	}
	if got := geoDownloadMessage(context.DeadlineExceeded); got != "下载超时" {
		t.Fatalf("deadline=%q", got)
	}
	if got := geoDownloadMessage(errors.New("database download HTTP 403")); got != "database download HTTP 403" {
		t.Fatalf("plain=%q", got)
	}
}

func TestIPv6SourceTimeoutOutlastsLargeFile(t *testing.T) {
	if xdbSourceTimeout(true) <= 40*time.Second {
		t.Fatalf("IPv6 source timeout still too short: %s", xdbSourceTimeout(true))
	}
	if xdbFamilyTimeout(true) <= xdbSourceTimeout(true) {
		t.Fatalf("IPv6 family timeout %s must exceed source timeout %s", xdbFamilyTimeout(true), xdbSourceTimeout(true))
	}
	if RefreshTimeout() <= xdbFamilyTimeout(false)+xdbFamilyTimeout(true) {
		t.Fatalf("refresh timeout %s must cover sequential family updates", RefreshTimeout())
	}
}

func TestDownloadTooSlow(t *testing.T) {
	if downloadTooSlow(400*1024, 37*1024*1024, 8*time.Second, 3*time.Minute) != true {
		t.Fatal("slow GitHub IPv6 transfer should fail over")
	}
	if downloadTooSlow(8*1024*1024, 37*1024*1024, 8*time.Second, 3*time.Minute) {
		t.Fatal("fast proxy transfer should continue")
	}
}
