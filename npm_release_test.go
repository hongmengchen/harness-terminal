package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNpmReleaseDownloadAndIntegrity(t *testing.T) {
	binary := make([]byte, 150000)
	if _, err := rand.Read(binary); err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	z := gzip.NewWriter(&archive)
	tw := tar.NewWriter(z)
	if err := tw.WriteHeader(&tar.Header{Name: "package/bin/hmck_windows_amd64.exe", Mode: 0755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha512.Sum512(archive.Bytes())
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".tgz") {
			_, _ = w.Write(archive.Bytes())
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"version": "1.2.3", "dist": map[string]string{"tarball": server.URL + "/file.tgz", "integrity": integrity}})
	}))
	defer server.Close()
	oldURL, oldAPI, oldDownload := npmRegistryURL, apiClient, downloadClient
	npmRegistryURL, apiClient, downloadClient = server.URL, server.Client(), server.Client()
	defer func() { npmRegistryURL, apiClient, downloadClient = oldURL, oldAPI, oldDownload }()
	tool := tool{Key: "hmck", Repo: "hongmengchen/harness-terminal"}
	tag, err := latestTag(tool)
	if err != nil || tag != "v1.2.3" {
		t.Fatalf("tag=%q err=%v", tag, err)
	}
	file, used, err := fetchNpmBinary(tool, "1.2.3", "hmck_windows_amd64.exe", t.TempDir(), nil)
	if err != nil || !used {
		t.Fatalf("used=%v err=%v", used, err)
	}
	got, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, binary) {
		t.Fatalf("binary mismatch: %v", err)
	}
	used, err = verifyNpmCachedBinary(tool, "1.2.3", "hmck_windows_amd64.exe", file, t.TempDir())
	if !used || err != nil {
		t.Fatalf("cached binary verification: used=%v err=%v", used, err)
	}
	if err := os.WriteFile(file, []byte("modified cache"), 0600); err != nil {
		t.Fatal(err)
	}
	used, err = verifyNpmCachedBinary(tool, "1.2.3", "hmck_windows_amd64.exe", file, t.TempDir())
	if !used || err == nil || !strings.Contains(err.Error(), "cached executable checksum mismatch") {
		t.Fatalf("modified cache: used=%v err=%v", used, err)
	}
	integrity = "sha512-" + base64.StdEncoding.EncodeToString(make([]byte, sha512.Size))
	_, used, err = fetchNpmBinary(tool, "1.2.3", "hmck_windows_amd64.exe", t.TempDir(), nil)
	if !used || err == nil || !strings.Contains(err.Error(), "integrity mismatch") {
		t.Fatalf("used=%v err=%v", used, err)
	}
	tool.Custom = true
	if npmPackage(tool) != "" {
		t.Fatal("custom tool must not use built-in npm mapping")
	}
}

func TestNpmReleaseMissingReturnsError(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()
	oldURL, oldAPI := npmRegistryURL, apiClient
	npmRegistryURL, apiClient = server.URL, server.Client()
	defer func() { npmRegistryURL, apiClient = oldURL, oldAPI }()
	tl := tool{Key: "argo-token", Repo: "hongmengchen/argo-token"}
	tag, err := latestTag(tl)
	if err == nil || tag != "" {
		t.Fatalf("tag=%q err=%v", tag, err)
	}
	_, used, err := fetchNpmBinary(tl, "2.3.4", "argo-token_windows_amd64.exe", t.TempDir(), nil)
	if !used || err == nil {
		t.Fatalf("used=%v err=%v", used, err)
	}
}

func TestNpmManagedHostKeepsToolsOutsidePackage(t *testing.T) {
	home := t.TempDir()
	oldHome := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = oldHome })
	t.Setenv("HMCK_NPM_MANAGED", "1")
	dir, err := installDir()
	if err != nil || dir != filepath.Join(home, ".local", "bin") {
		t.Fatalf("installDir=%q err=%v", dir, err)
	}
	_, err = installTool(toolState{Tool: tool{Self: true}}, nil)
	if err == nil || !strings.Contains(err.Error(), "npm update -g") {
		t.Fatalf("npm-managed self update should be delegated: %v", err)
	}
	result := uninstallTool(tool{Self: true}, false)
	if !strings.Contains(result.Err, "npm uninstall -g") {
		t.Fatalf("npm-managed uninstall should be delegated: %q", result.Err)
	}
}
