cmake_minimum_required(VERSION 3.20)

option(TFAR_CPP_MODULES "import std prep (needs Ninja)" OFF)
mark_as_advanced(TFAR_CPP_MODULES)
if(TFAR_CPP_MODULES)
    if(CMAKE_VERSION VERSION_GREATER_EQUAL 4.4)
        set(CMAKE_EXPERIMENTAL_CXX_IMPORT_STD "f35a9ac6-8463-4d38-8eec-5d6008153e7d")
    elseif(CMAKE_VERSION VERSION_GREATER_EQUAL 4.3)
        set(CMAKE_EXPERIMENTAL_CXX_IMPORT_STD "451f2fe2-a8a2-47c3-bc32-94786d8fc91b")
    elseif(CMAKE_VERSION VERSION_GREATER_EQUAL 4.0)
        set(CMAKE_EXPERIMENTAL_CXX_IMPORT_STD "d0edc3af-4c50-42ea-a356-e2862fe7a444")
    elseif(CMAKE_VERSION VERSION_GREATER_EQUAL 3.30)
        set(CMAKE_EXPERIMENTAL_CXX_IMPORT_STD "0e5b6991-d74f-4b3d-a41c-cf096e0b2508")
    else()
        message(FATAL_ERROR "TFAR_CPP_MODULES=ON needs CMake >= 3.30")
    endif()
endif()

project(task_force_radio_cpp LANGUAGES C CXX)

option(TFAR_BUILD_TS_PLUGIN "build the TS3 plugin" ON)
option(TFAR_BUILD_EXTENSION "build the Arma extension" ON)
option(TFAR_BUILD_TBDSPEAK "build the Arma extension for TBDSpeak (needs Go and MinGW-w64, skipped without)" ON)

if(NOT TFAR_BUILD_TS_PLUGIN AND NOT TFAR_BUILD_EXTENSION AND NOT TFAR_BUILD_TBDSPEAK)
    message(FATAL_ERROR "nothing to build, TS plugin and both extensions are off")
endif()

if(TFAR_BUILD_TS_PLUGIN)
    add_subdirectory(ts/src)
endif()

if(TFAR_BUILD_EXTENSION)
    add_subdirectory(extensions/task_force_radio_pipe)
endif()

if(TFAR_BUILD_TBDSPEAK)
    add_subdirectory(extensions/tbdspeak)
endif()