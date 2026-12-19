#include "audio/audioMath.hpp"
#include "core/task_force_radio.hpp" //diver radio range scales with the game's wave level

float volumeMultiplifier(const float volumeValue) {
    const auto normalized = (volumeValue + 1) / 10.0f;
    return pow(normalized, 4);
}

float distanceForDiverRadio() {
    return DD_MIN_DISTANCE + (DD_MAX_DISTANCE - DD_MIN_DISTANCE) * (1.0f - TFAR::getInstance().m_gameData.wavesLevel); //#TODO WTF?! underwater range is influenced by wave intensity?
}