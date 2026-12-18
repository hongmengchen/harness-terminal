package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The registry is optional while existing installations migrate. Only the four
// built-in repositories are mapped; custom tools retain their own sources.
var npmRegistryURL = "https://registry.npmjs.org/"
var npmVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func npmPackage(t tool) string {
	if t.Custom {
		return ""
	}
	for _, entry := range []struct{ key, repo, name string }{
		{"hmck", "hongmengchen/harness-terminal", "harness-terminal"},
		{"argo-token", "hongmengchen/argo-token", "argo-token"},
		{"kube-token", "hongmengchen/kube-token", "kube-token"},
		{"npm-token", "hongmengchen/npm-token", "npm-token"},
	} {
		if t.Key == entry.key && t.Repo == entry.repo {
			return "@hongmengchen/" + entry.name
		}
	}
	return ""
}

type npmRelease struct {
	Version string `json:"version"`
	Dist    struct {
		Tarball   string `json:"tarball"`
		Integrity string `json:"integrity"`
	} `json:"dist"`
}

func npmMetadata(t tool, version string) (npmRelease, error) {
	var result npmRelease
	name := npmPackage(t)
	if name == "" {
		return result, fmt.Errorf("no npm source")
	}
	if version != "latest" && !npmVersionPattern.MatchString(version) {
		return result, fmt.Errorf("invalid npm version")
	}
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(npmRegistryURL, "/")+"/"+url.PathEscape(name)+"/"+version, nil)
	if err != nil {
		return result, err
	}
	resp, err := apiClient.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("npm registry: %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return result, err
	}
	if !npmVersionPattern.MatchString(result.Version) || (version != "latest" && result.Version != version) {
		return result, fmt.Errorf("invalid npm version response")
	}
	return result, nil
}

// A registry error can fall back to the old release. Once a registry version
// exists, any download or integrity error is fatal rather than silently ignored.
func fetchNpmBinary(t tool, ver, asset, dir string, on progressFunc) (string, bool, error) {
	if npmPackage(t) == "" {
		return "", false, nil
	}
	meta, err := npmMetadata(t, ver)
	if err != nil {
		return "", false, nil
	}
	u, err := url.Parse(meta.Dist.Tarball)
	registry, registryErr := url.Parse(npmRegistryURL)
	if err != nil || registryErr != nil || u.Scheme != "https" || u.Host != registry.Host {
		return "", true, fmt.Errorf("invalid npm tarball URL")
	}
	want, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(meta.Dist.Integrity, "sha512-"))
	if err != nil || !strings.HasPrefix(meta.Dist.Integrity, "sha512-") || len(want) != sha512.Size {
		return "", true, fmt.Errorf("invalid npm integrity")
	}
	tgz, err := downloadAsset(u.String(), dir, on)
	if err != nil {
		return "", true, err
	}
	defer os.Remove(tgz)
	f, err := os.Open(tgz)
	if err != nil {
		return "", true, err
	}
	hash := sha512.New()
	_, err = io.Copy(hash, f)
	f.Close()
	if err != nil {
		return "", true, err
	}
	if subtle.ConstantTimeCompare(hash.Sum(nil), want) != 1 {
		return "", true, fmt.Errorf("npm integrity mismatch")
	}
	f, err = os.Open(tgz)
	if err != nil {
		return "", true, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return "", true, err
	}
	defer z.Close()
	reader := tar.NewReader(z)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", true, err
		}
		if header.Name != "package/bin/"+asset {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size < 100000 || header.Size > 200<<20 {
			return "", true, fmt.Errorf("invalid npm executable")
		}
		out, err := os.CreateTemp(dir, ".hmck-npm-*")
		if err != nil {
			return "", true, err
		}
		name := out.Name()
		_, err = io.Copy(out, reader)
		closeErr := out.Close()
		if err != nil || closeErr != nil {
			os.Remove(name)
			if err == nil {
				err = closeErr
			}
			return "", true, err
		}
		if err = os.Chmod(name, 0755); err != nil {
			os.Remove(name)
			return "", true, err
		}
		return filepath.Clean(name), true, nil
	}
	return "", true, fmt.Errorf("npm package missing %s", asset)
}

// Recheck the cached executable against a freshly authenticated npm tarball
// before installation. Cache files can be changed after the initial download.
func verifyNpmCachedBinary(t tool, ver, asset, cached, dir string) (bool, error) {
	verified, used, err := fetchNpmBinary(t, ver, asset, dir, nil)
	if err != nil || !used {
		return used, err
	}
	defer os.Remove(verified)
	digest := func(name string) ([]byte, error) {
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		h := sha256.New()
		if _, err := io.Copy(h, file); err != nil {
			return nil, err
		}
		return h.Sum(nil), nil
	}
	want, err := digest(verified)
	if err != nil {
		return true, err
	}
	got, err := digest(cached)
	if err != nil {
		return true, err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return true, fmt.Errorf("npm cached executable checksum mismatch")
	}
	return true, nil
}
