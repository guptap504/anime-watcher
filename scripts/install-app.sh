#!/bin/sh
set -eu

ROOT="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)"
APP_NAME="Anime Watcher"
APP_DIR="/Applications/${APP_NAME}.app"
GO_BIN="${GO_BIN:-go}"

echo "Building aniwatch (Go + MyGo release)..."
(
    cd "$ROOT"
    CGO_ENABLED=0 "$GO_BIN" build \
        -trimpath \
        -tags mygo_noinspector \
        -ldflags "-s -w -X github.com/egoist/mygo.production=1" \
        -o "$ROOT/aniwatch" .
)

mkdir -p "$HOME/.local/bin"
ln -sf "$ROOT/aniwatch" "$HOME/.local/bin/aniwatch"

ICON_DIR="$ROOT/assets"
ICNS_PATH="$ICON_DIR/AppIcon.icns"
ICON_SRC="$ICON_DIR/icon_source.jpg"
mkdir -p "$ICON_DIR"

if [ ! -f "$ICNS_PATH" ] || [ "$ICON_SRC" -nt "$ICNS_PATH" ] || [ "$ROOT/scripts/mask-icon.swift" -nt "$ICNS_PATH" ]; then
    if [ ! -f "$ICON_SRC" ]; then
        echo "Missing icon source: $ICON_SRC" >&2
        exit 1
    fi
    echo "Generating AppIcon.icns..."
    TMP_ICON=$(mktemp -d "${TMPDIR:-/tmp}/aniwatch-icon.XXXXXX")
    trap 'rm -rf "$TMP_ICON"' EXIT
    swift "$ROOT/scripts/mask-icon.swift" "$ICON_SRC" "$TMP_ICON/icon_1024.png"
    ICONSET="$TMP_ICON/AppIcon.iconset"
    mkdir -p "$ICONSET"
    sips -z 16 16     "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_16x16.png" >/dev/null
    sips -z 32 32     "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_16x16@2x.png" >/dev/null
    sips -z 32 32     "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_32x32.png" >/dev/null
    sips -z 64 64     "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_32x32@2x.png" >/dev/null
    sips -z 128 128   "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_128x128.png" >/dev/null
    sips -z 256 256   "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_128x128@2x.png" >/dev/null
    sips -z 256 256   "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_256x256.png" >/dev/null
    sips -z 512 512   "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_256x256@2x.png" >/dev/null
    sips -z 512 512   "$TMP_ICON/icon_1024.png" --out "$ICONSET/icon_512x512.png" >/dev/null
    cp "$TMP_ICON/icon_1024.png" "$ICONSET/icon_512x512@2x.png"
    iconutil -c icns "$ICONSET" -o "$ICNS_PATH"
fi

echo "Assembling $APP_DIR..."
rm -rf "$APP_DIR"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

install -m 755 "$ROOT/aniwatch" "$APP_DIR/Contents/MacOS/aniwatch"
cp "$ICNS_PATH" "$APP_DIR/Contents/Resources/AppIcon.icns"

cat > "$APP_DIR/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleDevelopmentRegion</key>
    <string>en</string>
    <key>CFBundleDisplayName</key>
    <string>Anime Watcher</string>
    <key>CFBundleExecutable</key>
    <string>aniwatch</string>
    <key>CFBundleIconFile</key>
    <string>AppIcon</string>
    <key>CFBundleIdentifier</key>
    <string>com.aniwatch.app</string>
    <key>CFBundleInfoDictionaryVersion</key>
    <string>6.0</string>
    <key>CFBundleName</key>
    <string>Anime Watcher</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleShortVersionString</key>
    <string>1.0.0</string>
    <key>CFBundleVersion</key>
    <string>1</string>
    <key>LSApplicationCategoryType</key>
    <string>public.app-category.video</string>
    <key>LSMinimumSystemVersion</key>
    <string>13.0</string>
    <key>NSHighResolutionCapable</key>
    <true/>
    <key>NSSupportsAutomaticGraphicsSwitching</key>
    <true/>
    <key>NSLocalNetworkUsageDescription</key>
    <string>Anime Watcher uses your local network to discover and cast anime to Chromecast and Google TV devices.</string>
    <key>NSBonjourServices</key>
    <array>
        <string>_googlecast._tcp</string>
    </array>
</dict>
</plist>
EOF

echo "Ad-hoc signing $APP_DIR..."
codesign --force --deep --sign - "$APP_DIR"

LSREG="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
if [ -x "$LSREG" ]; then
    "$LSREG" -f "$APP_DIR"
fi
mdimport "$APP_DIR" 2>/dev/null || true

echo "Installed: $APP_DIR"
