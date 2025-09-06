cmake_minimum_required(VERSION 3.16)
project(bitnet_stub C)

set(CMAKE_C_STANDARD 99)

add_library(bitnet STATIC
    src/bitnet.c
)

target_include_directories(bitnet PUBLIC
    $<BUILD_INTERFACE:${CMAKE_CURRENT_SOURCE_DIR}/include>
    $<INSTALL_INTERFACE:include>
)

include(GNUInstallDirs)
install(TARGETS bitnet
    ARCHIVE DESTINATION ${CMAKE_INSTALL_LIBDIR}
    LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
    RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR}
)
install(DIRECTORY include/ DESTINATION ${CMAKE_INSTALL_INCLUDEDIR})

# Generate a simple pkg-config file on install
set(prefix ${CMAKE_INSTALL_PREFIX})
set(exec_prefix ${CMAKE_INSTALL_PREFIX})
set(libdir ${CMAKE_INSTALL_FULL_LIBDIR})
set(includedir ${CMAKE_INSTALL_FULL_INCLUDEDIR})
file(WRITE ${CMAKE_CURRENT_BINARY_DIR}/bitnet.pc.in "prefix=@prefix@\nexec_prefix=@exec_prefix@\nlibdir=@libdir@\nincludedir=@includedir@\n\nName: bitnet\nDescription: BitNet cgo stub library\nVersion: 0.1\nLibs: -L${libdir} -lbitnet\nCflags: -I${includedir}\n")
configure_file(${CMAKE_CURRENT_BINARY_DIR}/bitnet.pc.in ${CMAKE_CURRENT_BINARY_DIR}/bitnet.pc @ONLY)
install(FILES ${CMAKE_CURRENT_BINARY_DIR}/bitnet.pc DESTINATION ${CMAKE_INSTALL_LIBDIR}/pkgconfig)

