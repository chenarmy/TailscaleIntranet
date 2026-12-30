import Foundation

/// Serverless GitHub Releases updater modeled after ReadCraft's AppUpdater.swift.
/// 1) Primary: static `version.json` from `releases/latest/download/` (CDN, no API rate limit).
/// 2) Fallback: GitHub Releases Latest API.
enum AppUpdater {
  static let repoOwner = "chenarmy"
  static let repoName = "TailscaleIntranet"
  static let versionManifestURL =
    "https://github.com/\(repoOwner)/\(repoName)/releases/latest/download/version.json"
  static let altStoreSourceURL =
    "https://github.com/\(repoOwner)/\(repoName)/releases/latest/download/altstore-source.json"
  static let githubLatestAPIURL =
    "https://api.github.com/repos/\(repoOwner)/\(repoName)/releases/latest"
  static let releasesPageURL =
    "https://github.com/\(repoOwner)/\(repoName)/releases"

  static func currentVersion() -> String {
    ((Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "0.1.0")
      .trimmingCharacters(in: .whitespacesAndNewlines)
  }

  static func normalize(_ raw: String) -> String {
    var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
    if s.hasPrefix("v") || s.hasPrefix("V") {
      s = String(s.dropFirst())
    }
    if let dash = s.firstIndex(of: "-") {
      s = String(s[..<dash])
    }
    return s.trimmingCharacters(in: .whitespacesAndNewlines)
  }

  static func compareVersions(_ v1: String, _ v2: String) -> Int {
    let p1 = normalize(v1).split(separator: ".").map { Int($0) ?? 0 }
    let p2 = normalize(v2).split(separator: ".").map { Int($0) ?? 0 }
    let n = max(p1.count, p2.count)
    for i in 0..<n {
      let a = i < p1.count ? p1[i] : 0
      let b = i < p2.count ? p2[i] : 0
      if a != b { return a < b ? -1 : 1 }
    }
    return 0
  }

  static func isNewer(remote: String, local: String) -> Bool {
    compareVersions(remote, local) > 0
  }

  static func applyProxyPrefix(_ url: String, proxyPrefix: String) -> String {
    let clean = proxyPrefix.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !clean.isEmpty, url.hasPrefix("https://github.com/") else { return url }
    let normalized = clean.hasSuffix("/") ? clean : clean + "/"
    return normalized + url
  }

  static func checkForUpdate(
    proxyPrefix: String,
    completion: @escaping (Result<[String: Any], Error>) -> Void
  ) {
    let localVer = normalize(currentVersion())
    let cfg = URLSessionConfiguration.default
    cfg.timeoutIntervalForRequest = 20
    cfg.timeoutIntervalForResource = 30
    let session = URLSession(configuration: cfg)

    let manifestURLStr = applyProxyPrefix(versionManifestURL, proxyPrefix: proxyPrefix)
    fetchText(session: session, urlString: manifestURLStr, localVer: localVer) { manifestRes in
      if case .success(let raw) = manifestRes,
         let parsed = parseManifest(raw: raw, localVer: localVer)
      {
        completion(.success(parsed))
        return
      }

      fetchText(session: session, urlString: githubLatestAPIURL, localVer: localVer) { apiRes in
        switch apiRes {
        case .success(let apiRaw):
          if let parsed = parseGitHubAPI(raw: apiRaw, localVer: localVer) {
            completion(.success(parsed))
          } else {
            completion(.failure(makeError("未能解析最新版本信息，请稍后重试")))
          }
        case .failure(let err):
          completion(.failure(err))
        }
      }
    }
  }

  private static func fetchText(
    session: URLSession,
    urlString: String,
    localVer: String,
    completion: @escaping (Result<String, Error>) -> Void
  ) {
    guard let url = URL(string: urlString) else {
      completion(.failure(makeError("无效的更新地址")))
      return
    }
    var req = URLRequest(url: url)
    req.httpMethod = "GET"
    req.setValue("TailscaleIntranet-iOS/\(localVer)", forHTTPHeaderField: "User-Agent")
    req.setValue("application/json", forHTTPHeaderField: "Accept")

    session.dataTask(with: req) { data, resp, err in
      if let err = err {
        completion(.failure(err))
        return
      }
      let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
      guard (200..<300).contains(code), let data = data,
            let text = String(data: data, encoding: .utf8)
      else {
        completion(.failure(makeError("检查更新失败 (HTTP \(code))")))
        return
      }
      completion(.success(text.trimmingCharacters(in: .whitespacesAndNewlines)))
    }.resume()
  }

  private static func parseManifest(raw: String, localVer: String) -> [String: Any]? {
    guard let data = raw.data(using: .utf8),
          let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    else { return nil }

    let verRaw = ((obj["version"] as? String) ?? (obj["tag"] as? String) ?? "")
      .trimmingCharacters(in: .whitespacesAndNewlines)
    guard !verRaw.isEmpty else { return nil }
    let normVer = normalize(verRaw)
    let tag = nonEmpty(obj["tag"] as? String) ?? "v\(normVer)"
    let notes = nonEmpty(obj["releaseNotes"] as? String) ?? "包含功能优化与问题修复。"
    let releasePage = nonEmpty(obj["releasePageUrl"] as? String) ?? "\(releasesPageURL)/tag/\(tag)"

    let androidObj = obj["android"] as? [String: Any]
    let iosObj = obj["ios"] as? [String: Any]
    let apkUrl = nonEmpty(androidObj?["apkUrl"] as? String) ?? releasePage
    let ipaUrl = nonEmpty(iosObj?["ipaUrl"] as? String) ?? releasePage
    let altUrl = nonEmpty(iosObj?["altStoreSourceUrl"] as? String) ?? altStoreSourceURL

    var dict: [String: Any] = [
      "currentVersion": localVer,
      "version": normVer,
      "tag": tag,
      "releaseNotes": notes,
      "androidApkUrl": apkUrl,
      "iosIpaUrl": ipaUrl,
      "altStoreSourceUrl": altUrl,
      "releasePageUrl": releasePage,
      "hasUpdate": isNewer(remote: normVer, local: localVer),
    ]
    if let sha = nonEmpty(androidObj?["sha256"] as? String) {
      dict["androidApkSha256"] = sha
    }
    if let size = androidObj?["size"] as? NSNumber {
      dict["androidApkSize"] = size.uint64Value
    }
    return dict
  }

  private static func parseGitHubAPI(raw: String, localVer: String) -> [String: Any]? {
    guard let data = raw.data(using: .utf8),
          let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
          let tag = nonEmpty(obj["tag_name"] as? String)
    else { return nil }

    let normVer = normalize(tag)
    let notes = nonEmpty(obj["body"] as? String) ?? "包含功能优化与问题修复。"
    let htmlUrl = nonEmpty(obj["html_url"] as? String) ?? releasesPageURL
    let assets = obj["assets"] as? [[String: Any]] ?? []

    var apkUrl = htmlUrl
    var ipaUrl = htmlUrl
    for a in assets {
      let name = ((a["name"] as? String) ?? "").lowercased()
      let dl = nonEmpty(a["browser_download_url"] as? String) ?? ""
      if dl.isEmpty { continue }
      if name.hasSuffix(".apk") { apkUrl = dl }
      if name.hasSuffix(".ipa") { ipaUrl = dl }
    }

    return [
      "currentVersion": localVer,
      "version": normVer,
      "tag": tag,
      "releaseNotes": notes,
      "androidApkUrl": apkUrl,
      "iosIpaUrl": ipaUrl,
      "altStoreSourceUrl": altStoreSourceURL,
      "releasePageUrl": htmlUrl,
      "hasUpdate": isNewer(remote: normVer, local: localVer),
    ]
  }

  private static func nonEmpty(_ s: String?) -> String? {
    let trimmed = s?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    return trimmed.isEmpty ? nil : trimmed
  }

  private static func makeError(_ message: String) -> NSError {
    NSError(domain: "AppUpdater", code: 1, userInfo: [NSLocalizedDescriptionKey: message])
  }
}
