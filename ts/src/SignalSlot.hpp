#pragma once
#include <cstdint>
#include <functional>
#include <list>

// Contract: connect at init only, emit from any thread (TS3 audio/worker); no locking, so never connect/disconnect while an emit of the same signal may be in flight.
template<class Sig>
class Signal;

template<class... Args>
class Signal<void(Args...)> {
private:
    typedef std::function<void(Args...)> Slot;
    struct Entry {
        std::uint64_t token;
        Slot func;
    };

public:
    using Connection = std::uint64_t; // opaque handle, never reused - a stale handle can't match a slot connected later

    Connection connect(Slot slot) {
        const Connection connection = nextConnection++;
        slots.push_back(Entry{ connection, std::move(slot) });
        return connection;
    }

    void disconnect(Connection connection) {
        std::erase_if(slots, [connection](const Entry& entry) { return entry.token == connection; });
    }

    void operator() (Args... args) const {
        return emit(args...);
    }
    void emit(Args... args) const {
        if (slots.empty())
            return;
        for (const auto& entry : slots) { // list, not vector: iteration stays valid if a handler connects/disconnects slots
            entry.func(args...);
        }
    }
    void removeAllSlots() {
        slots.clear();
    }
private:
    std::list<Entry> slots{};
    std::uint64_t nextConnection{ 0 };
};
