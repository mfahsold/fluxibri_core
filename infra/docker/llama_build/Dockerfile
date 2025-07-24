FROM golang:1.24 AS llama-build
WORKDIR /src
ARG TARGETARCH
ENV CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_DOTPROD=OFF -DLLAMA_ARM_I8MM=OFF"
ENV CFLAGS="-march=armv8-a -mno-dotprod -mno-i8mm"
ENV CXXFLAGS="${CFLAGS}"
COPY third_party/llama.cpp /src/third_party/llama.cpp
RUN apt-get update && apt-get install -y build-essential cmake libcurl4-openssl-dev pkg-config && \
    rm -rf /src/third_party/llama.cpp/build/$TARGETARCH && \
    cmake ${CMAKE_ARGS} -S /src/third_party/llama.cpp -B /src/third_party/llama.cpp/build/$TARGETARCH -DLLAMA_BUILD_TESTS=OFF -DBUILD_SHARED_LIBS=OFF -DLLAMA_BUILD_COMMON=ON -DLLAMA_CURL=ON && \
    cmake --build /src/third_party/llama.cpp/build/$TARGETARCH --config Release && \
    mkdir -p /src/build && \
    sh -c 'lib=$(find /src/third_party/llama.cpp/build/$TARGETARCH -name "libllama.*" | head -n1); cp "$lib" /src/build/'

