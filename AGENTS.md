# AGENTS.md

给在此仓库工作的 AI 代理的说明。

## 这是什么

Tauri 2 + Vue 3 + TS + 内置 Go `tsnet` 的移动 App：全程在本 App 内完成内置 Tailscale 连接与内置浏览器 WebView 打开，不跳转官方 Tailscale App 也不跳转第三方浏览器。
移动端（Android / iOS 17+）通过 Go `tsnet` 静态库（`libtsnetbridge.a`）+ 本地回环代理驱动原生内置 WebView；桌面端通过纯 Go `tsnet-helper` 子进程 + Tauri 代理窗口运行。

## 常用命令（Windows / PowerShell）

- 包管理器用 **`pnpm.cmd`**（`pnpm.ps1` 会被执行策略拦截）。
- `pnpm.cmd tauri dev` 桌面预览；`pnpm.cmd tauri android dev|build --apk --debug`。
- 类型检查：`pnpm.cmd build`（vue-tsc + vite）。
- Rust：`cargo check --manifest-path src-tauri/Cargo.toml`；
  测试见 README「常用命令」。改动插件后要跑插件的 `cargo test`。
- `ANDROID_HOME` / `NDK_HOME` 已在用户环境变量中；当前 shell 若没有，需先设置。

## 约定

- **不要用 PowerShell `Set-Content` 改源码文件**（会写成 ANSI 编码、破坏中文），用编辑工具。
- 前端只通过 `src/lib/tauri.ts` 调用 Tauri；不要在组件里直接拼 `plugin:xxx|yyy` 命名。
- 地址解析与内网判定是纯函数，在 `src/lib/address.ts`；新增规则要同步 README「内网地址的判定规则」。
- 最近访问在 `src/config/recent.ts`，经 `tauri-plugin-store` 持久化，浏览器预览回退 localStorage。
- 插件命令改动要同步三处：`plugins/tauri-plugin-tailscale/build.rs` 的 `COMMANDS`、
  `permissions/default.toml`、`src/lib.rs` 的 `generate_handler!`；Android 侧方法名需与
  `mobile.rs` 中 `run_mobile_plugin("方法名")` 完全一致。
- 新增需要打开的 URL scheme 要加到 `src-tauri/capabilities/default.json` 的 opener scope，
  并同步 `src/types.ts` 的 `OPEN_SCHEMES`（地址解析用它校验 scheme）。
- `src-tauri/gen/` 由 Tauri CLI 生成，需要提交；`tauri.settings.gradle` / `tauri.build.gradle.kts`
  会在每次 android dev/build 时重新生成，不要手改。
- 应用图标源文件在 `src-tauri/icons/source/`；`pnpm tauri icon` 后要把
  `gen/android/app/src/main/res/values/ic_launcher_background.xml` 的颜色改成与图标边缘匹配的值。
- CI / 发版流程在 `.github/workflows/ci-build.yml`（参照 ReadCraft）。签名靠 GitHub secrets + 临时生成的
  `src-tauri/gen/android/keystore.properties`，`*.jks` / `*.keystore` 已 gitignore，**任何签名材料都不要提交**。
  `app/build.gradle.kts` 是手改过的（加了 signingConfigs），不是 CLI 自动生成文件。

## 已知坑

- `tauri plugin new` 需要交互终端，在代理环境里会报 "not a terminal"；插件结构参照
  `plugins/tauri-plugin-tailscale`。
- tauri-runtime 2.12 起 `Runtime` 不再带 `Send + Sync`，插件状态用 `PhantomData<fn() -> R>`。
- quad100 对非 tailnet 域名可能返回 SERVFAIL（没配上游 DNS），这仍算「有应答」。
- 自签证书的 HTTPS 站点（如群晖 DSM :5001）在系统浏览器里会有证书警告，属正常现象。
