cmake_minimum_required(VERSION 3.20)

if(CMAKE_CURRENT_SOURCE_DIR STREQUAL CMAKE_SOURCE_DIR)
    project(tbdspeak_bridge LANGUAGES CXX)
endif()

# 64-bit Arma only
if(NOT CMAKE_SIZEOF_VOID_P EQUAL 8)
    message(STATUS "tbdspeak_bridge: skipped, x64 only")
    return()
endif()

if(CMAKE_VERSION VERSION_LESS 3.25)
    message(STATUS "tbdspeak_bridge: skipped, needs CMake >= 3.25 (cmake -E env --modify)")
    return()
endif()

# The bridge is Go, cgo needs a MinGW gcc (MSVC does not work)
find_program(TFAR_GO_EXECUTABLE go DOC "Go toolchain for tbdspeak_bridge")
find_program(TFAR_CGO_CC NAMES gcc x86_64-w64-mingw32-gcc DOC "MinGW-w64 gcc for tbdspeak_bridge")
if(NOT TFAR_GO_EXECUTABLE OR NOT TFAR_CGO_CC)
    message(STATUS "tbdspeak_bridge: skipped, needs Go and a MinGW-w64 gcc (TFAR_GO_EXECUTABLE, TFAR_CGO_CC)")
    return()
endif()

# gcc finds its own DLLs through PATH
get_filename_component(TFAR_CGO_CC_DIR "${TFAR_CGO_CC}" DIRECTORY)
set(TBDSPEAK_BRIDGE_DLL "${CMAKE_CURRENT_BINARY_DIR}/$<CONFIG>/tbdspeak_bridge_x64.dll")

# Every distinct binary needs a BattlEye whitelist pass, so the same source and
# toolchain must give the same bytes: no paths, no VCS stamp, no build id.
# Always run, go has its own cache.
add_custom_target(tbdspeak_bridge ALL
    COMMAND ${CMAKE_COMMAND} -E env
        "--modify" "PATH=path_list_prepend:${TFAR_CGO_CC_DIR}"
        CGO_ENABLED=1 GOOS=windows GOARCH=amd64 "CC=${TFAR_CGO_CC}"
        "${TFAR_GO_EXECUTABLE}" build -trimpath -buildvcs=false -buildmode=c-shared
        "-ldflags=-s -w -buildid=" -o "${TBDSPEAK_BRIDGE_DLL}" .
    WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}/bridge"
    COMMENT "Building tbdspeak_bridge_x64.dll"
    VERBATIM
)
