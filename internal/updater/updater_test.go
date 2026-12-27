package updater_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/updater"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func httpResp(status int, body []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Header:     make(http.Header),
	}
}

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.1.0", 1},
		{"0.1.0", "0.1.0-dev", 1},
		{"0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"1.0.0", "0.9.9", 1},
	}
	for _, tc := range tests {
		got, err := updater.CompareSemver(tc.a, tc.b)
		if err != nil {
			t.Fatalf("CompareSemver(%q, %q) error = %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckAndApplyUpdateWithChecksumAndSafetyGuard(t *testing.T) {
	newBin := []byte("new-cnc-controller-binary-v0.2.0")
	sum := sha256.Sum256(newBin)
	sumHex := hex.EncodeToString(sum[:])

	assetName := updater.AssetName("linux", "amd64")
	checksums := sumHex + "  " + assetName + "\n"

	relJSON, _ := json.Marshal(map[string]any{
		"tag_name": "v0.2.0",
		"assets": []map[string]string{
			{"name": assetName, "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v0.2.0/" + assetName},
			{"name": "checksums.txt", "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v0.2.0/checksums.txt"},
		},
	})

	client := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/releases/latest"):
			return httpResp(http.StatusOK, relJSON), nil
		case strings.HasSuffix(req.URL.Path, "/checksums.txt"):
			return httpResp(http.StatusOK, []byte(checksums)), nil
		case strings.HasSuffix(req.URL.Path, "/"+assetName):
			return httpResp(http.StatusOK, newBin), nil
		default:
			return httpResp(http.StatusNotFound, nil), nil
		}
	})

	exePath := filepath.Join(t.TempDir(), "cnc-controller")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	machineActive := true
	up, err := updater.New(updater.Config{
		Repo:          "cumminsd/cnc-controller",
		CurrentVer:    "0.1.0-dev",
		GOOS:          "linux",
		GOARCH:        "amd64",
		Executable:    exePath,
		HTTP:          client,
		MachineActive: func() bool { return machineActive },
	})
	if err != nil {
		t.Fatalf("updater.New() error = %v", err)
	}

	info, err := up.Check(context.Background())
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected CheckInfo: %+v", info)
	}

	// Safety guard: must refuse while machine is connected/active.
	if err := up.Apply(context.Background()); err == nil {
		t.Fatal("expected Apply() to fail while machine is active")
	}

	// Disconnect machine -> Apply succeeds and replaces binary atomically.
	machineActive = false
	if err := up.Apply(context.Background()); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	gotBytes, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBytes) != string(newBin) {
		t.Fatalf("replaced binary = %q, want %q", string(gotBytes), string(newBin))
	}
}

func TestApplyRejectsChecksumMismatch(t *testing.T) {
	assetName := updater.AssetName("linux", "amd64")
	relJSON, _ := json.Marshal(map[string]any{
		"tag_name": "v0.2.0",
		"assets": []map[string]string{
			{"name": assetName, "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v0.2.0/" + assetName},
			{"name": "checksums.txt", "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v0.2.0/checksums.txt"},
		},
	})

	client := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(req.URL.Path, "/releases/latest"):
			return httpResp(http.StatusOK, relJSON), nil
		case strings.HasSuffix(req.URL.Path, "/checksums.txt"):
			return httpResp(http.StatusOK, []byte("0000000000000000000000000000000000000000000000000000000000000000  "+assetName+"\n")), nil
		case strings.HasSuffix(req.URL.Path, "/"+assetName):
			return httpResp(http.StatusOK, []byte("tampered-binary")), nil
		default:
			return httpResp(http.StatusNotFound, nil), nil
		}
	})

	exePath := filepath.Join(t.TempDir(), "cnc-controller")
	_ = os.WriteFile(exePath, []byte("old-binary"), 0o755)

	up, err := updater.New(updater.Config{
		Repo:          "cumminsd/cnc-controller",
		CurrentVer:    "0.1.0",
		GOOS:          "linux",
		GOARCH:        "amd64",
		Executable:    exePath,
		HTTP:          client,
		MachineActive: func() bool { return false },
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := up.Apply(context.Background()); err == nil {
		t.Fatal("expected Apply() to reject SHA-256 checksum mismatch")
	}
	// Original binary must remain untouched.
	got, _ := os.ReadFile(exePath)
	if string(got) != "old-binary" {
		t.Fatalf("original binary was modified on checksum failure: %q", string(got))
	}
}

func TestApplyRejectsUntrustedDownloadURL(t *testing.T) {
	assetName := updater.AssetName("linux", "amd64")
	relJSON, _ := json.Marshal(map[string]any{
		"tag_name": "v0.2.0",
		"assets": []map[string]string{
			{"name": assetName, "browser_download_url": "http://evil.example.com/" + assetName},
			{"name": "checksums.txt", "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v0.2.0/checksums.txt"},
		},
	})
	client := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/releases/latest") {
			return httpResp(http.StatusOK, relJSON), nil
		}
		return httpResp(http.StatusNotFound, nil), nil
	})
	exePath := filepath.Join(t.TempDir(), "cnc-controller")
	_ = os.WriteFile(exePath, []byte("old-binary"), 0o755)
	up, err := updater.New(updater.Config{
		Repo:          "cumminsd/cnc-controller",
		CurrentVer:    "0.1.0",
		GOOS:          "linux",
		GOARCH:        "amd64",
		Executable:    exePath,
		HTTP:          client,
		MachineActive: func() bool { return false },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := up.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("expected non-https download URL to be rejected, got: %v", err)
	}
}
