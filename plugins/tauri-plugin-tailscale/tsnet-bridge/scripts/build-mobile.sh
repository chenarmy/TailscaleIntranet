#!/usr/bin/env bash
set -euo pipefail

# Builds embedded Go tsnet bridge libraries for mobile Rust targets:
#   - Android: -buildmode=c-shared -> prebuilt/<target>/libtsnetbridge.so
#              and copies to src-tauri/gen/android/app/src/main/jniLibs/<abi>/libtsnetbridge.so
#   - iOS:     -buildmode=c-archive -> prebuilt/<target>/libtsnetbridge.a
#
# Usage:
#   bash build-mobile.sh aarch64-linux-android
#   bash build-mobile.sh aarch64-linux-android armv7-linux-androideabi i686-linux-android x86_64-linux-android
#   bash build-mobile.sh aarch64-apple-ios

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BRIDGE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PLUGIN_DIR="$(cd "$BRIDGE_DIR/.." && pwd)"
REPO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
PREBUILT_DIR="$PLUGIN_DIR/prebuilt"
JNI_LIBS_DIR="$REPO_DIR/src-tauri/gen/android/app/src/main/jniLibs"

GO_TAGS="ts_omit_aws,ts_omit_bird,ts_omit_tap,ts_omit_kube,ts_omit_ssh,ts_omit_taildrop,ts_omit_drive,ts_omit_webclient,ts_omit_capture,ts_omit_debug,ts_omit_relayserver"

find_ndk_clang() {
  local clang_name="$1"
  local ndk="${NDK_HOME:-${ANDROID_NDK_HOME:-}}"
  if [ -z "$ndk" ] && [ -n "${ANDROID_HOME:-}" ] && [ -d "$ANDROID_HOME/ndk" ]; then
    ndk="$(ls -d "$ANDROID_HOME/ndk"/* 2>/dev/null | sort -V | tail -n1)"
  fi
  if [ -z "$ndk" ]; then
    echo "NDK_HOME / ANDROID_NDK_HOME is not set" >&2
    exit 1
  fi
  local host_tag
  case "$(uname -s)" in
    Linux) host_tag="linux-x86_64" ;;
    Darwin) host_tag="darwin-x86_64" ;;
    *) host_tag="windows-x86_64" ;;
  esac
  local cc="$ndk/toolchains/llvm/prebuilt/$host_tag/bin/$clang_name"
  if [ ! -x "$cc" ]; then
    echo "NDK clang not found at $cc" >&2
    exit 1
  fi
  echo "$cc"
}

build_android() {
  local target="$1"
  local goarch="$2"
  local goarm="$3"
  local clang_name="$4"
  local abi="$5"

  local out_dir="$PREBUILT_DIR/$target"
  local jni_dir="$JNI_LIBS_DIR/$abi"
  mkdir -p "$out_dir" "$jni_dir"
  local out_file="$out_dir/libtsnetbridge.so"
  local cc
  cc="$(find_ndk_clang "$clang_name")"

  echo "==> Building libtsnetbridge.so for $target ($abi)"
  (
    cd "$BRIDGE_DIR"
    if [ -n "$goarm" ]; then
      CGO_ENABLED=1 GOOS=android GOARCH="$goarch" GOARM="$goarm" CC="$cc" \
        CGO_LDFLAGS="-Wl,-soname,libtsnetbridge.so -Wl,-z,max-page-size=16384" \
        go build -buildmode=c-shared -trimpath -ldflags="-s -w" -tags "$GO_TAGS" -o "$out_file" ./capi
    else
      CGO_ENABLED=1 GOOS=android GOARCH="$goarch" CC="$cc" \
        CGO_LDFLAGS="-Wl,-soname,libtsnetbridge.so -Wl,-z,max-page-size=16384" \
        go build -buildmode=c-shared -trimpath -ldflags="-s -w" -tags "$GO_TAGS" -o "$out_file" ./capi
    fi
  )
  cp "$out_file" "$jni_dir/libtsnetbridge.so"
  ls -lh "$out_file"
}

build_target() {
  local target="$1"
  case "$target" in
    aarch64-linux-android)
      build_android "$target" arm64 "" aarch64-linux-android24-clang arm64-v8a
      ;;
    armv7-linux-androideabi)
      build_android "$target" arm 7 armv7a-linux-androideabi24-clang armeabi-v7a
      ;;
    i686-linux-android)
      build_android "$target" 386 "" i686-linux-android24-clang x86
      ;;
    x86_64-linux-android)
      build_android "$target" amd64 "" x86_64-linux-android24-clang x86_64
      ;;
    aarch64-apple-ios)
      local out_dir="$PREBUILT_DIR/$target"
      mkdir -p "$out_dir"
      local out_file="$out_dir/libtsnetbridge.a"
      local sdk cc
      sdk="$(xcrun --sdk iphoneos --show-sdk-path)"
      cc="$(xcrun --sdk iphoneos --find clang)"
      echo "==> Building libtsnetbridge.a for $target"
      (cd "$BRIDGE_DIR" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 \
        CC="$cc" \
        CGO_CFLAGS="-arch arm64 -isysroot $sdk -miphoneos-version-min=17.0" \
        CGO_LDFLAGS="-arch arm64 -isysroot $sdk -miphoneos-version-min=17.0" \
        go build -buildmode=c-archive -trimpath -ldflags="-s -w" -tags "$GO_TAGS" -o "$out_file" ./capi)
      ls -lh "$out_file"
      ;;
    aarch64-apple-ios-sim)
      local out_dir="$PREBUILT_DIR/$target"
      mkdir -p "$out_dir"
      local out_file="$out_dir/libtsnetbridge.a"
      local sdk cc
      sdk="$(xcrun --sdk iphonesimulator --show-sdk-path)"
      cc="$(xcrun --sdk iphonesimulator --find clang)"
      echo "==> Building libtsnetbridge.a for $target"
      (cd "$BRIDGE_DIR" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 \
        CC="$cc" \
        CGO_CFLAGS="-arch arm64 -isysroot $sdk -mios-simulator-version-min=17.0" \
        CGO_LDFLAGS="-arch arm64 -isysroot $sdk -mios-simulator-version-min=17.0" \
        go build -buildmode=c-archive -trimpath -ldflags="-s -w" -tags "$GO_TAGS" -o "$out_file" ./capi)
      ls -lh "$out_file"
      ;;
    *)
      echo "Unsupported target: $target" >&2
      exit 1
      ;;
  esac
}

if [ "$#" -eq 0 ]; then
  echo "Usage: $0 <rust-target> [...]" >&2
  exit 1
fi

for t in "$@"; do
  build_target "$t"
done
