package updatecheck

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	tests := []struct {
		latest     string
		current    string
		wantNewer  bool
		wantParsed bool
	}{
		{latest: "v0.1.7", current: "v0.1.6", wantNewer: true, wantParsed: true},
		{latest: "v0.1.6", current: "0.1.6", wantNewer: false, wantParsed: true},
		{latest: "v0.2.0", current: "v0.1.9", wantNewer: true, wantParsed: true},
		{latest: "v1.0.0", current: "v1.0.0-rc.1", wantNewer: true, wantParsed: true},
		{latest: "v1.0.0-rc.1", current: "v1.0.0", wantNewer: false, wantParsed: true},
		{latest: "v0.1", current: "v0.1.0", wantNewer: false, wantParsed: false},
		{latest: "v0.1.7", current: "dev", wantNewer: false, wantParsed: false},
	}
	for _, tt := range tests {
		gotNewer, gotParsed := newerVersion(tt.latest, tt.current)
		if gotNewer != tt.wantNewer || gotParsed != tt.wantParsed {
			t.Fatalf("newerVersion(%q, %q) = (%v, %v), want (%v, %v)", tt.latest, tt.current, gotNewer, gotParsed, tt.wantNewer, tt.wantParsed)
		}
	}
}

func TestCheckLatestSelectsPlatformAsset(t *testing.T) {
	assetName := archiveAssetName("v0.1.7", "linux", "amd64")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.1.7",
			"html_url": "https://example.test/releases/v0.1.7",
			"assets": []map[string]string{
				{
					"name":                 assetName,
					"browser_download_url": "https://example.test/download/linux-amd64",
				},
			},
		})
	}))
	defer server.Close()

	result, err := CheckLatest(context.Background(), Options{
		CurrentVersion:   "v0.1.6",
		GOOS:             "linux",
		GOARCH:           "amd64",
		LatestReleaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.UpdateAvailable || !result.Comparable {
		t.Fatalf("expected comparable update, got %+v", result)
	}
	if result.AssetName != assetName || result.AssetURL != "https://example.test/download/linux-amd64" {
		t.Fatalf("unexpected asset selection: %+v", result)
	}
}

func TestMaybeNotifySkipsUnknownCurrentVersion(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	var out bytes.Buffer
	MaybeNotify(context.Background(), &out, Options{
		CurrentVersion:   "dev",
		LatestReleaseURL: server.URL,
	})
	if called {
		t.Fatal("expected dev builds to skip automatic network update checks")
	}
	if out.Len() != 0 {
		t.Fatalf("expected no notice, got %q", out.String())
	}
}

func TestMaybeNotifySkipsNonReleaseCurrentVersion(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	var out bytes.Buffer
	MaybeNotify(context.Background(), &out, Options{
		CurrentVersion:   "v0.1.6-1-gabcdef-dirty",
		LatestReleaseURL: server.URL,
	})
	if called {
		t.Fatal("expected non-release builds to skip automatic network update checks")
	}
	if out.Len() != 0 {
		t.Fatalf("expected no notice, got %q", out.String())
	}
}

func TestMaybeNotifyWritesNotice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.1.7",
			"html_url": "https://example.test/releases/v0.1.7",
		})
	}))
	defer server.Close()

	var out bytes.Buffer
	MaybeNotify(context.Background(), &out, Options{
		CurrentVersion:   "v0.1.6",
		LatestReleaseURL: server.URL,
	})
	notice := out.String()
	if !strings.Contains(notice, "Update available") || !strings.Contains(notice, "v0.1.6 -> v0.1.7") {
		t.Fatalf("unexpected notice: %q", notice)
	}
}

func TestSelfUpdateReplacesTargetExecutable(t *testing.T) {
	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "kubernetes-ontology")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	assetName := archiveAssetName("v0.1.7", "linux", "amd64")
	archiveBytes := makeTarGZ(t, "kubernetes-ontology_v0.1.7_linux_amd64/kubernetes-ontology", []byte("new binary"))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v0.1.7",
				"html_url": server.URL + "/releases/v0.1.7",
				"assets": []map[string]string{
					{
						"name":                 assetName,
						"browser_download_url": server.URL + "/asset",
					},
				},
			})
		case "/asset":
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result, err := SelfUpdate(context.Background(), target, Options{
		CurrentVersion:   "v0.1.6",
		GOOS:             "linux",
		GOARCH:           "amd64",
		LatestReleaseURL: server.URL + "/latest",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.UpdatedPath == "" {
		t.Fatalf("expected updated target path, got %+v", result)
	}
	readPath := target
	wantTarget := "new binary"
	if result.Staged {
		readPath = result.UpdatedPath
		wantTarget = "new binary"
	}
	got, err := os.ReadFile(readPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != wantTarget {
		t.Fatalf("target was not replaced: %q", got)
	}
	if !result.Staged {
		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "new binary" {
			t.Fatalf("target was not replaced: %q", got)
		}
	}
}

func makeTarGZ(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(data)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
