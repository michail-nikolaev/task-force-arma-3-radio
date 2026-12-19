#include "utilities/parsing.hpp"
#include <algorithm>
#include <charconv>
#include <cmath>

void text::split(std::string_view s, char delim, std::vector<std::string_view>& out) {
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

void text::split(std::string_view s, char delim, std::vector<std::string_view>& out, std::size_t maxTokens) {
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

[[nodiscard]] std::vector<std::string_view> text::split(std::string_view s, char delim) {
    std::vector<std::string_view> elems;
    split(s, delim, elems);
    return elems;
}

float text::parseArmaNumber(std::string_view armaNumber) {
    float result = 0.f;
    std::from_chars(armaNumber.data(), armaNumber.data() + armaNumber.size(), result);
    return result;
}

int text::parseArmaNumberToInt(std::string_view armaNumber) {
    return static_cast<int>(std::round(parseArmaNumber(armaNumber)));
}

bool text::startsWith(const std::string& shouldStartWith, const std::string& startIn) {
    if (startIn.size() >= shouldStartWith.size()) {
        const auto res = std::mismatch(shouldStartWith.begin(), shouldStartWith.end(), startIn.begin());
        return res.first == shouldStartWith.end();
    }
    return false;
}

bool text::isTrue(std::string_view string) {
    if (string.length() != 4)//small speed optimization
        return string.length() == 1 && string.at(0) == '1';
    return string == "true";
}

std::map<std::string, FREQ_SETTINGS, std::less<>> text::parseFrequencies(std::string_view string) {
    std::map<std::string, FREQ_SETTINGS, std::less<>> result;
    auto sub = string.substr(1, string.length() - 2);
    if (sub.empty()) return result;
    std::vector<std::string_view> v;
    v.reserve(4);
    split(sub, ',', v);
    for (std::string_view xs : v) {
        auto parts = split(xs.substr(1, xs.length() - 2), '|');
        if (parts.size() == 3 || parts.size() == 4) {
            FREQ_SETTINGS settings;
            settings.volume = parseArmaNumberToInt(parts[1]);
            settings.stereoMode = static_cast<stereoMode>(parseArmaNumberToInt(parts[2]));
            if (parts.size() == 4)
                settings.radioClassname = parts[3];
            result.insert_or_assign(std::string(parts[0]),settings);
        }
    }
    return result;
}

vehicleDescriptor text::getVehicleDescriptor(std::string_view vehicleID) {
    vehicleDescriptor result;
    //"2:390\x100.6\x10gunner"
    if (vehicleID == "no") {
        result.vehicleName = "no";
        result.vehicleIsolation = 0.f;
        result.intercomSlot = -1;
        return result;
    }
    auto parts = text::split(vehicleID, '\x10');
    if (parts.size() < 3) return result; //I don't listen to morons!!
    result.vehicleName = parts[0]; // hear vehicle
    if (parts[1] == "turnout")
        result.vehicleIsolation = 0.f;
    else
        result.vehicleIsolation = parseArmaNumber(parts[1]); // hear
    result.intercomSlot = parseArmaNumberToInt(parts[2]);//vehicleDescriptor::stringToVehiclePosition(parts[2]);

    return result;
}