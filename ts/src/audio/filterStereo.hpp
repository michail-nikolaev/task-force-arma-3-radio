#pragma once
// Run a stateful filter over the samples, scale by gain, clamp and write back
#include "audio/audioConstants.hpp"
#include "containers/SampleBuffer.hpp"
#include <array>
#include <climits>
#include <cstddef>
#include <vector>

//A dspfilters-style stereo processor: process<float>(sampleCount, per-channel float buffers)
template <typename T>
concept StereoFilter = requires(T& filter, int sampleCount, std::array<std::vector<float>, MAX_CHANNELS> samples) {
    filter.template process<float>(sampleCount, samples);
};

template <StereoFilter T>
void processFilterStereo(SampleBuffer& samples, float gain, T* filter, bool copyBack = true) {
    static thread_local size_t allocatedFloatsSample = 0;
    static thread_local std::array<std::vector<float>, MAX_CHANNELS> floatsSample;
    if (allocatedFloatsSample != floatsSample[0].size())
        allocatedFloatsSample = 0; //It happened that allocatedFloatsSample==960 and floatsSample[0] was of size 0...

    auto sampleCount = samples.getSampleCount();
    auto channels = samples.getChannels();


    if (allocatedFloatsSample < sampleCount)  //Not enough buffer, create new one
    {
        for (int j = 0; j < MAX_CHANNELS; j++) {
            floatsSample[j].resize(sampleCount);
        }
        allocatedFloatsSample = sampleCount;
    }

    //Split channels into separate arrays
    for (size_t i = 0; i < sampleCount * channels; i += channels) {
        for (int j = 0; j < channels; j++) {
            floatsSample[j][i / channels] = static_cast<float>(samples[i + j]) / static_cast<float>(SHRT_MAX);
        }
    }

    filter->template process<float>(static_cast<int>(sampleCount), floatsSample);

    if (!copyBack) return;
    // put mixed output to stream
    for (size_t i = 0; i < sampleCount * channels; i += channels) {
        for (auto j = 0; j < channels; j++) {
            const auto sample = floatsSample[j][i / channels] * gain;
            short newValue;
            if (sample > 1.0) newValue = SHRT_MAX;
            else if (sample < -1.0) newValue = SHRT_MIN;
            else newValue = static_cast<short>(sample * (SHRT_MAX - 1));
            samples[i + j] = newValue;
        }
    }
}