#!/bin/bash
# Install ONNX Runtime 1.22+ for ARM64

set -euo pipefail

ONNX_VERSION="${1:-1.22.0}"
ARCH="$(uname -m)"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"

echo "🔧 Installing ONNX Runtime ${ONNX_VERSION} for ${OS}-${ARCH}..."

# Map architecture names
case "${ARCH}" in
    aarch64) ONNX_ARCH="aarch64" ;;
    arm64) ONNX_ARCH="aarch64" ;;
    x86_64) ONNX_ARCH="x64" ;;
    *) echo "❌ Unsupported architecture: ${ARCH}"; exit 1 ;;
esac

# Download URL
BASE_URL="https://github.com/microsoft/onnxruntime/releases/download/v${ONNX_VERSION}"
ARCHIVE="onnxruntime-${OS}-${ONNX_ARCH}-${ONNX_VERSION}.tgz"
DOWNLOAD_URL="${BASE_URL}/${ARCHIVE}"

echo "📥 Downloading from: ${DOWNLOAD_URL}"

# Create temp directory
TMP_DIR=$(mktemp -d)
trap "rm -rf ${TMP_DIR}" EXIT

cd "${TMP_DIR}"

# Download and extract
if ! curl -L -o "${ARCHIVE}" "${DOWNLOAD_URL}"; then
    echo "❌ Failed to download ONNX Runtime"
    echo "💡 Check if version ${ONNX_VERSION} is available at:"
    echo "   https://github.com/microsoft/onnxruntime/releases"
    exit 1
fi

tar -xzf "${ARCHIVE}"

# Find extracted directory
EXTRACTED_DIR=$(find . -maxdepth 1 -type d -name "onnxruntime-*" | head -1)

if [ -z "${EXTRACTED_DIR}" ]; then
    echo "❌ Failed to find extracted directory"
    exit 1
fi

echo "✅ Downloaded and extracted to: ${EXTRACTED_DIR}"

# Install shared libraries
LIB_DIR="/usr/local/lib"
INCLUDE_DIR="/usr/local/include"

echo "📦 Installing libraries to ${LIB_DIR}..."
sudo mkdir -p "${LIB_DIR}"
# Clean up any existing broken symlinks, directories, or old files
sudo rm -rf "${LIB_DIR}/libonnxruntime"* || true
sudo cp -v "${EXTRACTED_DIR}"/lib/libonnxruntime.so.* "${LIB_DIR}/"

# Create symlink
ONNX_SO=$(ls "${LIB_DIR}"/libonnxruntime.so.* | head -1)
sudo ln -sf "$(basename ${ONNX_SO})" "${LIB_DIR}/libonnxruntime.so"

echo "📦 Installing headers to ${INCLUDE_DIR}..."
sudo mkdir -p "${INCLUDE_DIR}"
# Clean up any existing directory
sudo rm -rf "${INCLUDE_DIR}/onnxruntime" || true
sudo mkdir -p "${INCLUDE_DIR}/onnxruntime"
sudo cp -rv "${EXTRACTED_DIR}"/include/* "${INCLUDE_DIR}/onnxruntime/"

# Update library cache
echo "🔄 Updating library cache..."
sudo ldconfig

# Verify installation
echo "✅ ONNX Runtime installed successfully!"
echo ""
echo "📊 Installed files:"
ls -lh "${LIB_DIR}"/libonnxruntime.so*
echo ""
echo "📍 Include directory:"
ls "${INCLUDE_DIR}/onnxruntime/"

# Test
echo ""
echo "🧪 Testing ONNX Runtime..."
cat > test_onnx_version.c << 'EOF'
#include <stdio.h>
#include <onnxruntime/core/session/onnxruntime_c_api.h>

int main() {
    const OrtApi* api = OrtGetApiBase()->GetApi(ORT_API_VERSION);
    if (api == NULL) {
        printf("❌ Failed to get ONNX Runtime API\n");
        return 1;
    }
    
    const char* version = NULL;
    OrtStatus* status = api->GetVersionString(&version);
    if (status != NULL) {
        printf("❌ Failed to get version: %s\n", api->GetErrorMessage(status));
        api->ReleaseStatus(status);
        return 1;
    }
    
    printf("✅ ONNX Runtime version: %s\n", version);
    printf("✅ API version: %d\n", ORT_API_VERSION);
    return 0;
}
EOF

if gcc test_onnx_version.c -I"${INCLUDE_DIR}/onnxruntime" -L"${LIB_DIR}" -lonnxruntime -o test_onnx_version 2>/dev/null; then
    LD_LIBRARY_PATH="${LIB_DIR}:${LD_LIBRARY_PATH:-}" ./test_onnx_version
    rm -f test_onnx_version test_onnx_version.c
else
    echo "⚠️  Could not compile test (gcc may not be available)"
fi

echo ""
echo "💡 To use in containers, ensure LD_LIBRARY_PATH includes: ${LIB_DIR}"
echo "💡 Or mount ${LIB_DIR} into the container"
