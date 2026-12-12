#pragma once
#include <string_view>
#include <memory>


#include "version.h" //isCI
#ifdef isCI
#define ENABLE_API_PROFILER 0     // Disabled for release builds
#define ENABLE_PLUGIN_LOGS 1
#else
//#define ENABLE_API_PROFILER 1     // Comment this line to disable the profiler

#ifdef _DEBUG
#define ENABLE_TRACY_PROFILER 0 //Can't use __LINE__ in /ZI build
#else
#define ENABLE_TRACY_PROFILER 1
#endif

#endif




#if ENABLE_TRACY_PROFILER
#define ENABLE_TRACY_PROFILING 1
#define ENABLE_TRACY_LOCK_PROFILING 1
#endif

#if ENABLE_TRACY_PROFILING
#define TRACY_ENABLE
#define TRACY_ON_DEMAND
#define TRACY_NO_SYSTEM_TRACING
#include <Tracy.hpp>
#endif

struct SourceLocationData
{
    const char* name;
    const char* function;
    const char* file;
    uint32_t line;
    uint32_t color;
};


class ProfilerScope {
public:
    constexpr ProfilerScope(std::string_view scopeName, uint32_t line) : data({ scopeName.data(), scopeName.data(), nullptr, line, 0 }) {}
    constexpr ProfilerScope(const char* funcName, uint32_t line) : data({ funcName, nullptr, nullptr, line, 0 }) {}
    constexpr ProfilerScope(const char* scopeName, const char* funcName, uint32_t line) : data({ scopeName, funcName, nullptr, line, 0 }) {}
    constexpr ProfilerScope(const char* scopeName, const char* funcName, const char* file, uint32_t line) : data({scopeName, funcName, file, line, 0}) {}

    const SourceLocationData data;
};


//class ScopeInfo {
//public:
//    virtual ~ScopeInfo() = default;
//};


class RunningScope {
public:
    virtual ~RunningScope() = default;
    virtual void setName(std::string_view name) = 0;
    virtual void setDescription(std::string_view descr) = 0;
};


class ProfilerTracy {
public:

    //ScopeInfo createScope(std::string_view name, std::string_view filename,
    //    uint32_t fileline);

    std::unique_ptr<RunningScope> enterScope(const ProfilerScope& info) const;


    void addLog(std::string_view message);
    void setCounter(std::string_view name, float val);

    static bool isConnected();
};


extern ProfilerTracy GProfilerTracy;

#define TRACY_CONCAT_IMPL(x,y) x##y
#define TRACY_CONCAT(x,y) TRACY_CONCAT_IMPL(x,y)
#if ENABLE_TRACY_PROFILING

#define ProfileFunction static constexpr ProfilerScope TRACY_CONCAT(prof_scopeData_, __LINE__) (__FUNCTION__, __LINE__); auto TRACY_CONCAT(prof_run_, __LINE__) = GProfilerTracy.enterScope(TRACY_CONCAT(prof_scopeData_, __LINE__));
#define ProfileFunctionN(name) static constexpr ProfilerScope TRACY_CONCAT(prof_scopeData_, __LINE__) (name, __FUNCTION__, __LINE__); auto TRACY_CONCAT(prof_run_, __LINE__) = GProfilerTracy.enterScope(TRACY_CONCAT(prof_scopeData_, __LINE__));
#define ProfileScopeN(name) static constexpr ProfilerScope TRACY_CONCAT(prof_scopeData_, __LINE__) (name, __FUNCTION__, __LINE__); auto TRACY_CONCAT(prof_run_, __LINE__) = GProfilerTracy.enterScope(TRACY_CONCAT(prof_scopeData_, __LINE__));
#define ProfilerLog(msg) GProfilerTracy.addLog(msg)

#else

#define ProfileFunction
#define ProfileFunctionN(name)
#define ProfileScopeN(name)
#define ProfilerLog(msg)

#endif
