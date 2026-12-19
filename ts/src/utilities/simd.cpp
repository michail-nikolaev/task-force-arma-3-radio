#include "utilities/simd.hpp"
#include "containers/SampleBuffer.hpp" //CAN_USE_SSE_ON
#include <Windows.h>

void shortFloatMultEx(short * data, size_t elementCount, __m128 multPack) {//#TODO use in gain and ILD for ILD multPack is {left,right,left,right}

    /*
    Thanks GCC!
    https://godbolt.org/#g:!((g:!((g:!((h:codeEditor,i:(j:1,source:'%23include+%3Calgorithm%3E%0Ashort+square(int+num)+%7B%0A++++short+samples%5B4096%5D%3B%0A%0A++++for+(size_t+i+%3D+0%3B+i+%3C+4096%3B+i%2B%2B)+samples%5Bi%5D+%3D+static_cast%3Cshort%3E(samples%5Bi%5D+*+0.999f)%3B%0A+++//std::transform(samples,+samples%2B4096,+samples,+%5B%5D(auto+samp)+%7Breturn+samp+*+0.999f%3B+%7D)%3B%0A++++return+samples%5B777%5D%3B%0A%7D'),l:'5',n:'0',o:'C%2B%2B+source+%231',t:'0')),k:50,l:'4',n:'0',o:'',s:0,t:'0')),k:50,l:'4',n:'0',o:'x86-64+gcc+7+(snapshot)+(Editor+%231,+Compiler+%231)',t:'0')),l:'2',n:'0',o:'',s:0,t:'0')),version:4
    */

#ifdef _DEBUG
    if (!(CAN_USE_SSE_ON(data)) || elementCount % 8) __debugbreak();
#endif

    for (size_t i = 0; i < elementCount; i += 8) {
        __m128i xmm0;
        __m128i xmm2;
        const __m128i xmm4{ 0 };


        _mm_store_si128(&xmm2, xmm4);
        __m128i xmm1 = _mm_load_si128(reinterpret_cast<__m128i*>(data + i));
        xmm2 = _mm_cmpgt_epi16(xmm2, xmm1);
        _mm_store_si128(&xmm0, xmm1);
        xmm1 = _mm_unpackhi_epi16(xmm1, xmm2);
        xmm0 = _mm_unpacklo_epi16(xmm0, xmm2);
        auto multPack1 = _mm_cvtepi32_ps(xmm1);
        auto multPack2 = _mm_cvtepi32_ps(xmm0);
        multPack1 = _mm_mul_ps(multPack1, multPack);
        multPack2 = _mm_mul_ps(multPack2, multPack);
        xmm1 = _mm_cvttps_epi32(multPack1);
        xmm0 = _mm_cvttps_epi32(multPack2);
        _mm_store_si128(&xmm2, xmm0);
        xmm0 = _mm_unpacklo_epi16(xmm0, xmm1);
        xmm2 = _mm_unpackhi_epi16(xmm2, xmm1);
        _mm_store_si128(&xmm1, xmm0);
        xmm0 = _mm_unpacklo_epi16(xmm0, xmm2);
        xmm1 = _mm_unpackhi_epi16(xmm2, xmm1);
        xmm0 = _mm_unpacklo_epi16(xmm0, xmm1);
        _mm_store_si128(reinterpret_cast<__m128i*>(data + i), xmm0);
    }
}