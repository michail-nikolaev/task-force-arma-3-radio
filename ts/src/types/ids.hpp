#pragma once
// Typed TeamSpeak identifiers and the Arma net id (creator:object)
#include "public_definitions.h" //anyID
#include <charconv>
#include <cstdint>
#include <cstring>
#include <string_view>

namespace dataType {
    template <typename Type>
    class TeamspeakID {
    public:
        constexpr TeamspeakID() : m_id(-1) {}
        constexpr TeamspeakID(Type id) : m_id(id) {}
        constexpr TeamspeakID(int id) : m_id(id) {}
        constexpr Type baseType() const { return m_id; }//Making this operator Type() will break operator bool in if statements... C++ Magic
        constexpr bool isValid() const noexcept { return m_id != static_cast<Type>(-1) && m_id > 0; }
        constexpr explicit operator bool() const noexcept { return isValid(); }
        constexpr bool operator!() const noexcept { return !isValid(); }
        constexpr bool operator== (const TeamspeakID& other) const noexcept { return m_id == other.m_id; }
        constexpr bool operator== (const int& other) const noexcept { return m_id == static_cast<Type>(other); }
        constexpr bool operator== (const Type& other) const noexcept { return m_id == other; }
        constexpr bool operator!= (const TeamspeakID& other) const noexcept { return m_id != other.m_id; }
        constexpr bool operator< (const TeamspeakID& other) const noexcept { return m_id < other.m_id; }
    private:
        Type m_id;
    };

    using TSClientID = TeamspeakID<anyID>;
    using TSChannelID = TeamspeakID<uint64_t>;
    using TSServerID = TeamspeakID<uint64_t>;

    static_assert(!TSClientID(-1).isValid(), "Empty TSClientID detection failed");

    class NetID {
    public:
        NetID(std::string_view netIDStr) {
            const auto colonPos = netIDStr.find(':');
            if (colonPos == std::string_view::npos) return;
            std::from_chars(netIDStr.data(), netIDStr.data() + colonPos, creator);
            std::from_chars(netIDStr.data() + colonPos + 1, netIDStr.data() + netIDStr.size(), objID);
        }
        bool operator<(const NetID &other) const {
            return creator < other.creator || objID < other.objID;
        }
        bool operator ==(const NetID &other) const {
            return other.creator == creator && other.objID == objID;
        }
        bool operator !=(const NetID &other) const {
            return creator != other.creator || objID != other.objID;
        }
        bool isNull() const { return objID == 0; }
        int getCreator() const { return creator; }
        int getObjID() const { return objID; }
    private:
        int creator{ 0 };
        int objID{ 0 };
    };
}

namespace std {
    template <typename Type>
    struct hash<dataType::TeamspeakID<Type>> {
        size_t operator()(const dataType::TeamspeakID<Type>& id) const noexcept { return id.baseType(); }
    };
}