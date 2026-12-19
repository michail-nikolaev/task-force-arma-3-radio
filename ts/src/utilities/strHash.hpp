#pragma once
// Compile-time FNV-1a string hashing for the command dispatch switch
#include <cstddef>
#include <cstdint>
#include <string_view>
#include <type_traits>

constexpr int const_strlen(const char* str) {
    if (str == nullptr)
        return -1;
    uint32_t length = 0;
    while (str[length] != 0) ++length;
    return length;
}

static_assert(const_strlen("hello") == 5, "const_strlen no workerino");

//from MSVC std library just in constexpr
constexpr size_t _Hash_bytes(const char *_First, size_t _Count) noexcept {// FNV-1a hash function for bytes in [_First, _First + _Count)
#if defined(_WIN64)
    static_assert(sizeof(size_t) == 8, "This code is for 64-bit size_t.");
    const size_t _FNV_offset_basis = 14695981039346656037ULL;
    const size_t _FNV_prime = 1099511628211ULL;

#else /* defined(_WIN64) */
    static_assert(sizeof(size_t) == 4, "This code is for 32-bit size_t.");
    const size_t _FNV_offset_basis = 2166136261U;
    const size_t _FNV_prime = 16777619U;
#endif /* defined(_WIN64) */

    size_t _Val = _FNV_offset_basis;
    for (size_t _Next = 0; _Next < _Count; ++_Next) {// fold in another byte
    #pragma warning( disable : 4307 )
        _Val ^= static_cast<size_t>(_First[_Next]);
        _Val *= _FNV_prime;
    }
    return (_Val);
    }

using strHashType = size_t;

constexpr strHashType const_strhash(const char* str) {
    return _Hash_bytes(str, const_strlen(str));
}
constexpr strHashType const_strhash(const char* str, size_t length) {
    return _Hash_bytes(str, length);
}
constexpr strHashType const_strhash(std::string_view str) {
    return _Hash_bytes(str.data(), str.length());
}

#ifdef X64BUILD
static_assert(const_strhash("SETCFG") == 0x9ca67405fc197a4f, "const_strhash no workerino");
#else
static_assert(const_strhash("SETCFG") == 0xb3f7090f, "const_strhash no workerino");
#endif

#define FORCE_COMPILETIME(e) (std::integral_constant<decltype(e), e>::value)