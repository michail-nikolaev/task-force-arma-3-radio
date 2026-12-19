#pragma once
#include "core/common.hpp"
#include "audio/audioConstants.hpp" //MAX_CHANNELS
#include <map>
#include "audio/RadioEffect.hpp"
#include "containers/SampleBuffer.hpp"
#include "audio/Clunk.hpp"
#include "simpleSource/SimpleComp.h"
#include <memory>
#include "profiling/locks.hpp"

class clientDataEffects {
public:
    clientDataEffects();
    ~clientDataEffects();

    Dsp::SimpleFilter<Dsp::Butterworth::BandPass<2>, MAX_CHANNELS>* getSpeakerPhone(const std::string& key);
    Dsp::SimpleFilter<Dsp::Butterworth::BandPass<1>, MAX_CHANNELS>* getSpeakerFilter(const std::string& key);
    void removeSpeakerFilter(const std::string& key);
    PersonalRadioEffect* getSwRadioEffect(const std::string& key);
    LongRangeRadioEffect* getLrRadioEffect(const std::string& key);
    AirborneRadioEffect* getAirborneRadioEffect(const std::string& key);
    UnderWaterRadioEffect* getUnderwaterRadioEffect(const std::string& key);
    Clunk* getClunk(const std::string& key);
    void removeClunk(const std::string& key);
    Dsp::SimpleFilter<Dsp::Butterworth::LowPass<4>, MAX_CHANNELS>* getFilterCantSpeak(const std::string& key);
    void removeFilterCantSpeak(const std::string& key);
    Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>* getFilterVehicle(const std::string& key, float vehicleVolumeLoss);
    void removeFilterVehicle(const std::string& key, float vehicleVolumeLoss);

    std::map<uint8_t, std::unique_ptr<Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>>> filtersObjectInterception;

    Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>* getFilterObjectInterception(uint8_t objectCount);

    chunkware_simple::SimpleComp compressor;
    void resetRadioEffect();
    void resetVoices();
private:
    ReadWriteLock m_lock{"clientDataEffects"};

    //Filters and Effects
    template<typename T>
    using effectMap = std::map<std::string, std::unique_ptr<T>, std::less<>>;

    effectMap<PersonalRadioEffect> swEffects;
    effectMap<LongRangeRadioEffect> lrEffects;
    effectMap<AirborneRadioEffect> airborneEffects;
    effectMap<UnderWaterRadioEffect> ddEffects;
    effectMap<Clunk> clunks;

    effectMap<Dsp::SimpleFilter<Dsp::Butterworth::LowPass<4>, MAX_CHANNELS>> filtersCantSpeak;
    effectMap<Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>> filtersVehicle;
    effectMap<Dsp::SimpleFilter<Dsp::Butterworth::BandPass<1>, MAX_CHANNELS>> filtersSpeakers;
    effectMap<Dsp::SimpleFilter<Dsp::Butterworth::BandPass<2>, MAX_CHANNELS>> filtersPhone;
};
