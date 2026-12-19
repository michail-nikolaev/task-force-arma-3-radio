#pragma once
// Interaural level difference: stereo gain pairs from geometry.
// The two-argument form is a cheap cosine approximation; the full form runs X3DAudio.
#include "containers/SampleBuffer.hpp"
#include "types/vector.hpp"
#include "types/angles.hpp"

void applyILD(SampleBuffer& samples, dataType::Direction3D direction, dataType::AngleRadians viewAngle);
void applyILD(SampleBuffer& samples, dataType::Position3D myPosition, dataType::Direction3D myViewDirection, dataType::Position3D emitterPosition, dataType::Direction3D emitterViewDirection, bool shouldPlayerHear, int emitterVoiceVolume);