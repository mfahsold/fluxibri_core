# toolchain-arm64.cmake
# Placeholder for upcoming native builds; use for manual cross-compiling.
set(CMAKE_SYSTEM_NAME    Linux)                           # Zielsystem ist Linux
set(CMAKE_SYSTEM_PROCESSOR aarch64)                       # Zielprozessor ARM64
set(CMAKE_C_COMPILER     aarch64-linux-gnu-gcc)           # C-Cross-Compiler
set(CMAKE_CXX_COMPILER   aarch64-linux-gnu-g++)           # C++-Cross-Compiler

# Nur in Root-Paths suchen, damit keine Host-Bibliotheken gemischt werden
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)              
set(CMAKE_FIND_ROOT_PATH_MODE_LIBRARY ONLY)               
set(CMAKE_FIND_ROOT_PATH_MODE_INCLUDE ONLY)               
