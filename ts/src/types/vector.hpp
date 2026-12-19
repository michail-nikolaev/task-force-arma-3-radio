#pragma once
// 3D vector/position/direction/velocity geometry used across the plugin
#include "types/angles.hpp"
#include "public_definitions.h" //TS3_VECTOR for Position3D's interop conversion
#include <chrono>
#include <stdexcept>
#include <string_view>
#include <tuple>
#include <vector>

namespace dataType {
    float fast_invsqrt(float number);

    class Vector3D {
    public:
        Vector3D() = default;
        Vector3D(float x, float y, float z);
        Vector3D(const std::vector<float>& vec);
        Vector3D(std::string_view coordinateString);
        Vector3D(Vector3D&& vec) noexcept : m_x(vec.m_x), m_y(vec.m_y), m_z(vec.m_z) {};
        Vector3D(const Vector3D& vec) = default;

        std::tuple<float, float, float> get() const; //#TODO instead of using get.. how about operator[] ?
        float& operator[](int offs) {
            switch (offs) {
                case 0: return m_x;
                case 1: return m_y;
                case 2: return m_z;
                default: throw std::out_of_range("Index out of range. A 3D vector only has 3 values.");
            }
        }
        std::string toString() const;

        float length() const;
        float lengthSqr() const;
        float dotProduct(const Vector3D& other) const;
        Vector3D crossProduct(const Vector3D& other) const;
        Vector3D normalized() const;
        bool isNull() const;
        Vector3D operator*(float multiplier) const {
            return{ m_x *multiplier,m_y *multiplier ,m_z *multiplier };
        }
        Vector3D& operator=(const Vector3D& other) = default;
        Vector3D operator-(const Vector3D& other) const;
        Vector3D operator+(const Vector3D& other) const;
        bool operator< (const Vector3D& other) const;
        bool operator== (const Vector3D& other) const;
        Vector3D operator/(float div) const;
    protected:
        float m_x = 0.f;
        float m_y = 0.f;
        float m_z = 0.f;
    };

    class Direction3D;
    class Position3D : public Vector3D {
    public:
        using Vector3D::Vector3D;
        //Initializers
        Position3D() = default;
        Position3D(const Vector3D& other) : Vector3D(other) {}
        //Conversions
        operator TS3_VECTOR*();
        //Operators
        Position3D operator+(const Vector3D& other) const;
        //Functions
        float getHeight() const;
        float distanceTo(const Position3D& other) const;
        float distanceToSqr(const Position3D& other) const;
        float distanceUnderwater(const Position3D& other) const;
        Direction3D directionTo(const Position3D& other) const;
        Position3D crossProduct(const Position3D& other) const;
    };

    //Unit direction Vector
    class Direction3D : public Vector3D {
        friend class Position3D;
    public:
        template <typename ...Args>
        Direction3D(Args&&... args) : Vector3D(std::forward<Args>(args)...) { (void)"This is nuts!"; }
        explicit Direction3D(const Position3D& from, const Position3D& to);
        AngleRadians toAngle() const;
        AngleRadians toPolarAngle() const;
        Position3D getpos() const { return Position3D(m_x, m_y, m_z); }

        operator AngleRadians() const { return toAngle(); }
        operator AngleDegrees() const { return AngleDegrees(toAngle()); }
    };

    class Velocity3D : public Vector3D {
    public:
        using Vector3D::operator*;
        //Initializers
        Velocity3D() = default;
        Velocity3D(Vector3D other) : Vector3D(std::move(other)) {};
        //Operators
        Velocity3D operator*(const std::chrono::duration<float>& time) const;
    };

    class RotationMatrix {
    public:
        Vector3D right;
        Vector3D up;
        Vector3D forward;
    };
}