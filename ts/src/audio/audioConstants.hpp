#pragma once
// Audio tuning constants of the receive chain
#define MAX_CHANNELS 2 //everything is compressed down to stereo; more channels would only cost memory and CPU

#define CANT_SPEAK_GAIN 14
#define SPEAKER_GAIN 4
#define CANT_SPEAK_DISTANCE 5

#define UNDERWATER_LEVEL (-1.1f)

#define DD_MIN_DISTANCE 70
#define DD_MAX_DISTANCE 300