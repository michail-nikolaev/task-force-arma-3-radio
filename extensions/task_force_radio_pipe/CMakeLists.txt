cmake_minimum_required(VERSION 3.20)

if(CMAKE_CURRENT_SOURCE_DIR STREQUAL CMAKE_SOURCE_DIR)
    project(task_force_radio_pipe LANGUAGES CXX)
endif()

if(NOT WIN32)
    message(FATAL_ERROR "Windows only")
endif()

# CMP0091 NEW so the static CRT also works as a subdirectory
if(POLICY CMP0091)
    cmake_policy(SET CMP0091 NEW)
endif()

# cmake < 4.5 can't map CXX_STANDARD 26 to an MSVC flag, so pass /std:c++latest manually
if(DEFINED CMAKE_CXX26_STANDARD_COMPILE_OPTION)
    set(TF_PIPE_CXX_STANDARD_REQUIRED ON)
else()
    set(TF_PIPE_CXX_STANDARD_REQUIRED OFF)
    set(TF_PIPE_EXPLICIT_CXX26_FLAG ON)
endif()

set(TF_PIPE_SOURCES
    dllmain.cpp
    NamedPipeTransfer.cpp
    SharedMemoryTransfer.cpp
    stdafx.cpp
    task_force_radio_pipe.cpp
)
set(TF_PIPE_HEADERS
    NamedPipeTransfer.h
    SharedMemoryTransfer.h
    stdafx.h
    targetver.h
)

# x64 gets a _x64 suffix, that's what 64-bit Arma loads
add_library(task_force_radio_pipe SHARED ${TF_PIPE_SOURCES} ${TF_PIPE_HEADERS})

set_target_properties(task_force_radio_pipe PROPERTIES
    OUTPUT_NAME "task_force_radio_pipe$<$<STREQUAL:${CMAKE_SIZEOF_VOID_P},8>:_x64>"
    MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>"
    CXX_STANDARD 26
    CXX_STANDARD_REQUIRED ${TF_PIPE_CXX_STANDARD_REQUIRED}
)

target_compile_definitions(task_force_radio_pipe PRIVATE
    _WINDOWS
    _USRDLL
    TASK_FORCE_RADIO_PIPE_EXPORTS
    UNICODE
    _UNICODE
)

# test exe, same sources, not in the default build
add_executable(task_force_radio_pipe_test EXCLUDE_FROM_ALL
    ${TF_PIPE_SOURCES} ${TF_PIPE_HEADERS}
)

set_target_properties(task_force_radio_pipe_test PROPERTIES
    OUTPUT_NAME "task_force_radio_pipe_test"
    MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>"
    CXX_STANDARD 26
    CXX_STANDARD_REQUIRED ${TF_PIPE_CXX_STANDARD_REQUIRED}
)

target_compile_definitions(task_force_radio_pipe_test PRIVATE
    _WINDOWS
    _USRDLL
    TASK_FORCE_RADIO_PIPE_EXPORTS
    UNICODE
    _UNICODE
)

if(MSVC)
    target_compile_options(task_force_radio_pipe PRIVATE /MP)
    target_compile_options(task_force_radio_pipe_test PRIVATE /MP)
    if(TF_PIPE_EXPLICIT_CXX26_FLAG)
        target_compile_options(task_force_radio_pipe PRIVATE $<$<COMPILE_LANGUAGE:CXX>:/std:c++latest>)
        target_compile_options(task_force_radio_pipe_test PRIVATE $<$<COMPILE_LANGUAGE:CXX>:/std:c++latest>)
    endif()
endif()