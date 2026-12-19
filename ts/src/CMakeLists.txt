cmake_minimum_required(VERSION 3.20)

if(CMAKE_CURRENT_SOURCE_DIR STREQUAL CMAKE_SOURCE_DIR)
    project(task_force_radio_plugin LANGUAGES C CXX)
endif()

if(NOT WIN32)
    message(FATAL_ERROR "Windows only")
endif()

enable_language(RC)
enable_language(ASM_MASM)

# static CRT like the vcxproj
set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")

# cmake < 4.5 can't map CXX_STANDARD 26 to an MSVC flag, so pass /std:c++latest manually
if(DEFINED CMAKE_CXX26_STANDARD_COMPILE_OPTION)
    set(TFAR_TS_CXX26_REQUIRED ON)
else()
    set(TFAR_TS_CXX26_REQUIRED OFF)
    set(TFAR_TS_EXPLICIT_CXX26 ON)
endif()

# the import std gate UUID has to be set before project(), that happens in the root CMakeLists
if(TFAR_CPP_MODULES)
    if(NOT CMAKE_GENERATOR MATCHES "Ninja")
        message(FATAL_ERROR "TFAR_CPP_MODULES=ON needs a Ninja generator (got ${CMAKE_GENERATOR})")
    endif()
    if(NOT DEFINED CMAKE_EXPERIMENTAL_CXX_IMPORT_STD)
        message(FATAL_ERROR "import std gate not set - configure from the repo root")
    endif()
endif()

if(CMAKE_SIZEOF_VOID_P EQUAL 8)
    set(TFAR_TS_ARCH "win64")
    set(TFAR_TS_LIB_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../lib/x64")
    set(TFAR_TS_IS_X64 TRUE)
else()
    set(TFAR_TS_ARCH "win32")
    set(TFAR_TS_LIB_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../lib/x86")
    set(TFAR_TS_IS_X64 FALSE)
endif()

set(TFAR_TS_VENDOR_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../include")

file(GLOB_RECURSE TFAR_TS_SOURCES "${CMAKE_CURRENT_SOURCE_DIR}/*.cpp")
# exclude build output and IDE metadata directories from the recursive glob
list(FILTER TFAR_TS_SOURCES EXCLUDE REGEX "/(build|Debug|Release|\\.vs)/")
file(GLOB TFAR_TS_VENDOR_SOURCES
    "${TFAR_TS_VENDOR_DIR}/clunk/*.c"
    "${TFAR_TS_VENDOR_DIR}/clunk/*.cpp"
    "${TFAR_TS_VENDOR_DIR}/dspfilters/source/*.cpp"
    "${TFAR_TS_VENDOR_DIR}/glad/src/*.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/*.c"
    "${TFAR_TS_VENDOR_DIR}/simpleSource/*.cpp"
    "${TFAR_TS_VENDOR_DIR}/sqlite3/*.c"
)
list(REMOVE_ITEM TFAR_TS_SOURCES
    "${CMAKE_CURRENT_SOURCE_DIR}/server_radio_data.cpp"
    "${CMAKE_CURRENT_SOURCE_DIR}/test/debugExecutable.cpp"
)
# the linux/macos glfw backends don't belong in a windows build
list(REMOVE_ITEM TFAR_TS_VENDOR_SOURCES
    "${TFAR_TS_VENDOR_DIR}/glfw/src/cocoa_time.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/glx_context.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/linux_joystick.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/posix_module.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/posix_thread.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/posix_time.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/wl_init.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/wl_monitor.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/wl_window.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/x11_init.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/x11_monitor.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/x11_window.c"
    "${TFAR_TS_VENDOR_DIR}/glfw/src/xkb_unicode.c"
)
list(APPEND TFAR_TS_SOURCES ${TFAR_TS_VENDOR_SOURCES})

add_library(task_force_radio_plugin SHARED
    ${TFAR_TS_SOURCES}
    apicompat.asm
    Resource.rc
)

# test app, not part of the default build
add_executable(task_force_radio_plugin_test EXCLUDE_FROM_ALL
    ${TFAR_TS_SOURCES}
    test/debugExecutable.cpp
)

foreach(tgt task_force_radio_plugin task_force_radio_plugin_test)
    target_include_directories(${tgt} PRIVATE
        "${CMAKE_CURRENT_SOURCE_DIR}"
        "${TFAR_TS_VENDOR_DIR}"
        "${TFAR_TS_VENDOR_DIR}/freetype/include"
        "${TFAR_TS_VENDOR_DIR}/tracy/public"
        "${TFAR_TS_VENDOR_DIR}/tracy/public/tracy"
    )

    # same defines as the vcxproj
    target_compile_definitions(${tgt} PRIVATE
        _GLFW_WIN32
        NOMINMAX
        _CRT_SECURE_NO_WARNINGS
        _WINDOWS
        _USRDLL
        task_force_radio_EXPORTS
        WINDOWS
        WIN32
        UNICODE
        _UNICODE
        CLUNK_USES_SSE
        "CLUNKAPI="
    )
    if(TFAR_TS_IS_X64)
        target_compile_definitions(${tgt} PRIVATE X64BUILD)
    endif()

    # /MP is cl-only, MASM chokes on it (A4018)
    target_compile_options(${tgt} PRIVATE $<$<COMPILE_LANGUAGE:CXX>:/MP>)

    if(TFAR_TS_EXPLICIT_CXX26 AND NOT TFAR_CPP_MODULES)
        # modules inject /std:c++latest themselves
        target_compile_options(${tgt} PRIVATE $<$<COMPILE_LANGUAGE:CXX>:/std:c++latest>)
    endif()

    # freetype/X3DAudio libs come in via #pragma comment(lib)
    target_link_libraries(${tgt} PRIVATE wininet)
    target_link_directories(${tgt} PRIVATE "${TFAR_TS_LIB_DIR}")

    set_target_properties(${tgt} PROPERTIES
        CXX_STANDARD 26
        CXX_STANDARD_REQUIRED ${TFAR_TS_CXX26_REQUIRED}
        INTERPROCEDURAL_OPTIMIZATION_RELEASE TRUE  # vcxproj: WholeProgramOptimization
    )

    if(TFAR_CPP_MODULES)
        # 23 because cmake <4.5 rejects 26 with modules; /std:c++latest gets injected anyway
        set_target_properties(${tgt} PROPERTIES
            CXX_STANDARD 23
            CXX_STANDARD_REQUIRED ON
            CXX_MODULE_STD ON
            CXX_SCAN_FOR_MODULES ON
        )
    endif()
endforeach()

if(TFAR_TS_IS_X64)
    set_source_files_properties(apicompat.asm PROPERTIES COMPILE_DEFINITIONS "_X64")
endif()

set_target_properties(task_force_radio_plugin PROPERTIES
    OUTPUT_NAME "TFAR_${TFAR_TS_ARCH}"
)
set_target_properties(task_force_radio_plugin_test PROPERTIES
    OUTPUT_NAME "task_force_radio_${TFAR_TS_ARCH}test"
)