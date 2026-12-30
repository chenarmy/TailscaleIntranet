# 内网通 · tailscale-intranet

一个 **Tauri 2 + Vue 3 + TypeScript + 内置 Go `tsnet`** 的移动 App（iOS 17+ / Android / 桌面端）：
**全程在自己 App 内完成：内置用户态 Tailscale 隧道 + 内置浏览器 WebView，不跳转官方 Tailscale，也不跳转外部浏览器。**

> 不需要维护设备清单，也不需要安装官方 Tailscale App。首页只有地址栏和「最近访问」；
> 首次在本 App 内登录一次 Tailscale（支持应用内网页登录或粘贴 Auth Key），之后自动静默连接并在内置浏览器打开内网网页。

## 全内置架构（不跳转外部 App / 浏览器）

| 平台 | 内置 Tailscale 隧道 | 内置浏览器路由方式 | 外部依赖 |
| --- | --- | --- | --- |
| **iOS (17+)** | ✅ Go `tsnet` 静态库（`c-archive`）+ 本地回环代理 | `WKWebView` + `WKWebsiteDataStore.proxyConfigurations` | **无**（免官方 Tailscale、免付费 Network Extension 权限） |
| **Android** | ✅ Go `tsnet` 静态库（`c-archive`）+ 本地回环代理 | 原生 `WebView` + `androidx.webkit.ProxyController`（自动绕过 `tauri.localhost`） | **无**（免官方 Tailscale、免 VpnService 弹窗） |
| **Windows / macOS / Linux** | ✅ 纯 Go `tsnet-helper` 子进程 + 本地回环代理 | Tauri 2 内置 `WebviewWindow`（`.proxy_url`） | **无** |

**首次使用**：在本 App 内点「应用内登录」（在内置 WebView 完成 Tailscale 账号授权，成功后自动关闭登录页）或粘贴 `tskey-auth-...` Auth Key。节点凭证持久化在应用私有目录 `app_data_dir/tsnet`，之后每次启动自动静默连接。

### 智能分流代理原理

内置 `tsnet` 在 `127.0.0.1:<随机端口>` 启动本地 HTTP / HTTPS `CONNECT` 代理：
- 内网地址（`100.64/10`、私网段、`*.ts.net`、`.local/.lan/.internal`、短主机名，以及 DNS 解析指向内网 IP 的自定义域名如 `xy178.top`、或公网 DNS 无法解析的 Split DNS 域名）通过 `tsnet.Server.Dial` 走 WireGuard 加密隧道，并默认开启 `RouteAll` 支持子网路由；
- 公网资源（例如页面引用的公网 CDN 脚本、或 Tailscale 登录页）走设备直连网络，无需配置 Exit Node；
- 仅 `rdp://`、`ssh://`、`smb://`、`vnc://` 等非网页协议交由系统对应客户端 App 打开。

## 使用方式

1. 打开 App。若 Tailscale 未连接且平台允许静默连接，会在后台先把隧道拉起来（可在右上角关闭「自动连接」）。
2. 在地址栏输入内网地址，点「访问」：
   - 没有 `http(s)://` 前缀时按 `http://` 打开，例如 `nas.tailfce66b.ts.net:5001`；
   - `rdp://`、`ssh://`、`smb://`、`vnc://` 交给系统里对应的客户端 App（`rdp:100.x.x.x` 这种少了 `//` 的写法也会补全）；
3. 若地址是**内网地址**，App 先确保隧道在线（未连接则静默连接并等待，最多 15 s），再交给系统打开；
   公网地址直接打开。打开成功的地址会记入「最近访问」，下次一键直达。

内网地址的判定规则（`src/lib/address.ts`）：

| 规则 | 例子 |
| --- | --- |
| MagicDNS 名 `*.ts.net`，以及没有点的短主机名 | `nas.tailfce66b.ts.net`、`nas` |
| Tailscale 的 CGNAT 段 `100.64.0.0/10` | `100.81.168.112` |
| 常见私网段 `10/8`、`172.16/12`、`192.168/16`（子网路由后面的设备） | `192.168.0.106` |
| IPv6 ULA `fc00::/7`、链路本地 `fe80::/10` | `fd7a:115c:a1e0::1` |
| 内网域名后缀 `.local`、`.lan`、`.internal` | `printer.local` |
| 解析到 Tailscale / 私网 IP 的自定义域名，或公网 DNS 无法解析的 Split DNS 域名 | `xy178.top`（A 记录指向 `100.x.x.x`） |

要访问 **Tailscale 子网路由** 后面的设备（例如树莓派所在的 `192.168.0.x`），需要在 Tailscale App 里
打开「使用 Tailscale 子网 / Use Tailscale subnets」。

## 环境要求

| 组件 | 本机状态 |
| --- | --- |
| Node 20 + pnpm | ✅（Windows 下请用 `pnpm.cmd`，`pnpm.ps1` 被执行策略拦截） |
| Rust stable + `aarch64/armv7/i686/x86_64-linux-android` 目标 | ✅ 已安装 |
| Visual Studio 2022（含 C++ 工具） | ✅ 桌面端链接器 |
| JDK 17+ | ✅ `F:\jdks\bellsoft-21`（`JAVA_HOME` 已设置） |
| Android SDK（platform-tools、build-tools、`platforms;android-37.0`） | ✅ `%LOCALAPPDATA%\Temp\opencode\android\sdk` |
| Android NDK r28c | ✅ 同上 `ndk\28.2.13676358` |
| `ANDROID_HOME` / `NDK_HOME` | ✅ 已写入**用户级环境变量**（新开的终端生效） |
| macOS + Xcode | ❌ **iOS 只能在 macOS 上构建** |

### 磁盘空间（I 盘很紧张）

Tauri 的 Rust 构建产物很大（桌面调试 + Android 交叉编译合计约 8 GB），曾把 I 盘写满。
因此本机有一个**不提交**的 `.cargo/config.toml`，把 target 目录重定向到：

```
C:\Users\Administrator\AppData\Local\Temp\opencode\cargo-target\tailscale-intranet
```

删除该文件即可恢复默认的 `src-tauri/target`。Gradle 的依赖缓存在 `~/.gradle`（C 盘），
只有 APK 产物留在 `src-tauri/gen/android/app/build/`。

## 常用命令

```bash
pnpm install

# 桌面端预览（Windows 上直接跑，Tailscale 走 CLI，UI 与手机端一致）
pnpm tauri dev

# Android：连上手机或启动模拟器（需 adb 可见）
pnpm tauri android dev                     # 热重载开发
pnpm tauri android build --apk --debug     # 调试 APK（四个 ABI）
pnpm tauri android build --apk             # release APK
pnpm tauri android build --apk --target aarch64   # 只要 arm64
pnpm tauri android build --aab             # 上架 Google Play

# iOS（需要 macOS）
pnpm tauri ios init
pnpm tauri ios dev

# 测试
cargo test --manifest-path plugins/tauri-plugin-tailscale/Cargo.toml --lib  # 插件（DNS 探测、CLI 解析）
cargo test --manifest-path plugins/tauri-plugin-tailscale/Cargo.toml --lib live_quad100 -- --ignored --nocapture  # 对真实 tailnet 探测一次
pnpm build  # vue-tsc 类型检查 + vite 构建
```

产物位置：APK 在 `src-tauri/gen/android/app/build/outputs/apk/`。

## CI 与发布（GitHub Actions）

流程参照 ReadCraft，定义在 [`.github/workflows/ci-build.yml`](.github/workflows/ci-build.yml)：

| 触发 | 做什么 |
| --- | --- |
| push / PR 到 main | **verify**（vue-tsc 构建、插件 `cargo test`、应用 `cargo check`）→ 构建 **arm64** 的固定签名 release APK，上传 artifact（保留 30 天） |
| 推送 `v*` tag | 同上，但构建四个 ABI 的 **universal** APK；额外构建 iOS 未签名 IPA（实验性，失败不阻塞）；发布 GitHub Release |
| 手动触发 | 可选 universal / arm64 |

**签名**：仓库配置了 `ANDROID_KEYSTORE_BASE64` / `ANDROID_KEYSTORE_PASSWORD` / `ANDROID_KEY_ALIAS` / `ANDROID_KEY_PASSWORD`
四个 secrets 时出固定签名的 release 包；没有时退回 debug 包（文件名带 `-debug`，由 runner 的临时 debug key 签名，
不能覆盖安装正式包）。签名材料只保存在本机 `~/.tailscale-intranet-signing/`（**务必备份**，丢失后已安装的 App 无法再更新），
重新生成或写入 secrets 用 `bash tools/release/android-signing.sh --apply`。
`src-tauri/gen/android/app/build.gradle.kts` 只在 `src-tauri/gen/android/keystore.properties` 存在时才启用签名，本地构建不受影响。

**发版**：

```bash
# 1. 把 src-tauri/tauri.conf.json 的 version 改成新版本（Android versionCode 由它推导：0.1.0 → 1000）
# 2. 提交并打 tag
git tag v0.1.0 && git push origin v0.1.0
```

Release 附件：`TailscaleIntranet-<tag>-android.apk`（universal）、`TailscaleIntranet-<tag>-ios-unsigned.ipa`（若成功）、`SHA256SUMS.txt`、`version.json`、`altstore-source.json`。

## 无服务器自动更新（参照 ReadCraft）

- 每次打 `v*` tag 发布时，CI 自动生成并上传静态清单 `version.json` 与 `altstore-source.json` 到 Release 附件（通过 `releases/latest/download/` 走 CDN，无 API 限流）。
- App 启动 1.5s 后静默检查更新（每 6 小时最多一次），也支持底部「检查更新」与可选的 GitHub 加速代理（如 `https://ghfast.top/`）。
- **Android**：应用内下载 APK、校验 SHA-256、引导「允许安装未知来源应用」权限，并通过 `FileProvider` 调起系统安装器无损覆盖更新。
- **iOS (17+)**：支持 **AltStore / SideStore** 一键添源（`https://github.com/chenarmy/TailscaleIntranet/releases/latest/download/altstore-source.json`）、**TrollStore** 直装与 IPA 自签下载。
- **桌面端**：优先读 `version.json`（回退 GitHub Latest API），提示并跳转 Release 页面下载。

## 工作原理

```
Vue 3 UI (src/)
   │ invoke
   ▼
   plugin:tailscale|*  ──► plugins/tauri-plugin-tailscale
        status / probe / connect_vpn / disconnect_vpn / is_installed / open_app
          │
          ├─ desktop: tailscale status --json / up / down      (src/desktop.rs)
          ├─ android: Kotlin 广播 CONNECT_VPN / DISCONNECT_VPN  (android/.../TailscalePlugin.kt)
          ├─ ios:     仅检测 + 打开 App（Swift 占位）             (ios/Sources/TailscalePlugin.swift)
          └─ 全平台:  quad100 DNS 往返探测                        (src/probe.rs)
   plugin:opener|open_url ──► 系统浏览器 / RDP、SSH、SMB、VNC 客户端
   plugin:store|*        ──► 最近访问（应用数据目录 launcher.json）
```

访问流程（`src/composables/useLauncher.ts`）：

```
输入 → parseAddress（规范化 + 内网判定）
     → 内网？→ refresh 状态 → 未连接且可控制 → connect（每秒探测，最多 connectWaitMs）
     → openExternal(url) → pushRecent(url)
```

启动 / 回到前台时刷新隧道状态；若未连接、平台允许静默连接且「自动连接」开启，则在后台先连上，
这样输入地址时通常已经可以直接打开。用户设置持久化在 `localStorage`。

## 项目结构

```
src/                      Vue 3 前端
  lib/address.ts          地址规范化与内网判定（纯函数）
  lib/tauri.ts            所有 Tauri 调用的类型化封装（含最近访问读写）
  composables/            useTailscale（状态与连接）、useLauncher（访问流程）
  components/             AddressBar、RecentList、StatusBar
  config/settings.ts      探测超时 / 自动连接 / 连接等待
  config/recent.ts        最近访问列表，经 tauri-plugin-store 持久化
src-tauri/
  src/lib.rs              注册插件（应用本身不再有自定义命令）
  capabilities/           权限：opener 自定义 scheme、tailscale:default、store:default
  icons/source/           图标源文件（1024²，生成全部平台图标用）
  gen/android/            tauri android init 生成，需提交；mipmap-anydpi-v26 为自适应图标
plugins/tauri-plugin-tailscale/
  src/{lib,commands,desktop,mobile,probe,models,error}.rs
  android/  ios/          原生实现（android 清单已声明 <queries> 以便检测 com.tailscale.ipn）
  permissions/            插件权限集
```

## 应用图标

源文件在 `src-tauri/icons/source/icon-1024.webp`（靛蓝渐变 + 白色节点网络 + 隧道弧线）。更换时：

```bash
pnpm tauri icon src-tauri/icons/source/icon-1024.webp
```

它会重生成 `src-tauri/icons/`、Android `mipmap-*` 与自适应图标 `mipmap-anydpi-v26/`，
并把 `gen/android/.../values/ic_launcher_background.xml` 重置为白色——记得改成与图标边缘匹配的颜色（当前 `#422D8F`）。

## 路线图

- [x] 地址栏 + 最近访问 + 内网地址自动连接 Tailscale 后打开
- [x] 生成应用图标
- [ ] 在真机上验证 Android 广播在 Android 12+ 后台启动限制下的表现（当前没有 adb 设备）
- [ ] iOS：在 macOS 上 `tauri ios init` 并验证 Swift 插件（记得在 Info.plist 加 `LSApplicationQueriesSchemes: tailscale`）
- [ ] 可选：桌面端系统托盘常驻 + 开机自启（`tauri-plugin-autostart`）
- [ ] 可选：固定几条「常用地址」收藏（名称 + 地址）
