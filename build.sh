#!/bin/sh
# Builds bin/fvb-media (Objective-C++, Metal, VideoToolbox) and bin/fvb (Go server with the window).
# Nothing is downloaded: the Go modules must already be in the module cache.
set -eu
cd "$(dirname "$0")"
export MACOSX_DEPLOYMENT_TARGET=${MACOS_MIN:-14.0} GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=1
# In the flags as well: Go would otherwise reuse objects built for a newer macOS.
export CGO_CFLAGS="-O2 -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET" CGO_LDFLAGS="-mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"
VERSION=$(tr -d '\r\n ' < VERSION)
mkdir -p bin
clang++ -arch arm64 -std=c++20 -O2 -fobjc-arc -Wall -DFVB_VERSION="\"$VERSION\"" -Ithird_party/omt native/media.mm -o bin/fvb-media \
	third_party/omt/libomt.dylib -Wl,-rpath,@executable_path -Wl,-rpath,@executable_path/../Frameworks \
	-framework Foundation -framework Metal -framework VideoToolbox -framework CoreMedia -framework CoreVideo -framework IOKit
cp -f third_party/omt/*.dylib bin/
[ "${1:-}" = native ] && exit 0
cd server
go vet ./...
go test ./...
go build -buildvcs=false -trimpath -ldflags "-X main.version=$VERSION" -o ../bin/fvb .
echo "FastVideo OMT LANshare $VERSION built in bin"
