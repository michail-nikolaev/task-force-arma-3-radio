#include "core/clientDataEffects.hpp"
#include "core/task_force_radio.hpp"

extern float debugDisplayThing;
extern float debugDisplayThing2;

clientDataEffects::clientDataEffects() {

    compressor.setSampleRate(48000);
    compressor.setThresh(80);
    compressor.setRelease(300);
    compressor.setAttack(1);
    compressor.setRatio(0.1);
    compressor.initRuntime();

    resetRadioEffect();
}

clientDataEffects::~clientDataEffects() = default;

Dsp::SimpleFilter<Dsp::Butterworth::BandPass<2>, MAX_CHANNELS>* clientDataEffects::getSpeakerPhone(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!filtersPhone.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersPhone[key] = std::make_unique<Dsp::SimpleFilter<Dsp::Butterworth::BandPass<2>, MAX_CHANNELS>>();
        filtersPhone[key]->setup(2, 48000, 1850, 1550);
    }
    return filtersPhone[key].get();
}

Dsp::SimpleFilter<Dsp::Butterworth::BandPass<1>, MAX_CHANNELS>* clientDataEffects::getSpeakerFilter(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!filtersSpeakers.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersSpeakers[key] = std::make_unique<Dsp::SimpleFilter<Dsp::Butterworth::BandPass<1>, MAX_CHANNELS>>();
        filtersSpeakers[key]->setup(1, 48000, 2000, 1000);
    }
    return filtersSpeakers[key].get();
}

void clientDataEffects::removeSpeakerFilter(const std::string& key) {
    LockGuard_exclusive lock_shared(m_lock);
    filtersSpeakers.erase(key);
}

PersonalRadioEffect* clientDataEffects::getSwRadioEffect(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!swEffects.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        swEffects[key] = std::make_unique<PersonalRadioEffect>();
    }
    return swEffects[key].get();
}

LongRangeRadioEffect* clientDataEffects::getLrRadioEffect(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!lrEffects.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        lrEffects[key] = std::make_unique<LongRangeRadioEffect>();
    }
    return lrEffects[key].get();
}

AirborneRadioEffect* clientDataEffects::getAirborneRadioEffect(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!airborneEffects.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        airborneEffects[key] = std::make_unique<AirborneRadioEffect>();
    }
    return airborneEffects[key].get();
}

UnderWaterRadioEffect* clientDataEffects::getUnderwaterRadioEffect(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!ddEffects.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        ddEffects[key] = std::make_unique<UnderWaterRadioEffect>();
    }
    return ddEffects[key].get();
}

Clunk* clientDataEffects::getClunk(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!clunks.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        clunks[key] = std::make_unique<Clunk>();
    }
    return clunks[key].get();
}

void clientDataEffects::removeClunk(const std::string& key) {
    LockGuard_exclusive lock(m_lock);
    clunks.erase(key);
}

Dsp::SimpleFilter<Dsp::Butterworth::LowPass<4>, MAX_CHANNELS>* clientDataEffects::getFilterCantSpeak(const std::string& key) {
    LockGuard_shared lock_shared(m_lock);
    if (!filtersCantSpeak.count(key)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersCantSpeak[key] = std::make_unique<Dsp::SimpleFilter<Dsp::Butterworth::LowPass<4>, MAX_CHANNELS>>();
        filtersCantSpeak[key]->setup(4, 48000, 100);
    }
    return filtersCantSpeak[key].get();
}

void clientDataEffects::removeFilterCantSpeak(const std::string& key) {
    LockGuard_exclusive lock(m_lock);
    filtersCantSpeak.erase(key);
}

Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>* clientDataEffects::getFilterVehicle(const std::string& key, float vehicleVolumeLoss) {
    const auto byKey = key + std::to_string(vehicleVolumeLoss);
    LockGuard_shared lock_shared(m_lock);
    if (!filtersVehicle.count(byKey)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersVehicle[byKey] = std::make_unique<Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>>();
        filtersVehicle[byKey]->setup(2, 48000, 20000 * (1.0 - vehicleVolumeLoss) / 4.0);
    }
    return filtersVehicle[byKey].get();
}

void clientDataEffects::removeFilterVehicle(const std::string& key, float vehicleVolumeLoss) {
    const auto byKey = key + std::to_string(vehicleVolumeLoss); //Key composition must match getFilterVehicle or this erase never matches
    LockGuard_exclusive lock(m_lock);
    filtersVehicle.erase(byKey);
}

Dsp::SimpleFilter<Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>*
 clientDataEffects::getFilterObjectInterception(uint8_t objectCount) {
    objectCount = std::min(objectCount, static_cast<uint8_t>(5));
    static float lastStrength = 400;
    if (auto newStrength = TFAR::config.get<float>(Setting::objectInterceptionStrength); newStrength != lastStrength) {
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersObjectInterception.clear();
        lastStrength = newStrength;
    }

    debugDisplayThing = 2000 - (objectCount * lastStrength);
    debugDisplayThing2 = objectCount;
    LockGuard_shared lock_shared(m_lock);
    if (!filtersObjectInterception.count(objectCount)) {
        lock_shared.unlock();
        LockGuard_exclusive lock_exclusive(m_lock);
        filtersObjectInterception[objectCount] = std::make_unique<Dsp::SimpleFilter<
            Dsp::Butterworth::LowPass<2>, MAX_CHANNELS>>();

        filtersObjectInterception[objectCount]->setup(2, 48000, 2000 - (objectCount * lastStrength));
        //#TODO not happy with that..
    }
    return filtersObjectInterception[objectCount].get();
}

void clientDataEffects::resetRadioEffect() {
    LockGuard_exclusive lock(m_lock);
    swEffects.clear();
    lrEffects.clear();
    ddEffects.clear();
    filtersSpeakers.clear();
    filtersPhone.clear();
}

void clientDataEffects::resetVoices() {
    LockGuard_exclusive lock(m_lock);
    //clunks.clear();
    filtersCantSpeak.clear();
    filtersVehicle.clear();
}
