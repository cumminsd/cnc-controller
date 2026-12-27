package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// HTTPClient abstracts HTTP requests for dependency injection.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Config configures the GitHub Releases OTA updater.
type Config struct {
	Repo          string
	CurrentVer    string
	GOOS          string
	GOARCH        string
	Executable    string
	HTTP          HTTPClient
	MachineActive func() bool
}

// CheckInfo summarizes whether a newer GitHub release is available.
type CheckInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	AssetName       string `json:"assetName"`
}

// Updater checks GitHub Releases and applies SHA-256-verified binary updates.
type Updater struct {
	cfg Config
}

// New validates Config and constructs an Updater.
func New(cfg Config) (*Updater, error) {
	if cfg.Repo == "" || cfg.CurrentVer == "" {
		return nil, fmt.Errorf("updater repo and currentVer are required")
	}
	if cfg.GOOS == "" || cfg.GOARCH == "" || cfg.Executable == "" {
		return nil, fmt.Errorf("updater GOOS, GOARCH, and Executable are required")
	}
	if cfg.HTTP == nil {
		return nil, fmt.Errorf("updater HTTP client is required")
	}
	if cfg.MachineActive == nil {
		return nil, fmt.Errorf("updater MachineActive guard is required")
	}
	return &Updater{cfg: cfg}, nil
}

// AssetName returns the expected release binary filename for goos/goarch.
func AssetName(goos, goarch string) string {
	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	return fmt.Sprintf("cnc-controller-%s-%s%s", goos, goarch, ext)
}

// CompareSemver compares two semantic versions (e.g. "0.2.0" vs "0.1.0-dev").
// A clean release X.Y.Z is considered newer than X.Y.Z-dev.
func CompareSemver(a, b string) (int, error) {
	pa, devA, err := parseSemver(a)
	if err != nil {
		return 0, err
	}
	pb, devB, err := parseSemver(b)
	if err != nil {
		return 0, err
	}
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1, nil
		}
		if pa[i] < pb[i] {
			return -1, nil
		}
	}
	if !devA && devB {
		return 1, nil
	}
	if devA && !devB {
		return -1, nil
	}
	return 0, nil
}

func parseSemver(v string) ([3]int, bool, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	base, pre, hasPre := strings.Cut(v, "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 {
		return [3]int{}, false, fmt.Errorf("invalid semver %q", v)
	}
	var nums [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false, fmt.Errorf("invalid semver %q", v)
		}
		nums[i] = n
	}
	return nums, hasPre && pre != "", nil
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func (u *Updater) fetchLatest(ctx context.Context) (githubRelease, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", u.cfg.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := u.cfg.HTTP.Do(req)
	if err != nil {
		return githubRelease{}, fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("GitHub releases API returned %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return githubRelease{}, fmt.Errorf("decode release JSON: %w", err)
	}
	return rel, nil
}

// Check queries GitHub Releases for a newer version matching the host platform.
func (u *Updater) Check(ctx context.Context) (CheckInfo, error) {
	rel, err := u.fetchLatest(ctx)
	if err != nil {
		return CheckInfo{}, err
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	cmp, err := CompareSemver(latest, u.cfg.CurrentVer)
	if err != nil {
		return CheckInfo{}, err
	}
	return CheckInfo{
		CurrentVersion:  u.cfg.CurrentVer,
		LatestVersion:   latest,
		UpdateAvailable: cmp > 0,
		AssetName:       AssetName(u.cfg.GOOS, u.cfg.GOARCH),
	}, nil
}

// Apply downloads, verifies SHA-256 checksums, and atomically replaces the executable.
func (u *Updater) Apply(ctx context.Context) error {
	if u.cfg.MachineActive() {
		return fmt.Errorf("cannot apply OTA update while machine is connected or job is active")
	}

	rel, err := u.fetchLatest(ctx)
	if err != nil {
		return err
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	cmp, err := CompareSemver(latest, u.cfg.CurrentVer)
	if err != nil {
		return err
	}
	if cmp <= 0 {
		return fmt.Errorf("already at latest version (%s)", u.cfg.CurrentVer)
	}

	targetAsset := AssetName(u.cfg.GOOS, u.cfg.GOARCH)
	var assetURL, checksumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case targetAsset:
			assetURL = a.BrowserDownloadURL
		case "checksums.txt":
			checksumURL = a.BrowserDownloadURL
		}
	}
	if assetURL == "" || checksumURL == "" {
		return fmt.Errorf("release %s missing %s or checksums.txt", rel.TagName, targetAsset)
	}

	if err := validateDownloadURL(checksumURL); err != nil {
		return err
	}
	if err := validateDownloadURL(assetURL); err != nil {
		return err
	}

	checksumBytes, err := u.downloadBytes(ctx, checksumURL, 1<<20)
	if err != nil {
		return err
	}
	wantSum, ok := parseChecksum(string(checksumBytes), targetAsset)
	if !ok {
		return fmt.Errorf("checksums.txt does not contain valid SHA-256 for %s", targetAsset)
	}

	dir := filepath.Dir(u.cfg.Executable)
	tmpFile, err := os.CreateTemp(dir, ".cnc-update-*")
	if err != nil {
		return fmt.Errorf("create temp binary: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	gotSumHex, err := u.downloadToFile(ctx, assetURL, tmpFile, 128<<20)
	if err != nil {
		_ = tmpFile.Close()
		return err
	}
	if !strings.EqualFold(gotSumHex, wantSum) {
		_ = tmpFile.Close()
		return fmt.Errorf("SHA-256 checksum mismatch for %s", targetAsset)
	}
	if err := tmpFile.Chmod(0o755); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	// Re-check machine safety guard immediately before atomic swap.
	if u.cfg.MachineActive() {
		return fmt.Errorf("aborted OTA swap: machine became active")
	}
	if err := os.Rename(tmpPath, u.cfg.Executable); err != nil {
		return fmt.Errorf("replace executable: %w", err)
	}
	cleanupTmp = false
	return nil
}

func validateDownloadURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid download URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return fmt.Errorf("download URL must use https: %s", rawURL)
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "github.com", "api.github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return nil
	default:
		return fmt.Errorf("untrusted download host %q", host)
	}
}

func (u *Updater) downloadBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.cfg.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s returned %d", rawURL, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func (u *Updater) downloadToFile(ctx context.Context, rawURL string, dst *os.File, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := u.cfg.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s returned %d", rawURL, resp.StatusCode)
	}
	hasher := sha256.New()
	n, err := io.Copy(dst, io.TeeReader(io.LimitReader(resp.Body, maxBytes+1), hasher))
	if err != nil {
		return "", err
	}
	if n > maxBytes {
		return "", fmt.Errorf("download %s exceeds maximum size (%d bytes)", rawURL, maxBytes)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func parseChecksum(content, filename string) (string, bool) {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == filename {
			sum := fields[0]
			if len(sum) != 64 {
				return "", false
			}
			if _, err := hex.DecodeString(sum); err != nil {
				return "", false
			}
			return sum, true
		}
	}
	return "", false
}
