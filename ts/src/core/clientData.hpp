#pragma once
#include "core/common.hpp"
#include "utilities/parsing.hpp"
#include "audio/audioMath.hpp"
#include "types/vector.hpp"
#include "containers/SampleBuffer.hpp"
#include <memory> //shared_ptr
#include "profiling/locks.hpp"
#include "core/antennaManager.hpp"
#include <set>

class clientDataEffects;

enum class sendingRadioType {   //Receiving FROM senders Radio.
    LISTEN_TO_SW,
    LISTEN_TO_LR,
    LISTEN_TO_DD,
    LISTEN_TO_NONE
};

enum class receivingRadioType { //Receiving TO our Radio
    LISTED_ON_SW,
    LISTED_ON_LR,
    LISTED_ON_NONE,
    LISTED_ON_GROUND,
    LISTED_ON_INTERCOM
};

struct LISTED_INFO {
    LISTED_INFO(sendingRadioType _over, receivingRadioType _on, int _volume, stereoMode _stereoMode, std::string _radio_id,
        Position3D _pos, float _waveZ, vehicleDescriptor _vehicle, AntennaConnection _antCon = AntennaConnection())
        :over(_over), on(_on), volume(_volume), stereoMode(_stereoMode), radio_id(std::move(_radio_id)),
        pos(std::move(_pos)), waveZ(_waveZ), vehicle(std::move(_vehicle)), antennaConnection(std::move(_antCon)) {}
    LISTED_INFO() = default;
    sendingRadioType over = sendingRadioType::LISTEN_TO_NONE;//What radiotype the Sender is using
    receivingRadioType on = receivingRadioType::LISTED_ON_NONE;//What radiotype we are receiving on
    int volume = 0;
    stereoMode stereoMode = stereoMode::stereo;
    std::string radio_id;
    Position3D pos;
    float waveZ = 0.f;
    vehicleDescriptor vehicle;//Only set for local_radio and is always the players vehicle
    AntennaConnection antennaConnection;
    void operator <<(std::ostream& str) const;
};

inline std::ostream& operator<<(std::ostream &os, const LISTED_INFO& w) {
    w.operator<<(os);
    return os;
}

struct unitPositionPacket {
    std::string nickname;
    Position3D position;
    Direction3D viewDirection;
    bool canSpeak;
    bool canUseSWRadio;
    bool canUseLRRadio;
    bool canUseDDRadio;
    std::string_view vehicleID;
    int terrainInterception;
    float voiceVolume;
    int objectInterception;
    bool isSpectating;
    bool isEnemyToPlayer;



    bool myData{false}; //Has to be last element
};

class clientData { //enable_shared_from_this doesn't work.. don't ask me
public:


    explicit clientData(TSClientID _clientID);
    ~clientData();


    void updatePosition(const unitPositionPacket & packet);



    auto getNickname() const { LockGuard_shared lock(m_lock); return nickname; }
    void setNickname(std::string val) { LockGuard_exclusive lock(m_lock); nickname = std::move(val); }
    Position3D getClientPosition() const;       
    Position3D getClientPositionRaw() const { LockGuard_shared lock(m_lock); return clientPosition; }
    void setClientPosition(const Position3D& val) { LockGuard_exclusive lock(m_lock); clientPosition = val; }
    auto getViewDirection() const { LockGuard_shared lock(m_lock); return viewDirection; }
    void setViewDirection(const Direction3D& val) { LockGuard_exclusive lock(m_lock); viewDirection = val; }
    auto getLastPositionUpdateTime() const { LockGuard_shared lock(m_lock); return lastPositionUpdateTime; }
    void setLastPositionUpdateTime(const std::chrono::system_clock::time_point& val) { LockGuard_exclusive lock(m_lock); lastPositionUpdateTime = val; }
    auto getCurrentTransmittingFrequency() const { LockGuard_shared lock(m_lock); return currentTransmittingFrequency; }
    void setCurrentTransmittingFrequency(std::string_view val) { LockGuard_exclusive lock(m_lock); currentTransmittingFrequency = val; }
    auto getCurrentTransmittingSubtype() const { LockGuard_shared lock(m_lock); return currentTransmittingSubtype; }
    void setCurrentTransmittingSubtype(std::string_view val) { LockGuard_exclusive lock(m_lock); currentTransmittingSubtype = val; }
    //Returns distance respecting TerrainInterception and Coefficients
    float effectiveDistanceTo(std::shared_ptr<clientData>& other) const;
    float effectiveDistanceTo(clientData* other) const;
    bool isAlive();

    operator Position3D() const { return getClientPosition(); } //convenience



    vehicleDescriptor getVehicleDescriptor() const {
        LockGuard_shared lock(m_lock);
        return vehicleId; //text::getVehicleDescriptor(getVehicleId());
    }




    LISTED_INFO isOverLocalRadio(std::shared_ptr<clientData>& myData, bool ignoreSwTangent, bool ignoreLrTangent, AntennaConnection& antennaConnection);
    std::vector<LISTED_INFO> isOverRadio(std::shared_ptr<clientData>& myData, bool ignoreSwTangent, bool ignoreLrTangent);



    void addModificationLog(std::string mod);
    std::vector<std::string> getModificationLog() const;
    void circularLog(const std::string& message);

    void verboseDataLog(std::ostream& str);

    std::vector <std::string> messages;
    uint32_t offset{ 0 };
    uint32_t messageCount{2048};

    //Types that are small enough not to need locks
    bool pluginEnabled = false;
    std::chrono::system_clock::time_point pluginEnabledCheck;
    const TSClientID clientId;
    sendingRadioType currentTransmittingTangentOverType = sendingRadioType::LISTEN_TO_NONE; //Radio type client is currently transmitting on
    int voiceVolume = 0;
    int range = 0;

    bool canSpeak = true;
    bool clientTalkingNow = false;
    int dataFrame = 0;

    bool canUseSWRadio = false;
    bool canUseLRRadio = false;
    bool canUseDDRadio = false;

    int terrainInterception = 0;
    int objectInterception = 0;
    float voiceVolumeMultiplifier = 1.f;
    bool isSpectating{ false };
    bool isEnemyToPlayer{ false };
    uint8_t receivingTransmission = 0; //This unit is currently receiving a transmission. Only works for local player
    std::set<std::string, std::less<>> receivingFrequencies;
    std::unique_ptr<clientDataEffects> effects;
    SampleBuffer OISampleBuffer;
private:
    mutable ReadWriteLock m_lock{"clientData"};

    std::vector<std::string> modificationLog;

    std::string nickname;

    Position3D clientPosition;
    Direction3D viewDirection;
    std::chrono::system_clock::time_point lastPositionUpdateTime;

    std::string currentTransmittingFrequency;//Frequency client is currently transmitting on
    std::string currentTransmittingSubtype;//subtype client is currently transmitting on

    vehicleDescriptor vehicleId;
    Vector3D velocity;

    void setVehicleId(std::string_view val) {
        //"2:390\x100.6\x10gunner"
        if (val == "no") {
            vehicleId.vehicleName = "no";
            vehicleId.vehicleIsolation = 0.f;
            vehicleId.intercomSlot = -1;
            velocity = { 0,0,0 };
            return;
        }
        auto split = text::split(val, '\x10');
        if (split.size() < 3) return; //I don't listen to morons!!
        vehicleId.vehicleName = split[0]; // hear vehicle
        auto& isolation = split[1];
        if (isolation == "turnout")
            vehicleId.vehicleIsolation = 0.f;
        else
            vehicleId.vehicleIsolation = text::parseArmaNumber(split[1]); // hear
        vehicleId.intercomSlot = text::parseArmaNumberToInt(split[2]);//vehicleDescriptor::stringToVehiclePosition(split[2]);
        if (split.size() > 3)
            velocity = Vector3D(split[3]);
        else
            velocity = { 0,0,0 };
    }
};

