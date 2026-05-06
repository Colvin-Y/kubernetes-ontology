package updatecheck

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLatestReleaseURL = "https://api.github.com/repos/Colvin-Y/kubernetes-ontology/releases/latest"
	DefaultAutoCheckTimeout = 1500 * time.Millisecond

	EnvLatestReleaseURL = "KUBERNETES_ONTOLOGY_UPDATE_URL"
	EnvSkipAutoCheck    = "KUBERNETES_ONTOLOGY_SKIP_UPDATE_CHECK"

	maxArchiveBytes = 200 << 20
)

type Options struct {
	CurrentVersion   string
	BinaryName       string
	GOOS             string
	GOARCH           string
	LatestReleaseURL string
	Client           *http.Client
}

type Result struct {
	CurrentVersion  string
	LatestVersion   string
	ReleaseURL      string
	AssetName       string
	AssetURL        string
	UpdateAvailable bool
	Comparable      bool
	UpdatedPath     string
	Staged          bool
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func MaybeNotify(ctx context.Context, w io.Writer, options Options) {
	if w == nil || envBool(os.Getenv(EnvSkipAutoCheck)) {
		return
	}
	currentVersion, ok := parseSemVer(options.CurrentVersion)
	if !ok || currentVersion.pre != "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultAutoCheckTimeout)
	defer cancel()

	result, err := CheckLatest(ctx, options)
	if err != nil || !result.UpdateAvailable {
		return
	}
	fmt.Fprintln(w, result.Notice())
}

func CheckLatest(ctx context.Context, options Options) (*Result, error) {
	options = normalizeOptions(options)
	release, err := fetchLatestRelease(ctx, options)
	if err != nil {
		return nil, err
	}
	if release.TagName == "" {
		return nil, errors.New("latest release response is missing tag_name")
	}

	assetName := archiveAssetName(release.TagName, options.GOOS, options.GOARCH)
	assetURL := findAssetURL(release, assetName)
	if assetURL == "" {
		assetURL = releaseAssetURL(release.TagName, assetName)
	}
	updateAvailable, comparable := newerVersion(release.TagName, options.CurrentVersion)
	return &Result{
		CurrentVersion:  options.CurrentVersion,
		LatestVersion:   release.TagName,
		ReleaseURL:      release.HTMLURL,
		AssetName:       assetName,
		AssetURL:        assetURL,
		UpdateAvailable: updateAvailable,
		Comparable:      comparable,
	}, nil
}

func SelfUpdate(ctx context.Context, targetPath string, options Options) (*Result, error) {
	options = normalizeOptions(options)
	result, err := CheckLatest(ctx, options)
	if err != nil {
		return nil, err
	}
	if result.Comparable && !result.UpdateAvailable {
		return result, nil
	}
	if result.AssetURL == "" {
		return nil, fmt.Errorf("release %s does not include %s", result.LatestVersion, result.AssetName)
	}
	if targetPath == "" {
		targetPath, err = os.Executable()
		if err != nil {
			return nil, fmt.Errorf("resolve current executable: %w", err)
		}
	}

	archiveBytes, err := download(ctx, options.Client, result.AssetURL)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", result.AssetName, err)
	}
	binaryBytes, err := extractBinary(result.AssetName, archiveBytes, executableName(options.BinaryName, options.GOOS))
	if err != nil {
		return nil, err
	}
	updatedPath, staged, err := replaceExecutable(targetPath, binaryBytes)
	if err != nil {
		return nil, err
	}
	result.UpdatedPath = updatedPath
	result.Staged = staged
	return result, nil
}

func (r Result) Notice() string {
	binary := "kubernetes-ontology"
	return fmt.Sprintf("Update available: %s %s -> %s. Run `%s --update` to install it, or open %s", binary, r.CurrentVersion, r.LatestVersion, binary, r.ReleasePage())
}

func (r Result) ReleasePage() string {
	return fallbackReleaseURL(r.ReleaseURL, r.LatestVersion)
}

func normalizeOptions(options Options) Options {
	if options.CurrentVersion == "" {
		options.CurrentVersion = "dev"
	}
	if options.BinaryName == "" {
		options.BinaryName = "kubernetes-ontology"
	}
	if options.GOOS == "" {
		options.GOOS = runtime.GOOS
	}
	if options.GOARCH == "" {
		options.GOARCH = runtime.GOARCH
	}
	if options.LatestReleaseURL == "" {
		options.LatestReleaseURL = os.Getenv(EnvLatestReleaseURL)
	}
	if options.LatestReleaseURL == "" {
		options.LatestReleaseURL = DefaultLatestReleaseURL
	}
	if options.Client == nil {
		options.Client = &http.Client{Timeout: 10 * time.Second}
	}
	return options
}

func fetchLatestRelease(ctx context.Context, options Options) (githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, options.LatestReleaseURL, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kubernetes-ontology-update-check")

	resp, err := options.Client.Do(req)
	if err != nil {
		return githubRelease{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return githubRelease{}, fmt.Errorf("latest release request failed: %s", resp.Status)
	}
	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return githubRelease{}, err
	}
	return release, nil
}

func download(ctx context.Context, client *http.Client, downloadURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kubernetes-ontology-updater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("asset request failed: %s", resp.Status)
	}
	return readLimited(resp.Body, "asset")
}

func archiveAssetName(version, goos, goarch string) string {
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("kubernetes-ontology_%s_%s_%s.%s", version, goos, goarch, ext)
}

func findAssetURL(release githubRelease, name string) string {
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset.BrowserDownloadURL
		}
	}
	return ""
}

func releaseAssetURL(version, assetName string) string {
	return fmt.Sprintf("https://github.com/Colvin-Y/kubernetes-ontology/releases/download/%s/%s", version, assetName)
}

func fallbackReleaseURL(releaseURL, version string) string {
	if releaseURL != "" {
		return releaseURL
	}
	return "https://github.com/Colvin-Y/kubernetes-ontology/releases/tag/" + version
}

func executableName(binaryName, goos string) string {
	if goos == "windows" && !strings.HasSuffix(binaryName, ".exe") {
		return binaryName + ".exe"
	}
	return binaryName
}

func extractBinary(assetName string, archiveBytes []byte, binaryName string) ([]byte, error) {
	if strings.HasSuffix(assetName, ".zip") {
		return extractBinaryFromZip(archiveBytes, binaryName)
	}
	return extractBinaryFromTarGZ(archiveBytes, binaryName)
}

func extractBinaryFromTarGZ(archiveBytes []byte, binaryName string) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(archiveBytes))
	if err != nil {
		return nil, fmt.Errorf("read gzip archive: %w", err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read tar archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != binaryName {
			continue
		}
		return readLimited(tr, binaryName)
	}
	return nil, fmt.Errorf("archive does not contain %s", binaryName)
}

func extractBinaryFromZip(archiveBytes []byte, binaryName string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
	if err != nil {
		return nil, fmt.Errorf("read zip archive: %w", err)
	}
	for _, file := range zr.File {
		if file.FileInfo().IsDir() || filepath.Base(file.Name) != binaryName {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := readLimited(rc, binaryName)
		closeErr := rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		return data, nil
	}
	return nil, fmt.Errorf("archive does not contain %s", binaryName)
}

func replaceExecutable(targetPath string, binaryBytes []byte) (string, bool, error) {
	resolvedPath, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		resolvedPath = targetPath
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		return "", false, fmt.Errorf("stat current executable: %w", err)
	}
	if runtime.GOOS == "windows" {
		stagedPath, err := nextSuffixedPath(resolvedPath, ".new")
		if err != nil {
			return "", false, err
		}
		if err := writeExecutable(stagedPath, binaryBytes, info.Mode().Perm()); err != nil {
			return "", false, err
		}
		return stagedPath, true, nil
	}

	dir := filepath.Dir(resolvedPath)
	tmpFile, err := os.CreateTemp(dir, "."+filepath.Base(resolvedPath)+".new-*")
	if err != nil {
		return "", false, fmt.Errorf("create temporary executable: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(binaryBytes); err != nil {
		_ = tmpFile.Close()
		return "", false, fmt.Errorf("write temporary executable: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", false, fmt.Errorf("close temporary executable: %w", err)
	}
	if err := os.Chmod(tmpPath, info.Mode().Perm()); err != nil {
		return "", false, fmt.Errorf("chmod temporary executable: %w", err)
	}

	backupPath, err := nextSuffixedPath(resolvedPath, ".old")
	if err != nil {
		return "", false, err
	}
	if err := os.Rename(resolvedPath, backupPath); err != nil {
		return "", false, fmt.Errorf("backup current executable: %w", err)
	}
	if err := os.Rename(tmpPath, resolvedPath); err != nil {
		_ = os.Rename(backupPath, resolvedPath)
		return "", false, fmt.Errorf("install new executable: %w", err)
	}
	cleanupTmp = false
	_ = os.Remove(backupPath)
	return resolvedPath, false, nil
}

func writeExecutable(path string, binaryBytes []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create staged executable: %w", err)
	}
	if _, err := file.Write(binaryBytes); err != nil {
		_ = file.Close()
		return fmt.Errorf("write staged executable: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close staged executable: %w", err)
	}
	return nil
}

func nextSuffixedPath(path, suffixBase string) (string, error) {
	for i := 0; i < 100; i++ {
		suffix := suffixBase
		if i > 0 {
			suffix = suffixBase + "." + strconv.Itoa(i)
		}
		candidate := path + suffix
		if _, err := os.Stat(candidate); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return candidate, nil
			}
			return "", fmt.Errorf("stat candidate path: %w", err)
		}
	}
	return "", fmt.Errorf("could not choose %s path for %s", suffixBase, path)
}

func readLimited(r io.Reader, label string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxArchiveBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", label, maxArchiveBytes)
	}
	return data, nil
}

type semVersion struct {
	major int
	minor int
	patch int
	pre   string
}

func newerVersion(latest, current string) (bool, bool) {
	latestVersion, ok := parseSemVer(latest)
	if !ok {
		return false, false
	}
	currentVersion, ok := parseSemVer(current)
	if !ok {
		return false, false
	}
	return compareSemVer(latestVersion, currentVersion) > 0, true
}

func parseSemVer(raw string) (semVersion, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "v")
	raw = strings.TrimPrefix(raw, "V")
	if raw == "" {
		return semVersion{}, false
	}
	if plus := strings.IndexByte(raw, '+'); plus >= 0 {
		raw = raw[:plus]
	}
	var pre string
	if dash := strings.IndexByte(raw, '-'); dash >= 0 {
		pre = raw[dash+1:]
		raw = raw[:dash]
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return semVersion{}, false
	}
	major, ok := parseNonNegativeInt(parts[0])
	if !ok {
		return semVersion{}, false
	}
	minor, ok := parseNonNegativeInt(parts[1])
	if !ok {
		return semVersion{}, false
	}
	patch, ok := parseNonNegativeInt(parts[2])
	if !ok {
		return semVersion{}, false
	}
	return semVersion{major: major, minor: minor, patch: patch, pre: pre}, true
}

func parseNonNegativeInt(raw string) (int, bool) {
	if raw == "" {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func compareSemVer(left, right semVersion) int {
	for _, pair := range [][2]int{
		{left.major, right.major},
		{left.minor, right.minor},
		{left.patch, right.patch},
	} {
		if pair[0] > pair[1] {
			return 1
		}
		if pair[0] < pair[1] {
			return -1
		}
	}
	if left.pre == right.pre {
		return 0
	}
	if left.pre == "" {
		return 1
	}
	if right.pre == "" {
		return -1
	}
	return strings.Compare(left.pre, right.pre)
}

func envBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
