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
    // Append target for split tokens: anything that accepts a string_view (vector, small_vector, ...)
    template <typename T>
    concept TokenSink = requires(T& sink, std::string_view token) {
        sink.emplace_back(token);
    };

    //N delimiters yield N+1 tokens; a trailing delimiter yields a final empty
    //token; empty input yields one empty token. The views point into s: s must outlive
    //the result.
    [[nodiscard]] std::vector<std::string_view> split(std::string_view s, char delim);
    // Appends to out without clearing it first; same token rules as above.
    template <TokenSink Sink>
    void split(std::string_view s, char delim, Sink& out) {
        std::string_view::size_type lastPos = 0;
        const auto length = s.length();

        while (lastPos <= length) {
            auto pos = s.find_first_of(delim, lastPos);
            if (pos == std::string_view::npos) {
                pos = length;
            }

            out.emplace_back(s.data() + lastPos, pos - lastPos);

            lastPos = pos + 1;
        }
    }
    // Appends at most maxTokens (must be >= 1) tokens; whatever follows the maxTokens-th
    // token is dropped.
    template <TokenSink Sink>
    void split(std::string_view s, char delim, Sink& out, std::size_t maxTokens) {
        if (maxTokens == 0) return;

        std::string_view::size_type lastPos = 0;
        const auto length = s.length();

        while (lastPos <= length) {
            auto pos = s.find_first_of(delim, lastPos);
            if (pos == std::string_view::npos) {
                pos = length;
            }

            out.emplace_back(s.data() + lastPos, pos - lastPos);
            if (--maxTokens == 0) return;

            lastPos = pos + 1;
        }
    }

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