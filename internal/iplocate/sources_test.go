package iplocate

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/settings"
)

func TestXDBDownloadURLsSkipDeadMirror(t *testing.T) {
	for _, name := range []string{"ip2region_v4.xdb", "ip2region_v6.xdb"} {
		urls := xdbDownloadURLs(name, "")
		if len(urls) < 3 {
			t.Fatalf("%s sources=%v", name, urls)
		}
		if urls[0] != xdbBaseURL+name {
			t.Fatalf("%s first source=%s", name, urls[0])
		}
		joined := strings.Join(urls, "\n")
		if strings.Contains(joined, "ghfast.top") {
			t.Fatalf("%s still uses ghfast.top: %v", name, urls)
		}
		if !strings.Contains(joined, "gh-proxy.com") || !strings.Contains(joined, "gh-proxy.org") {
			t.Fatalf("%s missing fallback proxies: %v", name, urls)
		}
	}
	v4 := strings.Join(xdbDownloadURLs("ip2region_v4.xdb", ""), "\n")
	if !strings.Contains(v4, "cdn.jsdelivr.net") {
		t.Fatalf("IPv4 should include jsDelivr: %s", v4)
	}
	v6 := strings.Join(xdbDownloadURLs("ip2region_v6.xdb", ""), "\n")
	if strings.Contains(v6, "cdn.jsdelivr.net") {
		t.Fatalf("IPv6 exceeds jsDelivr GitHub file limit: %s", v6)
	}
}

func TestXDBDownloadURLsHonorCustomProxy(t *testing.T) {
	urls := xdbDownloadURLs("ip2region_v4.xdb", "https://example.proxy.test")
	want := "https://example.proxy.test/" + xdbBaseURL + "ip2region_v4.xdb"
	if len(urls) < 2 || urls[1] != want {
		t.Fatalf("custom proxy source=%v want %s", urls, want)
	}
}

func TestNormalizeGitHubProxy(t *testing.T) {
	got, err := NormalizeGitHubProxy(" gh-proxy.com/ ")
	if err != nil || got != "https://gh-proxy.com" {
		t.Fatalf("got %q %v", got, err)
	}
	if got, err = NormalizeGitHubProxy(""); err != nil || got != "" {
		t.Fatalf("empty got %q %v", got, err)
	}
	if _, err = NormalizeGitHubProxy("ftp://example.test"); err == nil {
		t.Fatal("accepted unsupported scheme")
	}
}

func TestSaveGitHubProxyPersistsNormalizedPrefix(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	svc := New(config.Config{DataDir: t.TempDir()})
	svc.SetSettings(settings.NewStore(conn))
	if svc.GitHubProxy(ctx) != DefaultGitHubProxy {
		t.Fatalf("unset proxy=%q", svc.GitHubProxy(ctx))
	}
	got, err := svc.SaveGitHubProxy(ctx, " gh-proxy.com/ ")
	if err != nil || got != "https://gh-proxy.com" {
		t.Fatalf("saved %q %v", got, err)
	}
	if svc.GitHubProxy(ctx) != "https://gh-proxy.com" {
		t.Fatalf("loaded %q", svc.GitHubProxy(ctx))
	}
	urls := xdbDownloadURLs("ip2region_v4.xdb", svc.savedGitHubProxy(ctx))
	want := "https://gh-proxy.com/" + xdbBaseURL + "ip2region_v4.xdb"
	if len(urls) < 2 || urls[1] != want {
		t.Fatalf("download sources=%v want %s", urls, want)
	}
	if _, err = svc.SaveGitHubProxy(ctx, "ftp://example.test"); err == nil {
		t.Fatal("accepted unsupported scheme")
	}
	cleared, err := svc.SaveGitHubProxy(ctx, "")
	if err != nil || cleared != "" || svc.GitHubProxy(ctx) != "" {
		t.Fatalf("cleared proxy=%q %v", cleared, err)
	}
}

func TestGitHubProxyURL(t *testing.T) {
	official := xdbBaseURL + "ip2region_v4.xdb"
	if got := githubProxyURL("gh-proxy.com", official); got != "https://gh-proxy.com/"+official {
		t.Fatalf("got %s", got)
	}
	if githubProxyURL("", official) != "" || githubProxyURL("https://gh-proxy.com/", "") != "" {
		t.Fatal("empty input should skip proxy")
	}
}
