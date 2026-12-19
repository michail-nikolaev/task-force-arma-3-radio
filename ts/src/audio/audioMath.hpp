#pragma once
// Volume shaping of the receive chain: speaker volume curves and distance attenuation
#include "audio/audioConstants.hpp"
#include <cmath>
#include <algorithm>

float volumeMultiplifier(float volumeValue);

inline float volumeAttenuation(float distance, bool shouldPlayerHear, float maxAudible, float multiplifer = 1.0f) {
    if (distance <= 1.0) return 1.0;
    const auto maxDistance = shouldPlayerHear ? maxAudible * multiplifer : CANT_SPEAK_DISTANCE;

    //linear:
        //float gain = 1.0f - (distance / maxDistance);

   //logarithmic
        //float gain = 0.5f *logf(distance / maxDistance);

   //inverse:
        //float gain = 0.02f / (distance / maxDistance);

   //Reverse Logarithmic
        //float gain = 1.0f + 0.5f *logf(1.0f - (distance / maxDistance));

   //Unreal Engine NaturalSound https://docs.unrealengine.com/latest/INT/Engine/Audio/DistanceModelAttenuation/index.html
    const auto gain = powf(10.0f, ((distance / (maxDistance * 2)) * -60.0f) / 20.0f);//originally powf(10.0f, ((distance / (maxDistance*2)) * -60.0f) / 20.0f);  but that would half maxDist

    //Old thingy
    //float gain = powf(distFromRadio, -0.3f) * (std::max(0.f, (maxDistance - distFromRadio)) / maxDistance);

    if (gain < 0.001f) return 0.0f;
    return std::min(1.0f, gain);//Don't go over 100%
}
inline float volumeAttenuation(float distance, bool shouldPlayerHear, int maxAudible, float multiplifer = 1.0f) {
    return volumeAttenuation(distance, shouldPlayerHear, static_cast<float>(maxAudible), multiplifer);
}

float distanceForDiverRadio();