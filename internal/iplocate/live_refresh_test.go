package iplocate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/config"
)

func TestLiveDownloadIPv6(t *testing.T) {
	if os.Getenv("FONU_LIVE_GEO") != "1" {
		t.Skip("set FONU_LIVE_GEO=1 to download official databases")
	}
	dir := t.TempDir()
	svc := New(config.Config{DataDir: dir})
	if err := os.MkdirAll(filepath.Join(dir, "geo"), 0755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "geo", "ip2region_v6.xdb")
	ctx, cancel := context.WithTimeout(context.Background(), xdbFamilyTimeout(true))
	defer cancel()
	start := time.Now()
	if err := svc.downloadOfficial(ctx, dest, true); err != nil {
		t.Fatalf("IPv6 download failed after %s: %v", time.Since(start).Round(time.Millisecond), err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("IPv6 downloaded bytes=%d elapsed=%s", info.Size(), time.Since(start).Round(time.Millisecond))
}
