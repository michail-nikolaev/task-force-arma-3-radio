#pragma once

// Plain lock primitives. profiling/locks.hpp layers the Tracy-instrumented
// ReadWriteLock/CriticalSectionLock names on top of these.
#include <Windows.h>
#include <string_view>
/*
could also use std::shared_lock and std::unique_lock from
#include <shared_mutex>
#include <mutex>
This would make it easier to switch from our lock types to std::mutex types and keep one pair of functions to lock stuff...
But i already created this new one so.... nah

*/

template<class LOCK>
class LockGuard_exclusive {
    LOCK* m_lock;
    bool isLocked;
public:
    explicit LockGuard_exclusive(LOCK& _cs) : m_lock(&_cs) { m_lock->lockExclusive(); isLocked = true; }
    ~LockGuard_exclusive() { if (isLocked)  m_lock->unlockExclusive(); }
    void unlock() {
        if (isLocked) {
            m_lock->unlockExclusive();
            isLocked = false;
        }
    }
};

template<class LOCK>
class LockGuard_shared {
    LOCK* m_lock;
    bool isLocked;
public:
    explicit LockGuard_shared(LOCK& _cs) : m_lock(&_cs) { m_lock->lockShared(); isLocked = true; }
    ~LockGuard_shared() { if (isLocked) m_lock->unlockShared(); }
    void unlock() {
        if (isLocked) {
            m_lock->unlockShared();
            isLocked = false;
        }
    }

};

class ReadWriteLock_impl {  //Consider SRW locks if you are reading at least 4:1 vs writing
    SRWLOCK m_lock{ SRWLOCK_INIT };
public:
    ReadWriteLock_impl() {}
    ReadWriteLock_impl(std::string_view) {}
    void lockExclusive() {
        AcquireSRWLockExclusive(&m_lock);
    }
    void lockShared() {
        AcquireSRWLockShared(&m_lock);
    }
    void unlockExclusive() {
        ReleaseSRWLockExclusive(&m_lock);
    }
    void unlockShared() {
        ReleaseSRWLockShared(&m_lock);
    }

    void lock() {
        lockExclusive();
    }
    void unlock() {
        unlockExclusive();
    }
    void lock_shared() {
        lockShared();
    }
    void unlock_shared() {
        unlockShared();
    }
};

class CriticalSectionLock_impl {  //Consider SRW locks if you are reading at least 4:1 vs writing
    CRITICAL_SECTION m_lock;
public:
    CriticalSectionLock_impl() { InitializeCriticalSection(&m_lock); }
    CriticalSectionLock_impl(std::string_view) { InitializeCriticalSection(&m_lock); }

    ~CriticalSectionLock_impl() {
        DeleteCriticalSection(&m_lock);
    }
    void lockExclusive() {
        EnterCriticalSection(&m_lock);
    }
    void lockShared() {
        EnterCriticalSection(&m_lock);
    }
    void unlockExclusive() {
        LeaveCriticalSection(&m_lock);
    }
    void unlockShared() {
        LeaveCriticalSection(&m_lock);
    }


    void lock() {
        lockExclusive();
    }
    void unlock() {
        unlockExclusive();
    }
    void lock_shared() {
        lockShared();
    }
    void unlock_shared() {
        unlockShared();
    }
};
