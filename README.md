# 内网通 · tailscale-intranet

一个 **Tauri 2 + Vue 3 + TypeScript** 的移动 App（Android / iOS，桌面端可直接运行用于预览），
用来**静默保持 Tailscale 连接**，并以一张列表访问 tailnet 里的多个内网系统：
自动探测隧道、自动连接、逐个检测系统端口是否可达、一键打开。

> 当前初始列表来自你 tailnet 里的 5 个节点（NAS、树莓派、两台 Windows、iPhone 17），
> 访问地址尚未配置，详见 [配置内网系统](#配置内网系统)。

## 「静默」在各平台的真实含义

这是项目最重要的事实，决定了每个平台能做什么：

| 平台 | 检测隧道 | 静默连接 / 断开 | 实现方式 |
| --- | --- | --- | --- |
| **Android** | ✅ quad100 DNS 探测 | ✅ **可以** | 向 Tailscale 官方 App 发送它为自动化（Tasker）开放的广播 `com.tailscale.ipn.CONNECT_VPN` / `DISCONNECT_VPN`，不离开应用、无弹窗 |
| **iOS** | ✅ quad100 DNS 探测 | ❌ **系统不允许** | iOS 的 VPN 配置封装在各 App 的 Network Extension 中，第三方 App 无法控制。等价方案是 Tailscale 自带的 **「按需连接 / Connect on Demand」**：访问 tailnet 地址时自动连接。本 App 负责检测并引导 |
| Windows / macOS / Linux | ✅ CLI + 探测 | ✅ `tailscale up` / `down` | 自动查找 `tailscale` CLI，可用 `TAILSCALE_BINARY` 覆盖 |

**Android 一次性准备**：安装 Tailscale 并登录一次（首次需要点一下系统弹窗授予 VPN 权限）。
之后 App 就能在后台静默连接。若希望设备开机即连、完全不依赖本 App，可在系统设置里把
Tailscale 设为「始终开启的 VPN」。

**iOS 一次性准备**：Tailscale → 设置 → 开启「按需连接」。之后访问 `100.x.x.x` 或 `*.ts.net` 会自动拉起隧道。

### 隧道探测原理

Tailscale 在每个节点上都监听 `100.100.100.100:53`（quad100 DNS 解析器），**只有隧道在线时才会应答**。
插件向它发一个 DNS 查询，收到匹配回复即视为已连接（延迟即往返时间）。这个方法：

- 不需要任何凭证、不调用私有 API，桌面 / Android / iOS 行为一致；
- 对回复内容不敏感：即使 tailnet 没配上游 DNS 而返回 SERVFAIL，也算「有应答」。

> 注意：`tailscale status --json` 里 `BackendState == "Running"` 只说明本机守护进程在跑，不代表数据面通；
> 因此桌面端也是「CLI 状态 **且** 探测成功」才判定为已连接。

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
pnpm tauri android build --apk             # release APK（四个 ABI）
pnpm tauri android build --apk --target aarch64   # 只要 arm64
pnpm tauri android build --aab             # 上架 Google Play

# iOS（需要 macOS）
pnpm tauri ios init
pnpm tauri ios dev

# 测试
cargo test --manifest-path src-tauri/Cargo.toml --lib                       # 端口探测
cargo test --manifest-path plugins/tauri-plugin-tailscale/Cargo.toml --lib  # 插件（DNS 探测、CLI 解析）
cargo test --manifest-path plugins/tauri-plugin-tailscale/Cargo.toml --lib live_quad100 -- --ignored --nocapture  # 对真实 tailnet 探测一次
pnpm build  # vue-tsc 类型检查 + vite 构建
```

产物位置：APK 在 `src-tauri/gen/android/app/build/outputs/apk/`。

## 配置内网系统

列表维护在 [`src/config/systems.json`](src/config/systems.json)，随 App 一起打包：

```json
{
  "id": "nas",
  "name": "NAS",
  "group": "服务器",
  "kind": "web",
  "ip": "100.81.168.112",
  "host": "nas.tailfce66b.ts.net",
  "open": "https://nas.tailfce66b.ts.net:5001",
  "ports": [22, 80, 443, 5000, 5001],
  "httpCheck": "https://nas.tailfce66b.ts.net:5001",
  "note": "Linux"
}
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `id` | ✅ | 唯一标识 |
| `name` / `group` | ✅ | 显示名与分组，按出现顺序展示 |
| `kind` | ✅ | `web` / `rdp` / `ssh` / `smb` / `vnc` / `other`，只影响标签 |
| `ip` | ✅ | Tailscale 100.x 地址，用于探测 |
| `host` | | MagicDNS 名，仅展示 |
| `open` | | 点击卡片打开的地址。`http(s)://` 用浏览器；`rdp://`、`ssh://`、`smb://`、`vnc://` 会交给系统里对应的客户端 App。**留空时点击只显示详情**（可复制地址、看端口探测结果） |
| `ports` | | TCP 探测端口，任一有响应即「在线」。不知道开了什么端口时先多列几个，看卡片上的「开放端口」再回填 `open` |
| `httpCheck` | | 可选 HTTP 健康检查，状态码 < 500 视为健康 |
| `note` | | 备注 |

要访问 **Tailscale 子网路由** 后面的设备（例如树莓派所在的 `192.168.0.x`），需要在 Tailscale App 里
打开「使用 Tailscale 子网 / Use Tailscale subnets」，然后像上面一样把局域网 IP 填进 `ip`。

## 工作原理

```
Vue 3 UI (src/)
  │ invoke
  ▼
Tauri commands ──► probe_ports            并行 TCP connect_timeout（src-tauri/src/net.rs）
  │
  └─ plugin:tailscale|*  ──► plugins/tauri-plugin-tailscale
        status / probe / connect_vpn / disconnect_vpn / is_installed / open_app
          │
          ├─ desktop: tailscale status --json / up / down      (src/desktop.rs)
          ├─ android: Kotlin 广播 CONNECT_VPN / DISCONNECT_VPN  (android/.../TailscalePlugin.kt)
          ├─ ios:     仅检测 + 打开 App（Swift 占位）             (ios/Sources/TailscalePlugin.swift)
          └─ 全平台:  quad100 DNS 往返探测                        (src/probe.rs)
```

UI 行为（`src/App.vue` + `src/composables/`）：

- 启动 / 回到前台：探测隧道 → 未连接且平台允许且「自动连接」开启 → 静默连接并每秒探测直到成功（最多 10 s）→ 检测所有系统；
- 前台时每 15 s 自动刷新（可在 `src/config/settings.ts` 调整，用户设置持久化在 `localStorage`）；
- 隧道断开时不做端口探测（避免每个端口都等超时），卡片显示「未检测」。

## 项目结构

```
src/                      Vue 3 前端
  config/systems.json     ← 内网系统列表（改这里）
  config/settings.ts      超时 / 刷新间隔 / 自动连接
  composables/            useTailscale（状态与连接）、useSystems（健康检查）
  components/             StatusBar、SystemCard、SystemSheet
  lib/tauri.ts            所有 Tauri 调用的类型化封装
src-tauri/
  src/lib.rs, net.rs      应用命令：TCP 端口探测
  capabilities/           权限：opener 自定义 scheme、http 作用域、tailscale:default
  gen/android/            tauri android init 生成，需提交
plugins/tauri-plugin-tailscale/
  src/{lib,commands,desktop,mobile,probe,models,error}.rs
  android/  ios/          原生实现
  permissions/            插件权限集
```

## 路线图

- [ ] 把各系统的 `open` 地址填上（当前只有端口探测结果）
- [ ] 在真机上验证 Android 广播在 Android 12+ 后台启动限制下的表现
- [ ] 应用内编辑系统列表并持久化（`tauri-plugin-store`），支持远程拉取配置
- [ ] 生成应用图标（`pnpm tauri icon path/to/1024.png`，目前是 Tauri 默认图标）
- [ ] iOS：在 macOS 上 `tauri ios init` 并验证 Swift 插件
- [ ] 可选：桌面端系统托盘常驻 + 开机自启（`tauri-plugin-autostart`）
