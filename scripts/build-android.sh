#!/usr/bin/env bash
# Builds the Android trial app: the interface, the Go core (gomobile) and a debug APK in build/bin.
# Needs Go, Node, JDK 17 or later, Gradle 8.13 or later, and the Android SDK with an NDK (ANDROID_HOME).
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
: "${ANDROID_HOME:?set ANDROID_HOME to the Android SDK}"

npm ci --prefix frontend
npm run build --prefix frontend
rm -rf android/app/src/main/assets
mkdir -p android/app/src/main/assets android/app/libs build/bin
cp -R frontend/dist/. android/app/src/main/assets/

# gomobile and gobind at the version go.mod names.
tools="$(mktemp -d)"
trap 'rm -rf "$tools"' EXIT
version="$(go list -m -f '{{.Version}}' golang.org/x/mobile)"
GOBIN="$tools" go install "golang.org/x/mobile/cmd/gomobile@$version"
GOBIN="$tools" go install "golang.org/x/mobile/cmd/gobind@$version"
# Phones are arm64. An amd64 build is only for the CI emulator check: the SQLite driver makes system calls
# there that Android forbids to apps (scripts/check-android.sh).
# The store tag leaves out the desktop's updater.
PATH="$tools:$PATH" gomobile bind -target="${ANDROID_TARGETS:-android/arm64}" -androidapi 26 -tags store -trimpath -ldflags="-s -w" \
  -javapkg io.github.perlsowisdom.glossa.core -o android/app/libs/glossa.aar ./mobile

gradle -p android --no-daemon assembleDebug
cp android/app/build/outputs/apk/debug/app-debug.apk build/bin/Glossa-android-trial.apk
ls -lh build/bin/Glossa-android-trial.apk
