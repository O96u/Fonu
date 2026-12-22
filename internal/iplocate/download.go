package iplocate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	xdbHeaderTimeout     = 20 * time.Second
	xdbStallTimeout      = 20 * time.Second
	xdbSlowAfter         = 8 * time.Second
	xdbIPv4SourceTimeout = 90 * time.Second
	xdbIPv6SourceTimeout = 3 * time.Minute
	xdbIPv4FamilyTimeout = 4 * time.Minute
	xdbIPv6FamilyTimeout = 8 * time.Minute
	xdbRefreshTimeout    = 13 * time.Minute
	xdbRestoreTimeout    = 8 * time.Minute
)

func newXDBHTTPClient() *http.Client {
	transport := http.DefaultTransport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		cloned := base.Clone()
		cloned.ResponseHeaderTimeout = xdbHeaderTimeout
		transport = cloned
	}
	return &http.Client{Transport: transport}
}

func xdbSourceTimeout(v6 bool) time.Duration {
	if v6 {
		return xdbIPv6SourceTimeout
	}
	return xdbIPv4SourceTimeout
}

func xdbFamilyTimeout(v6 bool) time.Duration {
	if v6 {
		return xdbIPv6FamilyTimeout
	}
	return xdbIPv4FamilyTimeout
}

func RefreshTimeout() time.Duration { return xdbRefreshTimeout }
func RestoreTimeout() time.Duration { return xdbRestoreTimeout }

func geoDownloadMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "下载已中断"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "下载超时"
	}
	return err.Error()
}

func copyWithStall(ctx context.Context, dst io.Writer, src io.Reader, stall time.Duration, closer io.Closer, total int64, budget time.Duration) (int64, error) {
	if stall <= 0 {
		stall = xdbStallTimeout
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(stall, func() {
		cancel()
		if closer != nil {
			_ = closer.Close()
		}
	})
	defer timer.Stop()
	buf := make([]byte, 32*1024)
	var n int64
	start := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		nr, readErr := src.Read(buf)
		if nr > 0 {
			timer.Reset(stall)
			nw, writeErr := dst.Write(buf[:nr])
			n += int64(nw)
			if writeErr != nil {
				return n, writeErr
			}
			if nw != nr {
				return n, io.ErrShortWrite
			}
			if downloadTooSlow(n, total, time.Since(start), budget) {
				if closer != nil {
					_ = closer.Close()
				}
				return n, fmt.Errorf("database download too slow")
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return n, nil
			}
			if ctx.Err() != nil {
				return n, ctx.Err()
			}
			return n, readErr
		}
	}
}

func downloadTooSlow(n, total int64, elapsed, budget time.Duration) bool {
	if total <= 0 || n <= 0 || budget <= 0 || elapsed < xdbSlowAfter {
		return false
	}
	projected := time.Duration(float64(elapsed) * float64(total) / float64(n))
	return projected > budget
}

func stallError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("database download stalled")
	}
	return err
}
