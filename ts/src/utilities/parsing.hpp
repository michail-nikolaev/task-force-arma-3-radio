#pragma once
// Text parsing: delimiter splitting, Arma number formats, frequency lists, vehicle descriptors
#include "core/common.hpp" //stereoMode, FREQ_SETTINGS
#include <algorithm>
#include <cstdint>
#include <iterator>
#include <map>
#include <string>
#include <string_view>
#include <vector>

struct vehicleDescriptor {
    std::string vehicleName;
    float vehicleIsolation{0.f};
    enum class vehiclePosition {
        driver,
        commander,
        gunner,
        cargo
    } /*slot*/;
    int16_t intercomSlot{ -1 };//If this is -1 then vehicle doesn't have intercom
    static vehiclePosition stringToVehiclePosition(const std::string& pos) {
        if (pos == "driver") return vehiclePosition::driver;
        if (pos == "commander") return vehiclePosition::commander;
        if (pos == "gunner") return vehiclePosition::gunner;
        return vehiclePosition::cargo;
    }
};

namespace text {
    // Contract: N delimiters yield N+1 tokens; a trailing delimiter yields a final empty
    // token; empty input yields one empty token. The views point into s: s must outlive
    // the result.
    [[nodiscard]] std::vector<std::string_view> split(std::string_view s, char delim);
    // Appends to out without clearing it first; same token contract as above.
    void split(std::string_view s, char delim, std::vector<std::string_view>& out);
    // Appends at most maxTokens (must be >= 1) tokens; whatever follows the maxTokens-th
    // token is dropped.
    void split(std::string_view s, char delim, std::vector<std::string_view>& out, std::size_t maxTokens);

    [[nodiscard]] float parseArmaNumber(std::string_view armaNumber);
    [[nodiscard]] int parseArmaNumberToInt(std::string_view armaNumber);
    [[nodiscard]] bool startsWith(const std::string& shouldStartWith, const std::string& startIn);
    [[nodiscard]] bool isTrue(std::string_view string);
    [[nodiscard]] std::map<std::string, FREQ_SETTINGS, std::less<>> parseFrequencies(std::string_view string);
    [[nodiscard]] vehicleDescriptor getVehicleDescriptor(std::string_view vehicleID);

    //String of format [0.123,0.123,0.123]
    [[nodiscard]] inline std::vector<float> coordStringToVector(std::string_view coordinateString) {
        std::vector<float> output;
        if (coordinateString.length() > 2) {
            std::vector<std::string_view> coords(4);
            split(coordinateString.substr(1, coordinateString.length() - 2), ',', coords);
            std::transform(coords.begin(), coords.end(), std::back_inserter(output), parseArmaNumber);
        }
        return output;
    }
}