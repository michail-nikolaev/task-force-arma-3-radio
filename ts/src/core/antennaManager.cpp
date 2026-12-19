#include "core/antennaManager.hpp"
#include "core/task_force_radio.hpp"
#include <algorithm>
#include <limits>

AntennaManager::AntennaManager() {
    TFAR::getInstance().doDiagReport.connect([this](std::stringstream& diag) {

#define logParamN(n,x) diag << TS_INDENT << #n << " " << (x) << "\n"
#define logParamT(n,x) diag << TS_INDENT << TS_INDENT << #n << " " << (x) << "\n"

        diag << "AM:\n";
        for (auto& it : antennas) {

            logParamN(oid, it->getID().getObjID());
            logParamT(creator, it->getID().getCreator());
            logParamT(pos, it->getPos().toString());
            logParamT(rng, it->getRange());
            logParamT(sat, it->hasSatelliteUplink());
        }
    });
}

AntennaConnection AntennaManager::findConnection(const Position3D& from, float maxDistanceToAnt, const Position3D& to) {
    LockGuard_shared slock(m_lock);
    //The signal either travels direct between the two radios or via an antenna;
    //among the antennas the sender can reach and that reach the receiver, the lowest-loss one wins
    const float maxDistToAntSquared = maxDistanceToAnt*maxDistanceToAnt;
    std::shared_ptr<Antenna> bestAntenna = nullptr;
    float lowestLoss = std::numeric_limits<float>::max();

    for (const auto& ant : antennas) {
        //#TODO better algo than this linear scan (e.g. spatial index) if antenna counts ever grow
        if (!ant->canBeReachedBy(from, maxDistToAntSquared) || !ant->canReach(to)) continue;
        const auto loss = ant->connectionLoss(from, maxDistanceToAnt, to);
        if (loss < lowestLoss) {
            bestAntenna = ant;
            lowestLoss = loss;
        }
    }
    if (bestAntenna)
        return AntennaConnection(from, bestAntenna, to, lowestLoss);
    return AntennaConnection();
}

void AntennaManager::addAntenna(Antenna ant) {
    //A tower without a valid id or with a non-positive range can never be part of a connection
    if (ant.getID().isNull() || ant.getRange() <= 0.f) return;
    LockGuard_exclusive lock(m_lock);
    const auto found = findAntenna(ant);
    if (found != antennas.end()) {
        **found = std::move(ant);
        return;
    }
    antennas.push_back(std::make_shared<Antenna>(std::move(ant)));
}

void AntennaManager::removeAntenna(const NetID& antennaID) {
    if (antennaID.isNull()) return;
    LockGuard_exclusive lock(m_lock);
    const auto found = findAntenna(antennaID);
    if (found == antennas.end()) return;
    antennas.erase(found);
}

std::vector<std::shared_ptr<Antenna>>::iterator AntennaManager::findAntenna(const NetID& antennaID) {
    return std::find_if(antennas.begin(), antennas.end(), [&antennaID](const auto& ant) { return *ant == antennaID; });
}
