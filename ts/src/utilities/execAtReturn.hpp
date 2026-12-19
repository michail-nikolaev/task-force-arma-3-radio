#pragma once
// Runs a callable when the scope exits
#include <functional>
#include <utility>

class execAtReturn {
public:
    explicit execAtReturn(std::function<void()> func) :function(std::move(func)) {}
    ~execAtReturn() { function(); }
private:
    std::function<void()> function;
};