package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	RepoOwner          = "chenarmy"
	RepoName           = "TailscaleIntranet"
	VersionManifestURL = "https://github.com/" + RepoOwner + "/" + RepoName + "/releases/latest/download/version.json"
	AltStoreSourceURL  = "https://github.com/" + RepoOwner + "/" + RepoName + "/releases/latest/download/altstore-source.json"
	GitHubLatestAPIURL = "https://api.github.com/repos/" + RepoOwner + "/" + RepoName + "/releases/latest"
	ReleasesPageURL    = "https://github.com/" + RepoOwner + "/" + RepoName + "/releases"
)

// UpdateCheckRequest is sent to CheckUpdate.
type UpdateCheckRequest struct {
	CurrentVersion string `json:"currentVersion"`
	ProxyPrefix    string `json:"proxyPrefix,omitempty"`
}

// UpdateInfo mirrors ReadCraft's AppUpdateInfo across Android / iOS / Desktop.
type UpdateInfo struct {
	CurrentVersion   string `json:"currentVersion"`
	Version          string `json:"version"`
	Tag              string `json:"tag"`
	ReleaseNotes     string `json:"releaseNotes"`
	AndroidApkURL    string `json:"androidApkUrl"`
	AndroidApkSha256 string `json:"androidApkSha256,omitempty"`
	AndroidApkSize   int64  `json:"androidApkSize,omitempty"`
	IosIpaURL        string `json:"iosIpaUrl"`
	AltStoreSource   string `json:"altStoreSourceUrl"`
	ReleasePageURL   string `json:"releasePageUrl"`
	HasUpdate        bool   `json:"hasUpdate"`
}

// NormalizeVersion strips leading v/V and pre-release suffixes.
func NormalizeVersion(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.Index(s, "-"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

// CompareVersions compares two semver strings: -1 if v1 < v2, 0 if equal, 1 if v1 > v2.
func CompareVersions(v1, v2 string) int {
	p1 := strings.Split(NormalizeVersion(v1), ".")
	p2 := strings.Split(NormalizeVersion(v2), ".")
	n := len(p1)
	if len(p2) > n {
		n = len(p2)
	}
	for i := 0; i < n; i++ {
		var a, b int
		if i < len(p1) {
			a, _ = strconv.Atoi(strings.TrimSpace(p1[i]))
		}
		if i < len(p2) {
			b, _ = strconv.Atoi(strings.TrimSpace(p2[i]))
		}
		if a != b {
			if a < b {
				return -1
			}
			return 1
		}
	}
	return 0
}

// IsNewerVersion returns true when remote is strictly newer than local.
func IsNewerVersion(remote, local string) bool {
	return CompareVersions(remote, local) > 0
}

// ApplyProxyPrefix prepends an optional GitHub acceleration proxy (e.g. https://ghfast.top/).
func ApplyProxyPrefix(rawURL, proxyPrefix string) string {
	clean := strings.TrimSpace(proxyPrefix)
	if clean == "" || !strings.HasPrefix(rawURL, "https://github.com/") {
		return rawURL
	}
	if !strings.HasSuffix(clean, "/") {
		clean += "/"
	}
	return clean + rawURL
}

// CheckUpdate checks GitHub Releases static version.json first (no API rate limit),
// falling back to GitHub Releases Latest API.
func CheckUpdate(ctx context.Context, req UpdateCheckRequest) (*UpdateInfo, error) {
	localVer := NormalizeVersion(req.CurrentVersion)
	if localVer == "" {
		localVer = "0.0.0"
	}

	client := &http.Client{Timeout: 20 * time.Second}

	// 1) Primary: static version.json from latest release
	manifestURL := ApplyProxyPrefix(VersionManifestURL, req.ProxyPrefix)
	if raw, err := fetchURLText(ctx, client, manifestURL, localVer); err == nil && raw != "" {
		if info, ok := ParseVersionManifest(raw, localVer); ok {
			return info, nil
		}
	}

	// 2) Fallback: GitHub Releases Latest API
	apiRaw, err := fetchURLText(ctx, client, GitHubLatestAPIURL, localVer)
	if err != nil {
		return nil, err
	}
	if info, ok := ParseGitHubLatestAPI(apiRaw, localVer); ok {
		return info, nil
	}
	return nil, fmt.Errorf("未能解析最新版本信息，请稍后重试")
}

func fetchURLText(ctx context.Context, client *http.Client, targetURL, localVer string) (string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("User-Agent", "TailscaleIntranet/"+localVer)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("检查更新失败 (HTTP %d)", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// ParseVersionManifest parses ReadCraft-compatible version.json.
func ParseVersionManifest(raw, localVer string) (*UpdateInfo, bool) {
	var m struct {
		Version        string `json:"version"`
		Tag            string `json:"tag"`
		ReleaseNotes   string `json:"releaseNotes"`
		ReleasePageURL string `json:"releasePageUrl"`
		Android        struct {
			ApkURL string `json:"apkUrl"`
			Size   int64  `json:"size"`
			Sha256 string `json:"sha256"`
		} `json:"android"`
		IOS struct {
			IpaURL            string `json:"ipaUrl"`
			AltStoreSourceURL string `json:"altStoreSourceUrl"`
		} `json:"ios"`
	}
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, false
	}
	verRaw := strings.TrimSpace(m.Version)
	if verRaw == "" {
		verRaw = strings.TrimSpace(m.Tag)
	}
	if verRaw == "" {
		return nil, false
	}
	normVer := NormalizeVersion(verRaw)
	tag := strings.TrimSpace(m.Tag)
	if tag == "" {
		tag = "v" + normVer
	}
	notes := strings.TrimSpace(m.ReleaseNotes)
	if notes == "" {
		notes = "包含功能优化与问题修复。"
	}
	releasePage := strings.TrimSpace(m.ReleasePageURL)
	if releasePage == "" {
		releasePage = ReleasesPageURL + "/tag/" + tag
	}
	apkURL := strings.TrimSpace(m.Android.ApkURL)
	if apkURL == "" {
		apkURL = releasePage
	}
	ipaURL := strings.TrimSpace(m.IOS.IpaURL)
	if ipaURL == "" {
		ipaURL = releasePage
	}
	altURL := strings.TrimSpace(m.IOS.AltStoreSourceURL)
	if altURL == "" {
		altURL = AltStoreSourceURL
	}

	return &UpdateInfo{
		CurrentVersion:   NormalizeVersion(localVer),
		Version:          normVer,
		Tag:              tag,
		ReleaseNotes:     notes,
		AndroidApkURL:    apkURL,
		AndroidApkSha256: strings.TrimSpace(m.Android.Sha256),
		AndroidApkSize:   m.Android.Size,
		IosIpaURL:        ipaURL,
		AltStoreSource:   altURL,
		ReleasePageURL:   releasePage,
		HasUpdate:        IsNewerVersion(normVer, localVer),
	}, true
}

// ParseGitHubLatestAPI parses /repos/{owner}/{repo}/releases/latest JSON as fallback.
func ParseGitHubLatestAPI(raw, localVer string) (*UpdateInfo, bool) {
	var api struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(raw), &api); err != nil {
		return nil, false
	}
	tag := strings.TrimSpace(api.TagName)
	if tag == "" {
		return nil, false
	}
	normVer := NormalizeVersion(tag)
	notes := strings.TrimSpace(api.Body)
	if notes == "" {
		notes = "包含功能优化与问题修复。"
	}
	releasePage := strings.TrimSpace(api.HTMLURL)
	if releasePage == "" {
		releasePage = ReleasesPageURL
	}
	apkURL := releasePage
	var apkSize int64
	ipaURL := releasePage
	for _, a := range api.Assets {
		lower := strings.ToLower(a.Name)
		dl := strings.TrimSpace(a.BrowserDownloadURL)
		if dl == "" {
			continue
		}
		if strings.HasSuffix(lower, ".apk") {
			apkURL = dl
			apkSize = a.Size
		} else if strings.HasSuffix(lower, ".ipa") {
			ipaURL = dl
		}
	}
	return &UpdateInfo{
		CurrentVersion: NormalizeVersion(localVer),
		Version:        normVer,
		Tag:            tag,
		ReleaseNotes:   notes,
		AndroidApkURL:  apkURL,
		AndroidApkSize: apkSize,
		IosIpaURL:      ipaURL,
		AltStoreSource: AltStoreSourceURL,
		ReleasePageURL: releasePage,
		HasUpdate:      IsNewerVersion(normVer, localVer),
	}, true
}
