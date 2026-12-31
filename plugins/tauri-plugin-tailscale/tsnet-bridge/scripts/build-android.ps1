param(
    [string[]]$Targets = @("aarch64-linux-android")
)

$ErrorActionPreference = "Stop"

$BridgeDir = Resolve-Path (Join-Path $PSScriptRoot "..")
$PluginDir = Resolve-Path (Join-Path $BridgeDir "..")
$RepoDir = Resolve-Path (Join-Path $PluginDir "..\..")
$PrebuiltDir = Join-Path $PluginDir "prebuilt"
$JniLibsDir = Join-Path $RepoDir "src-tauri\gen\android\app\src\main\jniLibs"

$Ndk = if ($env:NDK_HOME) { $env:NDK_HOME } elseif ($env:ANDROID_NDK_HOME) { $env:ANDROID_NDK_HOME } else { "$env:LOCALAPPDATA\Temp\opencode\android\sdk\ndk\28.2.13676358" }
if (-not (Test-Path $Ndk)) {
    throw "Android NDK not found at $Ndk"
}
$NdkBin = Join-Path $Ndk "toolchains\llvm\prebuilt\windows-x86_64\bin"

$GoTags = "ts_omit_aws,ts_omit_bird,ts_omit_tap,ts_omit_kube,ts_omit_ssh,ts_omit_taildrop,ts_omit_drive,ts_omit_webclient,ts_omit_capture,ts_omit_debug,ts_omit_relayserver"

$Map = @{
    "aarch64-linux-android"    = @{ Arch = "arm64"; Arm = "";  Clang = "aarch64-linux-android24-clang.cmd";     Abi = "arm64-v8a" }
    "armv7-linux-androideabi"  = @{ Arch = "arm";   Arm = "7"; Clang = "armv7a-linux-androideabi24-clang.cmd";  Abi = "armeabi-v7a" }
    "i686-linux-android"       = @{ Arch = "386";   Arm = "";  Clang = "i686-linux-android24-clang.cmd";        Abi = "x86" }
    "x86_64-linux-android"     = @{ Arch = "amd64"; Arm = "";  Clang = "x86_64-linux-android24-clang.cmd";      Abi = "x86_64" }
}

foreach ($Target in $Targets) {
    if (-not $Map.ContainsKey($Target)) {
        throw "Unsupported Android target: $Target"
    }
    $Cfg = $Map[$Target]
    $Cc = Join-Path $NdkBin $Cfg.Clang
    if (-not (Test-Path $Cc)) {
        throw "NDK clang not found at $Cc"
    }
    $OutDir = Join-Path $PrebuiltDir $Target
    $JniDir = Join-Path $JniLibsDir $Cfg.Abi
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
    New-Item -ItemType Directory -Force -Path $JniDir | Out-Null
    $OutFile = Join-Path $OutDir "libtsnetbridge.so"

    Write-Host "==> Building libtsnetbridge.so for $Target ($($Cfg.Abi))"
    Push-Location $BridgeDir
    try {
        $env:CGO_ENABLED = "1"
        $env:GOOS = "android"
        $env:GOARCH = $Cfg.Arch
        if ($Cfg.Arm) { $env:GOARM = $Cfg.Arm } else { Remove-Item Env:GOARM -ErrorAction SilentlyContinue }
        $env:CC = $Cc
        $env:CGO_LDFLAGS = "-Wl,-soname,libtsnetbridge.so -Wl,-z,max-page-size=16384"
        go build -buildmode=c-shared -trimpath -ldflags="-s -w" -tags $GoTags -o $OutFile ./capi
        if ($LASTEXITCODE -ne 0) { throw "go build failed for $Target" }
    }
    finally {
        Pop-Location
        Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH, Env:GOARM, Env:CC, Env:CGO_LDFLAGS -ErrorAction SilentlyContinue
    }
    Copy-Item -Force $OutFile (Join-Path $JniDir "libtsnetbridge.so")
    Get-Item $OutFile | Select-Object FullName, Length
}
