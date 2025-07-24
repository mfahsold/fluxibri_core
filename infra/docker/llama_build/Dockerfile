FROM golang:1.24 AS llama-build
WORKDIR /src
ARG TARGETARCH
ARG LLAMA_CMAKE_ARGS
COPY third_party/llama.cpp /src/third_party/llama.cpp
RUN apt-get update && apt-get install -y build-essential cmake libcurl4-openssl-dev pkg-config && \
    if [ "$TARGETARCH" = "arm64" ]; then \
        export CFLAGS="-march=armv8-a -mno-dotprod -mno-i8mm" && \
        export CXXFLAGS="$CFLAGS"; \
    fi && \
    rm -rf /src/third_party/llama.cpp/build/$TARGETARCH && \
    cmake -DLLAMA_NATIVE=OFF ${LLAMA_CMAKE_ARGS:--DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF} \
        -S /src/third_party/llama.cpp \
        -B /src/third_party/llama.cpp/build/$TARGETARCH \
        -DLLAMA_BUILD_TESTS=OFF \
        -DBUILD_SHARED_LIBS=OFF \
        -DLLAMA_BUILD_COMMON=ON \
        -DLLAMA_CURL=ON && \
    cmake --build /src/third_party/llama.cpp/build/$TARGETARCH --config Release && \
    mkdir -p /src/build && \
    sh -c 'lib=$(find /src/third_party/llama.cpp/build/$TARGETARCH -name "libllama.*" | head -n1); cp "$lib" /src/build/'

