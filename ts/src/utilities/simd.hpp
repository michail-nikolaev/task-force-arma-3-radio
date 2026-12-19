#pragma once
// SSE2 multiply of 8 consecutive short samples by a packed float gain
#include <cstddef>
#include <emmintrin.h>

void shortFloatMultEx(short* data, std::size_t elementCount, __m128 multPack);