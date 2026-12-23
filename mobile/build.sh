#!/usr/bin/env bash
# Builds the Go kernel for Android, then the app: build.sh [debug|profile|release]
set -euo pipefail
cd "$(dirname "$0")"
mode="${1:-release}"
sdk="${ANDROID_HOME:?set ANDROID_HOME}"
ndk="${ANDROID_NDK_HOME:-$sdk/ndk/27.2.12479018}"
flutter="${FLUTTER:-flutter}"
case "$(uname -s)" in
MINGW* | MSYS*) host=windows-x86_64 ext=.cmd ;;
Darwin) host=darwin-x86_64 ext= ;;
*) host=linux-x86_64 ext= ;;
esac
(
	cd kernel
	CC="$ndk/toolchains/llvm/prebuilt/$host/bin/aarch64-linux-android26-clang$ext" \
		CGO_ENABLED=1 GOOS=android GOARCH=arm64 GOTOOLCHAIN=go1.27.3 \
		go build -trimpath -buildmode=c-shared -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" \
		-o ../app/android/app/src/main/jniLibs/arm64-v8a/libkernel.so .
	rm -f ../app/android/app/src/main/jniLibs/arm64-v8a/libkernel.h
)
cd app
"$flutter" --suppress-analytics build apk "--$mode" --target-platform android-arm64
