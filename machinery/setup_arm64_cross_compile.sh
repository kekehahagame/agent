#!/bin/bash
# Script to install cross-compilation tools and ARM64 FFmpeg dependencies on Ubuntu/WSL (amd64)

echo "Adding arm64 architecture to dpkg..."
sudo dpkg --add-architecture arm64

echo "Updating apt repositories..."
sudo apt-get update

echo "Installing ARM64 GCC Cross-Compiler and pkg-config..."
sudo apt-get install -y gcc-aarch64-linux-gnu g++-aarch64-linux-gnu libc6-dev-arm64-cross pkg-config

echo "Installing FFmpeg development libraries for ARM64..."
sudo apt-get install -y libavcodec-dev:arm64 libavformat-dev:arm64 libavutil-dev:arm64 libswscale-dev:arm64

echo "============================================================"
echo "Installation complete!"
echo "Now you can compile the Agent for aarch64 by running:"
echo ""
echo "env CGO_ENABLED=1 \\"
echo "    GOOS=linux \\"
echo "    GOARCH=arm64 \\"
echo "    CC=aarch64-linux-gnu-gcc \\"
echo "    CXX=aarch64-linux-gnu-g++ \\"
echo "    PKG_CONFIG_PATH=/usr/lib/aarch64-linux-gnu/pkgconfig \\"
echo "    go build -o machinery_prod main.go"
echo "============================================================"
