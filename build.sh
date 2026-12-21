#!/bin/bash
set -euo pipefail
export CGO_ENABLED=0 GOOS=linux
v=${1:-v3.7.0}
[[ $v =~ ^v(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})$ ]] || exit 1
go test -buildvcs=false ./...
GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags="-s -w -X main.version=$v" -o lintas-arm64 .
GOARCH=arm GOARM=7 go build -buildvcs=false -trimpath -ldflags="-s -w -X main.version=$v" -o lintas-armhf .
sha256sum lintas-arm64 lintas-armhf > SHA256SUMS
