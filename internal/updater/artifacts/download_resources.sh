#!/bin/sh

# This file is part of arduino-flasher-cli.
#
# SPDX-FileCopyrightText: Arduino s.r.l. and/or its affiliated companies
# SPDX-License-Identifier: GPL-3.0-or-later

set -e

BASE_DIR="$(cd "$(dirname "$0")" && pwd)"

REPO="arduino/qdl-packing"
TAG="v2.9.1-41"

# Work with paths relative to this script's directory: on Windows an absolute
# path contains a drive letter (e.g. D:\a\...) and tar interprets everything
# before the colon as a remote host, failing with "Cannot connect to D".
cd "$BASE_DIR"

# Each tag has its own folder, which is copied to the go:embed paths.
DEST="resources_qdl/$TAG"

# Download and extract Linux 64-bit
if [ ! -f "$DEST"/resources_linux_amd64/qdl ]; then
  mkdir -p "$DEST"/resources_linux_amd64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_Linux_64bit.tar.gz" --dir "$DEST"/resources_linux_amd64 --clobber
  tar -xzf "$DEST"/resources_linux_amd64/qdl_*_Linux_64bit.tar.gz -C "$DEST"/resources_linux_amd64 qdl
fi

# Download and extract Linux arm64
if [ ! -f "$DEST"/resources_linux_arm64/qdl ]; then
  mkdir -p "$DEST"/resources_linux_arm64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_Linux_ARM64.tar.gz" --dir "$DEST"/resources_linux_arm64 --clobber
  tar -xzf "$DEST"/resources_linux_arm64/qdl_*_Linux_ARM64.tar.gz -C "$DEST"/resources_linux_arm64 qdl
fi

# Download and extract Windows 64-bit
if [ ! -f "$DEST"/resources_windows_amd64/qdl.exe ]; then
  mkdir -p "$DEST"/resources_windows_amd64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_Windows_64bit.tar.gz" --dir "$DEST"/resources_windows_amd64 --clobber
  tar -xzf "$DEST"/resources_windows_amd64/qdl_*_Windows_64bit.tar.gz -C "$DEST"/resources_windows_amd64 qdl.exe
fi

# Download and extract Windows arm64
if [ ! -f "$DEST"/resources_windows_arm64/qdl.exe ]; then
  mkdir -p "$DEST"/resources_windows_arm64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_Windows_ARM64.tar.gz" --dir "$DEST"/resources_windows_arm64 --clobber
  tar -xzf "$DEST"/resources_windows_arm64/qdl_*_Windows_ARM64.tar.gz -C "$DEST"/resources_windows_arm64 qdl.exe
fi

# Download and extract macOS 64-bit
if [ ! -f "$DEST"/resources_darwin_amd64/qdl ]; then
  mkdir -p "$DEST"/resources_darwin_amd64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_macOS_64bit.tar.gz" --dir "$DEST"/resources_darwin_amd64 --clobber
  tar -xzf "$DEST"/resources_darwin_amd64/qdl_*_macOS_64bit.tar.gz -C "$DEST"/resources_darwin_amd64 qdl
fi

# Download and extract macOS arm64
if [ ! -f "$DEST"/resources_darwin_arm64/qdl ]; then
  mkdir -p "$DEST"/resources_darwin_arm64
  gh release download "$TAG" --repo "$REPO" --pattern "qdl_*_macOS_arm64.tar.gz" --dir "$DEST"/resources_darwin_arm64 --clobber
  tar -xzf "$DEST"/resources_darwin_arm64/qdl_*_macOS_arm64.tar.gz -C "$DEST"/resources_darwin_arm64 qdl
fi

# cleanup archive files
rm -rf "$DEST"/resources_*/*.tar.gz

cp -R "$DEST/." .

echo "All files downloaded, extracted, and organized successfully."
