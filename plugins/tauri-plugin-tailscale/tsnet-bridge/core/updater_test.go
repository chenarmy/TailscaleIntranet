package core

import "testing"

func TestVersionComparisonAndProxyPrefix(t *testing.T) {
	if !IsNewerVersion("v0.2.0", "0.1.0") {
		t.Fatal("expected v0.2.0 > 0.1.0")
	}
	if IsNewerVersion("0.2.0", "0.2.0") {
		t.Fatal("expected 0.2.0 not newer than 0.2.0")
	}
	if IsNewerVersion("0.1.9", "0.2.0") {
		t.Fatal("expected 0.1.9 not newer than 0.2.0")
	}
	if CompareVersions("v1.10.0-beta.1", "1.9.9") <= 0 {
		t.Fatal("expected 1.10.0 > 1.9.9")
	}

	got := ApplyProxyPrefix(VersionManifestURL, "https://ghfast.top")
	want := "https://ghfast.top/" + VersionManifestURL
	if got != want {
		t.Fatalf("proxy prefix mismatch: got %q want %q", got, want)
	}
	if same := ApplyProxyPrefix(GitHubLatestAPIURL, "https://ghfast.top"); same != GitHubLatestAPIURL {
		t.Fatalf("api.github.com should not be prefixed: got %q", same)
	}
}

func TestParseVersionManifestAndGitHubFallback(t *testing.T) {
	manifest := `{
		"version": "0.2.0",
		"tag": "v0.2.0",
		"releaseNotes": "全内置 tsnet + 自动更新",
		"releasePageUrl": "https://github.com/chenarmy/TailscaleIntranet/releases/tag/v0.2.0",
		"android": {
			"apkUrl": "https://github.com/chenarmy/TailscaleIntranet/releases/download/v0.2.0/TailscaleIntranet-v0.2.0-android.apk",
			"size": 25000000,
			"sha256": "abc123"
		},
		"ios": {
			"ipaUrl": "https://github.com/chenarmy/TailscaleIntranet/releases/download/v0.2.0/TailscaleIntranet-v0.2.0-ios-unsigned.ipa",
			"altStoreSourceUrl": "https://github.com/chenarmy/TailscaleIntranet/releases/latest/download/altstore-source.json"
		}
	}`
	info, ok := ParseVersionManifest(manifest, "0.1.0")
	if !ok {
		t.Fatal("expected ParseVersionManifest to succeed")
	}
	if !info.HasUpdate || info.Version != "0.2.0" || info.AndroidApkSha256 != "abc123" {
		t.Fatalf("unexpected manifest parse result: %+v", info)
	}

	api := `{
		"tag_name": "v0.2.0",
		"body": "Release notes",
		"html_url": "https://github.com/chenarmy/TailscaleIntranet/releases/tag/v0.2.0",
		"assets": [
			{"name": "TailscaleIntranet-v0.2.0-android.apk", "size": 123, "browser_download_url": "https://example.com/app.apk"},
			{"name": "TailscaleIntranet-v0.2.0-ios-unsigned.ipa", "size": 456, "browser_download_url": "https://example.com/app.ipa"}
		]
	}`
	info2, ok := ParseGitHubLatestAPI(api, "0.2.0")
	if !ok {
		t.Fatal("expected ParseGitHubLatestAPI to succeed")
	}
	if info2.HasUpdate || info2.AndroidApkURL != "https://example.com/app.apk" || info2.IosIpaURL != "https://example.com/app.ipa" {
		t.Fatalf("unexpected github api parse result: %+v", info2)
	}
}
