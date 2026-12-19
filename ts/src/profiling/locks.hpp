#pragma once
// Public lock names: plain SRW/CRITICAL_SECTION wrappers, or Tracy-instrumented
// variants when lock profiling is enabled.
#include "utilities/locks.hpp"
#include "profiling/ProfilerTracy.hpp"

#if ENABLE_TRACY_LOCK_PROFILING
class ReadWriteLock {
    ProfilerScope sc;
    tracy::SharedLockable<ReadWriteLock_impl> lock;

public:
    ReadWriteLock(std::string_view name) : sc(nullptr, name.data(), 0), lock((tracy::SourceLocationData*)& sc.data) {

    }


    void lockExclusive() {
        lock.lock();
    }
    void lockShared() {
        lock.lock_shared();
    }
    void unlockExclusive() {
        lock.unlock();
    }
    void unlockShared() {
        lock.unlock_shared();
    }

};

class CriticalSectionLock {
    ProfilerScope sc;
    tracy::SharedLockable<ReadWriteLock_impl> lock;
public:
    CriticalSectionLock(std::string_view name): sc(nullptr, name.data(), 0), lock((tracy::SourceLocationData*)&sc.data) {

    }


    void lockExclusive() {
        lock.lock();
    }
    void lockShared() {
        lock.lock_shared();
    }
    void unlockExclusive() {
        lock.unlock();
    }
    void unlockShared() {
        lock.unlock_shared();
    }
};

#else
using ReadWriteLock = ReadWriteLock_impl;
using CriticalSectionLock = CriticalSectionLock_impl;
#endif