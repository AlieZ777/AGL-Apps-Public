#!/bin/sh
set -eu
cd "$(dirname "$0")/src"
GO111MODULE=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o ../nsport-studio .
