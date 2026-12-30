#!/usr/bin/env bash
# 生成 Android 正式签名用的 keystore，并把 GitHub Actions 需要的 4 个 secrets 写进仓库。
#
# 用法（在仓库根目录，需要 keytool、openssl、base64、gh）：
#   bash tools/release/android-signing.sh            # 只生成 keystore（已存在则跳过），不写 secrets
#   bash tools/release/android-signing.sh --apply    # 生成后用 gh secret set 写入 GitHub
#
# 约定与 ReadCraft 相同：材料保存在 ~/.tailscale-intranet-signing/
#   tailscale-intranet-release.jks    keystore 本体（务必备份，丢失后无法再更新已安装的 App）
#   ANDROID_KEYSTORE_BASE64.txt       keystore 的 base64，对应 secret ANDROID_KEYSTORE_BASE64
#   secrets-info.txt                  别名与密码
# 仓库里的 .gitignore 已排除 *.jks / *.keystore / keystore.properties，不要把签名材料提交进仓库。
set -euo pipefail

DIR="${HOME}/.tailscale-intranet-signing"
REPO="${REPO:-chenarmy/TailscaleIntranet}"
ALIAS="tailscale-intranet"
KEYSTORE="$DIR/tailscale-intranet-release.jks"
INFO="$DIR/secrets-info.txt"
B64="$DIR/ANDROID_KEYSTORE_BASE64.txt"
APPLY="${1:-}"

KEYTOOL="${JAVA_HOME:+$JAVA_HOME/bin/keytool}"
# Git Bash 下把 Windows 风格的 JAVA_HOME 转成 POSIX 路径
if [ -n "${JAVA_HOME:-}" ] && command -v cygpath >/dev/null 2>&1; then
  KEYTOOL="$(cygpath -u "$JAVA_HOME")/bin/keytool"
fi
KEYTOOL="${KEYTOOL:-keytool}"
command -v "$KEYTOOL" >/dev/null 2>&1 || { echo "keytool not found (set JAVA_HOME or put it on PATH)" >&2; exit 1; }

mkdir -p "$DIR"
chmod 700 "$DIR"

if [ ! -f "$KEYSTORE" ]; then
  # PKCS12 的 key 口令必须与 store 口令相同，所以这里只生成一个口令
  PASSWORD="$(openssl rand -base64 36 | tr -d '/+=' | cut -c1-24)"
  echo "Generating release keystore at $KEYSTORE ..."
  "$KEYTOOL" -genkeypair -v \
    -keystore "$KEYSTORE" -storetype PKCS12 \
    -alias "$ALIAS" -keyalg RSA -keysize 2048 -validity 10000 \
    -storepass "$PASSWORD" -keypass "$PASSWORD" \
    -dname "CN=Tailscale Intranet, OU=Mobile, O=$REPO, L=Unknown, ST=Unknown, C=CN" > /dev/null
  base64 -w0 "$KEYSTORE" > "$B64"
  cat > "$INFO" <<EOF
repo=$REPO
alias=$ALIAS
password=$PASSWORD
keystore=$KEYSTORE
EOF
  chmod 600 "$DIR"/*
  echo "Done. Keep a backup of the whole $DIR directory."
else
  echo "Keystore already exists: $KEYSTORE (skipping generation)"
fi

if [ ! -f "$B64" ] || [ ! -f "$INFO" ]; then
  echo "Missing $B64 or $INFO; regenerate them from the keystore manually." >&2
  exit 1
fi

# shellcheck disable=SC1090
PASSWORD="$(sed -n 's/^password=//p' "$INFO")"

if [ "$APPLY" = "--apply" ]; then
  echo "Writing secrets to $REPO ..."
  gh secret set ANDROID_KEYSTORE_BASE64 -R "$REPO" < "$B64"
  printf '%s' "$PASSWORD" | gh secret set ANDROID_KEYSTORE_PASSWORD -R "$REPO"
  printf '%s' "$ALIAS" | gh secret set ANDROID_KEY_ALIAS -R "$REPO"
  printf '%s' "$PASSWORD" | gh secret set ANDROID_KEY_PASSWORD -R "$REPO"
  gh secret list -R "$REPO"
else
  echo
  echo "Run the following to configure GitHub Actions (or re-run with --apply):"
  echo "  gh secret set ANDROID_KEYSTORE_BASE64 -R $REPO < $B64"
  echo "  gh secret set ANDROID_KEYSTORE_PASSWORD -R $REPO"
  echo "  gh secret set ANDROID_KEY_ALIAS -R $REPO      # value: $ALIAS"
  echo "  gh secret set ANDROID_KEY_PASSWORD -R $REPO"
  echo "  (passwords are in $INFO)"
fi
