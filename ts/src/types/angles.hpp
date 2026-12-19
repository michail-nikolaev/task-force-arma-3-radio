#pragma once
// Degree/radian angle wrappers with constexpr conversion
#include <cmath>

#define M_PI_FLOAT 3.14159265358979323846f

namespace dataType {
    class AngleDegrees;
    class AngleRadians {
        friend class AngleDegrees;
    public:
        constexpr AngleRadians(float radians) : angle(radians) {}
        //Conversions
        constexpr AngleRadians(const AngleDegrees& other);
        //Operators
        constexpr operator float() const { return angle; }
        AngleRadians operator+(const AngleRadians& other) const;
        //Functions
        float cosine() const { return cosf(angle); }
        float sine() const { return sinf(angle); }
        //Converts Angle from 0 to 360 to -180 to +180
        AngleRadians to180() const;
    protected:
        float angle;
    };
    constexpr AngleRadians operator "" _rad(long double _deg) { return AngleRadians(static_cast<float>(_deg)); }
    class AngleDegrees {
        friend class AngleRadians;
    public:
        constexpr AngleDegrees(float degrees) : angle(degrees) {}
        //Conversions
        constexpr AngleDegrees(const AngleRadians& other) : angle(other.angle * (180 / M_PI_FLOAT)) {};
        constexpr AngleRadians toRadians() const { return AngleRadians(*this); }
        //Operators
        constexpr operator float() const { return angle; }
        //Functions
        float cosine() const { return cosf(toRadians()); }
        float sine() const { return sinf(toRadians()); }
        AngleDegrees to180() const {
            AngleDegrees positive(std::fmod(angle, 360.f));
            if (positive.angle < 0) positive.angle += 360.f;
            return positive;
        }
    protected:
        float angle;
    };

    constexpr AngleRadians::AngleRadians(const AngleDegrees& other) : angle(other.angle * (M_PI_FLOAT / 180)) {}

    constexpr AngleDegrees operator "" _deg(long double _deg) { return AngleDegrees(static_cast<float>(_deg)); }

    constexpr float DegToRad(float deg) {
        return deg * (M_PI_FLOAT / 180);
    }
}