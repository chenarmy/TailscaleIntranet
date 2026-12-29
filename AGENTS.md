# AGENTS.md

给在此仓库工作的 AI 代理的说明。

## 这是什么

Tauri 2 + Vue 3 + TS 的移动 App：静默保持 Tailscale 连接并访问 tailnet 内的多个系统。
关键事实见 `README.md`「静默在各平台的真实含义」：Android 通过官方广播 Intent 静默连接，
iOS 系统不允许第三方控制 VPN（只能检测 + 引导），桌面端走 `tailscale` CLI。

## 常用命令（Windows / PowerShell）

- 包管理器用 **`pnpm.cmd`**（`pnpm.ps1` 会被执行策略拦截）。
- `pnpm.cmd tauri dev` 桌面预览；`pnpm.cmd tauri android dev|build --apk`。
- 类型检查：`pnpm.cmd build`（vue-tsc + vite）。
- Rust：`cargo check --manifest-path src-tauri/Cargo.toml`；
  测试见 README「常用命令」。改动插件后要跑插件的 `cargo test`。
- `ANDROID_HOME` / `NDK_HOME` 已在用户环境变量中；当前 shell 若没有，需先设置。

## 约定

- **不要用 PowerShell `Set-Content` 改源码文件**（会写成 ANSI 编码、破坏中文），用编辑工具。
- 前端只通过 `src/lib/tauri.ts` 调用 Tauri；不要在组件里直接拼 `plugin:xxx|yyy` 命令名。
- 内网系统列表在 `src/config/systems.json`，加载时经 `src/config/systems.ts` 校验。
- 插件命令改动要同步三处：`plugins/tauri-plugin-tailscale/build.rs` 的 `COMMANDS`、
  `permissions/default.toml`、`src/lib.rs` 的 `generate_handler!`；Android 侧方法名需与
  `mobile.rs` 中 `run_mobile_plugin("方法名")` 完全一致。
- 新增需要打开的 URL scheme 要加到 `src-tauri/capabilities/default.json` 的 opener scope。
- `src-tauri/gen/` 由 Tauri CLI 生成，需要提交；`tauri.settings.gradle` / `tauri.build.gradle.kts`
  会在每次 android dev/build 时重新生成，不要手改。

## 已知坑

- `tauri plugin new` 需要交互终端，在代理环境里会报 "not a terminal"；插件结构参照
  `plugins/tauri-plugin-tailscale`。
- tauri-runtime 2.12 起 `Runtime` 不再带 `Send + Sync`，插件状态用 `PhantomData<fn() -> R>`。
- quad100 对非 tailnet 域名可能返回 SERVFAIL（没配上游 DNS），这仍算「有应答」。
