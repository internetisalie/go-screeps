#pragma clang diagnostic ignored "-Wmissing-prototypes"
#pragma clang diagnostic ignored "-Wmissing-braces"

#include <metal_stdlib>
#include <simd/simd.h>

using namespace metal;

template<typename T, size_t Num>
struct spvUnsafeArray
{
    T elements[Num ? Num : 1];
    
    thread T& operator [] (size_t pos) thread
    {
        return elements[pos];
    }
    constexpr const thread T& operator [] (size_t pos) const thread
    {
        return elements[pos];
    }
    
    device T& operator [] (size_t pos) device
    {
        return elements[pos];
    }
    constexpr const device T& operator [] (size_t pos) const device
    {
        return elements[pos];
    }
    
    constexpr const constant T& operator [] (size_t pos) const constant
    {
        return elements[pos];
    }
    
    threadgroup T& operator [] (size_t pos) threadgroup
    {
        return elements[pos];
    }
    constexpr const threadgroup T& operator [] (size_t pos) const threadgroup
    {
        return elements[pos];
    }
};

struct type_GowakuFrame
{
    float2 gowakuViewport;
    float gowakuScale;
    float gowakuPadding;
};

constant float4 _300 = {};

constant spvUnsafeArray<float3, 4> _287 = spvUnsafeArray<float3, 4>({ float3(0.004999999888241291046142578125, -0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, -0.004999999888241291046142578125, 0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, 0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(0.004999999888241291046142578125) });
constant spvUnsafeArray<float2, 3> _288 = spvUnsafeArray<float2, 3>({ float2(0.0500000007450580596923828125, 1.0), float2(0.14000000059604644775390625, 0.64999997615814208984375), float2(0.300000011920928955078125, 0.3499999940395355224609375) });

struct main0_out
{
    float4 out_var_SV_Target [[color(0)]];
};

struct main0_in
{
    float2 in_var_LOGICAL [[user(locn0)]];
    float4 in_var_RECT [[user(locn1), flat]];
    float4 in_var_RADII [[user(locn2), flat]];
    float4 in_var_COLOR0 [[user(locn3), flat]];
    float2 in_var_PARAMS [[user(locn7), flat]];
    uint2 in_var_MODE [[user(locn8)]];
    float4 in_var_STOPS [[user(locn11), flat]];
    float4 in_var_TRANSFORM0 [[user(locn12), flat]];
    float2 in_var_TRANSFORM1 [[user(locn13), flat]];
    float4 in_var_GRADIENT1 [[user(locn14), flat]];
};

fragment main0_out main0(main0_in in [[stage_in]], constant type_GowakuFrame& GowakuFrame [[buffer(0)]], texture2d<float> gowakuBackdrop [[texture(3)]], float4 gl_FragCoord [[position]])
{
    main0_out out = {};
    float4 _2428;
    do
    {
        float _320 = (in.in_var_PARAMS.y > 0.0) ? in.in_var_PARAMS.y : 1.0;
        float _419;
        float2 _420;
        if (any(in.in_var_TRANSFORM0 != float4(0.0)))
        {
            float2 _338 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_TRANSFORM1;
            float _340 = _338.x;
            float _343 = _338.y;
            float _354 = (in.in_var_TRANSFORM0.x * in.in_var_TRANSFORM0.w) - (in.in_var_TRANSFORM0.y * in.in_var_TRANSFORM0.z);
            float2 _361 = in.in_var_RECT.zw * 0.5;
            float2 _363 = (in.in_var_LOGICAL - in.in_var_RECT.xy) - _361;
            float2 _365 = abs(_363) - _361;
            float _366 = _365.x;
            float _367 = _365.y;
            bool _380;
            if (_366 > 0.0)
            {
                _380 = _367 > 0.0;
            }
            else
            {
                _380 = false;
            }
            float2 _384;
            if (_380)
            {
                _384 = fast::normalize(_365);
            }
            else
            {
                _384 = select(float2(0.0, 1.0), float2(1.0, 0.0), bool2(_366 > _367));
            }
            float _393;
            if (_363.x < 0.0)
            {
                _393 = -_384.x;
            }
            else
            {
                _393 = _384.x;
            }
            float _402;
            if (_363.y < 0.0)
            {
                _402 = -_384.y;
            }
            else
            {
                _402 = _384.y;
            }
            float2 _403 = float2(_393, _402);
            _419 = fast::clamp(0.5 - ((precise::min(precise::max(_366, _367), 0.0) + length(precise::max(_365, float2(0.0)))) / precise::max(length(float2(dot(_403, float2(in.in_var_TRANSFORM0.w, -in.in_var_TRANSFORM0.y)), dot(_403, float2(-in.in_var_TRANSFORM0.z, in.in_var_TRANSFORM0.x)))) / (abs(_354) * GowakuFrame.gowakuScale), 9.9999999600419720025001879548654e-13)), 0.0, 1.0);
            _420 = fast::clamp((float2((in.in_var_TRANSFORM0.w * _340) - (in.in_var_TRANSFORM0.z * _343), (in.in_var_TRANSFORM0.x * _343) - (in.in_var_TRANSFORM0.y * _340)) / float2(_354)) - in.in_var_RECT.xy, float2(0.0), in.in_var_RECT.zw);
        }
        else
        {
            _419 = 1.0;
            _420 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_RECT.xy;
        }
        float2 _422 = _420 / float2(_320);
        float4 _1721;
        do
        {
            float _435 = precise::max(in.in_var_GRADIENT1.z, 1.0);
            float3 _446 = ((float3(1.0, 0.0, 0.0) * ((_422.x - in.in_var_GRADIENT1.x) / _435)) + (float3(0.0, 0.866025388240814208984375, -0.5) * ((-(_422.y - in.in_var_GRADIENT1.y)) / _435))) - float3(0.0, -1.7999999523162841796875, -3.1176912784576416015625);
            float _447 = _446.x;
            float _449 = _446.z;
            float _452 = _446.y;
            float3 _457 = float3((_447 * in.in_var_RADII.y) + (_449 * in.in_var_RADII.z), _452, ((-_447) * in.in_var_RADII.z) + (_449 * in.in_var_RADII.y));
            float3 _460 = float3((-0.866025388240814208984375) * in.in_var_RADII.z, -0.5, (-0.866025388240814208984375) * in.in_var_RADII.y);
            float _463 = precise::max(_435 * precise::max(GowakuFrame.gowakuScale * _320, 1.0), 1.0);
            float4 _477;
            _477 = float4(10.0, -1.0, 10.0, 10.0);
            float _467;
            float _470;
            float _472;
            float _474;
            float _480;
            float4 _478;
            float4 _644;
            float _645;
            float _646;
            float _647;
            bool _648;
            float _649;
            float _650;
            float _466 = 10.0;
            float _469 = 10.0;
            float _471 = 10.0;
            float _473 = 0.0;
            int _475 = 0;
            float _479 = 0.0;
            for (;;)
            {
                if (_475 < 44)
                {
                    float3 _485 = _457 + (_460 * _473);
                    float3 _494 = abs(_485 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                    float3 _507 = abs(float3(abs(_485.x), _485.y, abs(_485.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                    float3 _520 = abs(_485 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                    float _532 = precise::min(precise::min((length(precise::max(_494, float3(0.0))) + precise::min(precise::max(_494.x, precise::max(_494.y, _494.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_507, float3(0.0))) + precise::min(precise::max(_507.x, precise::max(_507.y, _507.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_520, float3(0.0))) + precise::min(precise::max(_520.x, precise::max(_520.y, _520.z)), 0.0)) - 0.014999999664723873138427734375);
                    float3 _535 = abs(_485 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                    float _545 = (length(precise::max(_535, float3(0.0))) + precise::min(precise::max(_535.x, precise::max(_535.y, _535.z)), 0.0)) - 0.006000000052154064178466796875;
                    float _547 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                    float3 _554 = abs(_485 - float3(0.0, 0.20000000298023223876953125 + (_547 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _547, 0.20999999344348907470703125);
                    float _564 = (length(precise::max(_554, float3(0.0))) + precise::min(precise::max(_554.x, precise::max(_554.y, _554.z)), 0.0)) - 0.0280000008642673492431640625;
                    float4 _570;
                    if (_532 < 100000.0)
                    {
                        float4 _568 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        _568.x = _532;
                        _568.y = 0.0;
                        _570 = _568;
                    }
                    else
                    {
                        _570 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    float4 _577;
                    if (_545 < _570.x)
                    {
                        float4 _575 = _570;
                        _575.x = _545;
                        _575.y = 3.0;
                        _577 = _575;
                    }
                    else
                    {
                        _577 = _570;
                    }
                    float4 _580 = _577;
                    _580.w = precise::min(_577.w, _545);
                    bool _581 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                    float4 _589;
                    if (_564 < _577.x)
                    {
                        float4 _587 = _580;
                        _587.x = _564;
                        _587.y = _581 ? 2.0 : 4.0;
                        _589 = _587;
                    }
                    else
                    {
                        _589 = _580;
                    }
                    bool _590 = true;
                    bool _591 = true;
                    bool _596;
                    if (true)
                    {
                        bool _594 = true;
                        bool _595 = false;
                        _596 = _581;
                    }
                    else
                    {
                        _596 = false;
                    }
                    if (_596)
                    {
                        float4 _633 = _589;
                        _633.z = precise::min(_589.z, _564);
                        _478 = _633;
                    }
                    else
                    {
                        bool _600 = false;
                        bool _601 = true;
                        bool _607;
                        if (!_581)
                        {
                            bool _605 = true;
                            bool _606 = false;
                            _607 = _581;
                        }
                        else
                        {
                            _607 = false;
                        }
                        bool _618;
                        if (!_607)
                        {
                            bool _611 = false;
                            bool _612 = false;
                            bool _617;
                            if (false)
                            {
                                bool _615 = true;
                                bool _616 = true;
                                _617 = true;
                            }
                            else
                            {
                                _617 = false;
                            }
                            _618 = _617;
                        }
                        else
                        {
                            _618 = true;
                        }
                        bool _624;
                        if (!_618)
                        {
                            bool _622 = false;
                            bool _623 = false;
                            _624 = false;
                        }
                        else
                        {
                            _624 = true;
                        }
                        float4 _630;
                        if (_624)
                        {
                            float4 _629 = _589;
                            _629.w = precise::min(_589.w, _564);
                            _630 = _629;
                        }
                        else
                        {
                            _630 = _589;
                        }
                        _478 = _630;
                    }
                    _472 = precise::min(_471, _478.z);
                    _470 = precise::min(_469, _478.w);
                    bool _637 = _478.x < _466;
                    _480 = _637 ? _473 : _479;
                    _467 = _637 ? _478.x : _466;
                    if (_478.x < 0.0035000001080334186553955078125)
                    {
                        _644 = _478;
                        _645 = _480;
                        _646 = _473;
                        _647 = _467;
                        _648 = true;
                        _649 = _470;
                        _650 = _472;
                        break;
                    }
                    _474 = _473 + _478.x;
                    if (_474 > 7.5)
                    {
                        _644 = _478;
                        _645 = _480;
                        _646 = _474;
                        _647 = _467;
                        _648 = false;
                        _649 = _470;
                        _650 = _472;
                        break;
                    }
                    _466 = _467;
                    _469 = _470;
                    _471 = _472;
                    _473 = _474;
                    _475++;
                    _477 = _478;
                    _479 = _480;
                    continue;
                }
                else
                {
                    _644 = _477;
                    _645 = _479;
                    _646 = _473;
                    _647 = _466;
                    _648 = false;
                    _649 = _469;
                    _650 = _471;
                    break;
                }
            }
            float _666;
            if (_648)
            {
                _666 = 1.0;
            }
            else
            {
                _666 = smoothstep(1.2000000476837158203125 / _463, 0.0035000001080334186553955078125, _647);
            }
            float _872;
            float3 _873;
            if (_666 < 0.999000012874603271484375)
            {
                float _846;
                float3 _847;
                if (abs(-0.5) > 0.00999999977648258209228515625)
                {
                    float _674 = _452 * 2.0;
                    float _844;
                    float3 _845;
                    if (_674 > 0.0)
                    {
                        float3 _679 = _457 + (_460 * _674);
                        float3 _680 = _679 - float3(0.10999999940395355224609375, 0.119999997317790985107421875, 0.10999999940395355224609375);
                        float3 _689 = abs(_679 - float3(0.10999999940395355224609375, 0.199999988079071044921875, 0.10999999940395355224609375)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                        float3 _702 = abs(float3(abs(_680.x), _680.y, abs(_680.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                        float3 _715 = abs(_679 - float3(0.10999999940395355224609375, 0.2899999916553497314453125, 0.10999999940395355224609375)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                        float _727 = precise::min(precise::min((length(precise::max(_689, float3(0.0))) + precise::min(precise::max(_689.x, precise::max(_689.y, _689.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_702, float3(0.0))) + precise::min(precise::max(_702.x, precise::max(_702.y, _702.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_715, float3(0.0))) + precise::min(precise::max(_715.x, precise::max(_715.y, _715.z)), 0.0)) - 0.014999999664723873138427734375);
                        float3 _730 = abs(_679 - float3(0.10999999940395355224609375, 0.2199999988079071044921875, 0.10999999940395355224609375)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                        float _740 = (length(precise::max(_730, float3(0.0))) + precise::min(precise::max(_730.x, precise::max(_730.y, _730.z)), 0.0)) - 0.006000000052154064178466796875;
                        float _742 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                        float3 _749 = abs(_680 - float3(0.0, 0.20000000298023223876953125 + (_742 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _742, 0.20999999344348907470703125);
                        float _759 = (length(precise::max(_749, float3(0.0))) + precise::min(precise::max(_749.x, precise::max(_749.y, _749.z)), 0.0)) - 0.0280000008642673492431640625;
                        float4 _764;
                        if (_727 < 100000.0)
                        {
                            float4 _763 = float4(100000.0, 0.0, 100000.0, 100000.0);
                            _763.x = _727;
                            _764 = _763;
                        }
                        else
                        {
                            _764 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        }
                        float4 _770;
                        if (_740 < _764.x)
                        {
                            float4 _769 = _764;
                            _769.x = _740;
                            _770 = _769;
                        }
                        else
                        {
                            _770 = _764;
                        }
                        float4 _773 = _770;
                        _773.w = precise::min(_770.w, _740);
                        bool _774 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                        float4 _781;
                        if (_759 < _770.x)
                        {
                            float4 _780 = _773;
                            _780.x = _759;
                            _781 = _780;
                        }
                        else
                        {
                            _781 = _773;
                        }
                        bool _782 = true;
                        bool _783 = true;
                        bool _788;
                        if (true)
                        {
                            bool _786 = true;
                            bool _787 = false;
                            _788 = _774;
                        }
                        else
                        {
                            _788 = false;
                        }
                        float4 _826;
                        if (_788)
                        {
                            float4 _825 = _781;
                            _825.z = precise::min(_781.z, _759);
                            _826 = _825;
                        }
                        else
                        {
                            bool _792 = false;
                            bool _793 = true;
                            bool _799;
                            if (!_774)
                            {
                                bool _797 = true;
                                bool _798 = false;
                                _799 = _774;
                            }
                            else
                            {
                                _799 = false;
                            }
                            bool _810;
                            if (!_799)
                            {
                                bool _803 = false;
                                bool _804 = false;
                                bool _809;
                                if (false)
                                {
                                    bool _807 = true;
                                    bool _808 = true;
                                    _809 = true;
                                }
                                else
                                {
                                    _809 = false;
                                }
                                _810 = _809;
                            }
                            else
                            {
                                _810 = true;
                            }
                            bool _816;
                            if (!_810)
                            {
                                bool _814 = false;
                                bool _815 = false;
                                _816 = false;
                            }
                            else
                            {
                                _816 = true;
                            }
                            float4 _822;
                            if (_816)
                            {
                                float4 _821 = _781;
                                _821.w = precise::min(_781.w, _759);
                                _822 = _821;
                            }
                            else
                            {
                                _822 = _781;
                            }
                            _826 = _822;
                        }
                        _844 = (1.0 - smoothstep(-0.0500000007450580596923828125, 0.2599999904632568359375, _826.x)) * 0.519999980926513671875;
                        _845 = (float3(1.0, 0.7799999713897705078125, 0.20000000298023223876953125) * (exp(precise::max(_826.z, 0.0) * (-14.0)) * 0.070000000298023223876953125)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(_826.w, 0.0) * (-14.0)) * 0.07999999821186065673828125));
                    }
                    else
                    {
                        _844 = 0.0;
                        _845 = float3(0.0);
                    }
                    _846 = _844;
                    _847 = _845;
                }
                else
                {
                    _846 = 0.0;
                    _847 = float3(0.0);
                }
                float3 _849 = fast::clamp(_847 + ((float3(1.0, 0.800000011920928955078125, 0.2199999988079071044921875) * (exp(precise::max(_650, 0.0) * (-24.0)) * 0.1599999964237213134765625)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(_649, 0.0) * (-22.0)) * 0.17999999225139617919921875))), float3(0.0), float3(1.0));
                if (_666 < 0.0040000001899898052215576171875)
                {
                    float3 _853 = _849 * 1.0;
                    bool _863;
                    if (_846 < 0.004999999888241291046142578125)
                    {
                        _863 = precise::max(_853.x, precise::max(_853.y, _853.z)) < 0.0040000001899898052215576171875;
                    }
                    else
                    {
                        _863 = false;
                    }
                    if (_863)
                    {
                        _1721 = float4(0.0);
                        break;
                    }
                    _1721 = float4(fast::clamp(_853, float3(0.0), float3(1.0)), fast::clamp(_846, 0.0, 1.0));
                    break;
                }
                _872 = _846;
                _873 = _849;
            }
            else
            {
                _872 = 0.0;
                _873 = float3(0.0);
            }
            float3 _876 = _457 + (_460 * (_648 ? _646 : _645));
            float4 _1029;
            if (!_648)
            {
                float3 _888 = abs(_876 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _901 = abs(float3(abs(_876.x), _876.y, abs(_876.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _914 = abs(_876 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _926 = precise::min(precise::min((length(precise::max(_888, float3(0.0))) + precise::min(precise::max(_888.x, precise::max(_888.y, _888.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_901, float3(0.0))) + precise::min(precise::max(_901.x, precise::max(_901.y, _901.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_914, float3(0.0))) + precise::min(precise::max(_914.x, precise::max(_914.y, _914.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _929 = abs(_876 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _939 = (length(precise::max(_929, float3(0.0))) + precise::min(precise::max(_929.x, precise::max(_929.y, _929.z)), 0.0)) - 0.006000000052154064178466796875;
                float _941 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _948 = abs(_876 - float3(0.0, 0.20000000298023223876953125 + (_941 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _941, 0.20999999344348907470703125);
                float _958 = (length(precise::max(_948, float3(0.0))) + precise::min(precise::max(_948.x, precise::max(_948.y, _948.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _964;
                if (_926 < 100000.0)
                {
                    float4 _962 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    _962.x = _926;
                    _962.y = 0.0;
                    _964 = _962;
                }
                else
                {
                    _964 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _971;
                if (_939 < _964.x)
                {
                    float4 _969 = _964;
                    _969.x = _939;
                    _969.y = 3.0;
                    _971 = _969;
                }
                else
                {
                    _971 = _964;
                }
                float4 _974 = _971;
                _974.w = precise::min(_971.w, _939);
                bool _975 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                float4 _983;
                if (_958 < _971.x)
                {
                    float4 _981 = _974;
                    _981.x = _958;
                    _981.y = _975 ? 2.0 : 4.0;
                    _983 = _981;
                }
                else
                {
                    _983 = _974;
                }
                bool _984 = true;
                bool _985 = true;
                bool _990;
                if (true)
                {
                    bool _988 = true;
                    bool _989 = false;
                    _990 = _975;
                }
                else
                {
                    _990 = false;
                }
                float4 _1028;
                if (_990)
                {
                    float4 _1027 = _983;
                    _1027.z = precise::min(_983.z, _958);
                    _1028 = _1027;
                }
                else
                {
                    bool _994 = false;
                    bool _995 = true;
                    bool _1001;
                    if (!_975)
                    {
                        bool _999 = true;
                        bool _1000 = false;
                        _1001 = _975;
                    }
                    else
                    {
                        _1001 = false;
                    }
                    bool _1012;
                    if (!_1001)
                    {
                        bool _1005 = false;
                        bool _1006 = false;
                        bool _1011;
                        if (false)
                        {
                            bool _1009 = true;
                            bool _1010 = true;
                            _1011 = true;
                        }
                        else
                        {
                            _1011 = false;
                        }
                        _1012 = _1011;
                    }
                    else
                    {
                        _1012 = true;
                    }
                    bool _1018;
                    if (!_1012)
                    {
                        bool _1016 = false;
                        bool _1017 = false;
                        _1018 = false;
                    }
                    else
                    {
                        _1018 = true;
                    }
                    float4 _1024;
                    if (_1018)
                    {
                        float4 _1023 = _983;
                        _1023.w = precise::min(_983.w, _958);
                        _1024 = _1023;
                    }
                    else
                    {
                        _1024 = _983;
                    }
                    _1028 = _1024;
                }
                _1029 = _1028;
            }
            else
            {
                _1029 = _644;
            }
            float3 _1032;
            float _1035;
            _1032 = float3(0.0);
            _1035 = 0.0;
            float3 _1033;
            float _1036;
            for (int _1037 = 0; _1037 < 4; _1032 = _1033, _1035 = _1036, _1037++)
            {
                float3 _1044 = _876 + _287[_1037];
                float3 _1053 = abs(_1044 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _1066 = abs(float3(abs(_1044.x), _1044.y, abs(_1044.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _1079 = abs(_1044 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _1091 = precise::min(precise::min((length(precise::max(_1053, float3(0.0))) + precise::min(precise::max(_1053.x, precise::max(_1053.y, _1053.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1066, float3(0.0))) + precise::min(precise::max(_1066.x, precise::max(_1066.y, _1066.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1079, float3(0.0))) + precise::min(precise::max(_1079.x, precise::max(_1079.y, _1079.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _1094 = abs(_1044 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _1104 = (length(precise::max(_1094, float3(0.0))) + precise::min(precise::max(_1094.x, precise::max(_1094.y, _1094.z)), 0.0)) - 0.006000000052154064178466796875;
                float _1106 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _1113 = abs(_1044 - float3(0.0, 0.20000000298023223876953125 + (_1106 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1106, 0.20999999344348907470703125);
                float _1123 = (length(precise::max(_1113, float3(0.0))) + precise::min(precise::max(_1113.x, precise::max(_1113.y, _1113.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _1128;
                if (_1091 < 100000.0)
                {
                    float4 _1127;
                    _1127.x = _1091;
                    _1128 = _1127;
                }
                else
                {
                    _1128 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1134;
                if (_1104 < _1128.x)
                {
                    float4 _1133;
                    _1133.x = _1104;
                    _1134 = _1133;
                }
                else
                {
                    _1134 = _1128;
                }
                float4 _1140;
                if (_1123 < _1134.x)
                {
                    float4 _1139;
                    _1139.x = _1123;
                    _1140 = _1139;
                }
                else
                {
                    _1140 = _1134;
                }
                _1036 = _1035 + _1140.x;
                _1033 = _1032 + (_287[_1037] * _1140.x);
            }
            float _1145 = _1035 - (4.0 * _1029.x);
            float _1146 = length(_1032);
            float3 _1153;
            if (_1146 > 9.9999999747524270787835121154785e-07)
            {
                _1153 = _1032 / float3(_1146);
            }
            else
            {
                _1153 = float3(0.0, 1.0, 0.0);
            }
            float3 _1155 = fast::normalize(float3(-0.62000000476837158203125, 0.7200000286102294921875, 0.319999992847442626953125));
            float _1160;
            _1160 = 0.0;
            float _1161;
            for (int _1163 = 0; _1163 < 3; _1160 = _1161, _1163++)
            {
                float3 _1171 = _876 + (_1153 * _288[_1163].x);
                float3 _1180 = abs(_1171 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _1193 = abs(float3(abs(_1171.x), _1171.y, abs(_1171.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _1206 = abs(_1171 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _1218 = precise::min(precise::min((length(precise::max(_1180, float3(0.0))) + precise::min(precise::max(_1180.x, precise::max(_1180.y, _1180.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1193, float3(0.0))) + precise::min(precise::max(_1193.x, precise::max(_1193.y, _1193.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1206, float3(0.0))) + precise::min(precise::max(_1206.x, precise::max(_1206.y, _1206.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _1221 = abs(_1171 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _1231 = (length(precise::max(_1221, float3(0.0))) + precise::min(precise::max(_1221.x, precise::max(_1221.y, _1221.z)), 0.0)) - 0.006000000052154064178466796875;
                float _1233 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _1240 = abs(_1171 - float3(0.0, 0.20000000298023223876953125 + (_1233 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1233, 0.20999999344348907470703125);
                float _1250 = (length(precise::max(_1240, float3(0.0))) + precise::min(precise::max(_1240.x, precise::max(_1240.y, _1240.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _1255;
                if (_1218 < 100000.0)
                {
                    float4 _1254;
                    _1254.x = _1218;
                    _1255 = _1254;
                }
                else
                {
                    _1255 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1261;
                if (_1231 < _1255.x)
                {
                    float4 _1260;
                    _1260.x = _1231;
                    _1261 = _1260;
                }
                else
                {
                    _1261 = _1255;
                }
                float4 _1267;
                if (_1250 < _1261.x)
                {
                    float4 _1266;
                    _1266.x = _1250;
                    _1267 = _1266;
                }
                else
                {
                    _1267 = _1261;
                }
                _1161 = _1160 + ((_288[_1163].x - _1267.x) * _288[_1163].y);
            }
            float _1276 = fast::clamp(1.0 - (2.599999904632568359375 * _1160), 0.2199999988079071044921875, 1.0);
            float3 _1278 = _876 + (_1153 * 0.014999999664723873138427734375);
            float _1281;
            float _1284;
            float _1400;
            float _1280 = 1.0;
            float _1283 = 0.0350000001490116119384765625;
            int _1285 = 0;
            for (;;)
            {
                if (_1285 < 12)
                {
                    float3 _1291 = _1278 + (_1155 * _1283);
                    float3 _1300 = abs(_1291 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                    float3 _1313 = abs(float3(abs(_1291.x), _1291.y, abs(_1291.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                    float3 _1326 = abs(_1291 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                    float _1338 = precise::min(precise::min((length(precise::max(_1300, float3(0.0))) + precise::min(precise::max(_1300.x, precise::max(_1300.y, _1300.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1313, float3(0.0))) + precise::min(precise::max(_1313.x, precise::max(_1313.y, _1313.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1326, float3(0.0))) + precise::min(precise::max(_1326.x, precise::max(_1326.y, _1326.z)), 0.0)) - 0.014999999664723873138427734375);
                    float3 _1341 = abs(_1291 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                    float _1351 = (length(precise::max(_1341, float3(0.0))) + precise::min(precise::max(_1341.x, precise::max(_1341.y, _1341.z)), 0.0)) - 0.006000000052154064178466796875;
                    float _1353 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                    float3 _1360 = abs(_1291 - float3(0.0, 0.20000000298023223876953125 + (_1353 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1353, 0.20999999344348907470703125);
                    float _1370 = (length(precise::max(_1360, float3(0.0))) + precise::min(precise::max(_1360.x, precise::max(_1360.y, _1360.z)), 0.0)) - 0.0280000008642673492431640625;
                    float4 _1375;
                    if (_1338 < 100000.0)
                    {
                        float4 _1374;
                        _1374.x = _1338;
                        _1375 = _1374;
                    }
                    else
                    {
                        _1375 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    float4 _1381;
                    if (_1351 < _1375.x)
                    {
                        float4 _1380;
                        _1380.x = _1351;
                        _1381 = _1380;
                    }
                    else
                    {
                        _1381 = _1375;
                    }
                    float4 _1387;
                    if (_1370 < _1381.x)
                    {
                        float4 _1386;
                        _1386.x = _1370;
                        _1387 = _1386;
                    }
                    else
                    {
                        _1387 = _1381;
                    }
                    _1281 = precise::min(_1280, (7.0 * _1387.x) / precise::max(_1283, 0.014999999664723873138427734375));
                    _1284 = _1283 + fast::clamp(_1387.x, 0.02999999932944774627685546875, 0.180000007152557373046875);
                    bool _1397;
                    if ((isunordered(_1281, 0.039999999105930328369140625) || _1281 >= 0.039999999105930328369140625))
                    {
                        _1397 = _1284 > 1.7000000476837158203125;
                    }
                    else
                    {
                        _1397 = true;
                    }
                    if (_1397)
                    {
                        _1400 = _1281;
                        break;
                    }
                    _1280 = _1281;
                    _1283 = _1284;
                    _1285++;
                    continue;
                }
                else
                {
                    _1400 = _1280;
                    break;
                }
            }
            float _1401 = fast::clamp(_1400, 0.23999999463558197021484375, 1.0);
            float _1403 = precise::max(dot(_1153, _1155), 0.0);
            float _1407 = fast::clamp(dot(_1153, -_460), 0.0, 1.0);
            float _1411 = fast::clamp(_1145 * 130.0, 0.0, 1.0);
            float _1413 = fast::clamp(_1145 * (-240.0000152587890625), 0.0, 1.0);
            float3 _1416 = mix(float3(dot(in.in_var_STOPS.xyz, float3(0.2989999949932098388671875, 0.58700001239776611328125, 0.114000000059604644775390625))), in.in_var_STOPS.xyz, float3(1.0499999523162841796875));
            float3 _1594;
            float _1595;
            float3 _1596;
            float _1597;
            if (_1029.y < 0.5)
            {
                _1594 = float3(0.0);
                _1595 = 0.2599999904632568359375;
                _1596 = (float3(0.16500000655651092529296875, 0.20499999821186065673828125, 0.2750000059604644775390625) + ((float3(0.20000000298023223876953125, 0.2700000107288360595703125, 0.37999999523162841796875) * _1411) * (0.4000000059604644775390625 + (0.60000002384185791015625 * _1403)))) * (1.0 - (0.449999988079071044921875 * _1413));
                _1597 = 0.579999983310699462890625;
            }
            else
            {
                float3 _1582;
                float _1583;
                float3 _1584;
                float _1585;
                if (_1029.y < 1.5)
                {
                    _1582 = float3(0.0);
                    _1583 = 0.100000001490116119384765625;
                    _1584 = mix(_1416 * float3(0.5, 0.519999980926513671875, 0.7200000286102294921875), _1416 * float3(0.959999978542327880859375, 1.0, 1.14999997615814208984375), float3(smoothstep(0.0500000007450580596923828125, 0.560000002384185791015625, _876.y)));
                    _1585 = 0.3400000035762786865234375;
                }
                else
                {
                    float3 _1572;
                    float _1573;
                    float3 _1574;
                    float _1575;
                    if (_1029.y < 2.5)
                    {
                        float3 _1568 = float3(powr(_1407, 1.4500000476837158203125) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1403)));
                        _1572 = mix(float3(0.7200000286102294921875, 0.4199999868869781494140625, 0.039999999105930328369140625), float3(1.17999994754791259765625, 1.0499999523162841796875, 0.62000000476837158203125), _1568) * 0.7799999713897705078125;
                        _1573 = 0.039999999105930328369140625;
                        _1574 = mix(float3(0.949999988079071044921875, 0.62000000476837158203125, 0.0599999986588954925537109375), float3(1.0, 0.959999978542327880859375, 0.7400000095367431640625), _1568);
                        _1575 = 0.23999999463558197021484375;
                    }
                    else
                    {
                        float3 _1560;
                        float _1561;
                        float3 _1562;
                        float _1563;
                        if (_1029.y < 3.5)
                        {
                            float3 _1556 = float3(powr(_1407, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1403)));
                            _1560 = mix(float3(0.0500000007450580596923828125, 0.680000007152557373046875, 0.89999997615814208984375), float3(0.920000016689300537109375, 1.14999997615814208984375, 1.17999994754791259765625), _1556) * 0.85000002384185791015625;
                            _1561 = 0.0599999986588954925537109375;
                            _1562 = mix(float3(0.039999999105930328369140625, 0.7400000095367431640625, 0.939999997615814208984375), float3(0.819999992847442626953125, 1.0, 1.0), _1556);
                            _1563 = 0.180000007152557373046875;
                        }
                        else
                        {
                            float3 _1548;
                            float _1549;
                            float3 _1550;
                            float _1551;
                            if (_1029.y < 4.5)
                            {
                                _1548 = float3(0.0);
                                _1549 = 0.7200000286102294921875;
                                _1550 = (float3(0.4199999868869781494140625, 0.4900000095367431640625, 0.579999983310699462890625) + (float3(0.1599999964237213134765625, 0.20000000298023223876953125, 0.2599999904632568359375) * _1411)) * (1.0 - (0.4199999868869781494140625 * _1413));
                                _1551 = 0.36000001430511474609375;
                            }
                            else
                            {
                                float3 _1539;
                                float _1540;
                                float3 _1541;
                                float _1542;
                                if (_1029.y < 5.5)
                                {
                                    float3 _1537 = mix(float3(0.7599999904632568359375, 0.14000000059604644775390625, 0.920000016689300537109375), float3(1.0, 0.699999988079071044921875, 1.0), float3(powr(_1407, 1.35000002384185791015625)));
                                    _1539 = _1537 * 0.85000002384185791015625;
                                    _1540 = 0.0500000007450580596923828125;
                                    _1541 = _1537;
                                    _1542 = 0.2199999988079071044921875;
                                }
                                else
                                {
                                    float3 _1531;
                                    float _1532;
                                    float3 _1533;
                                    float _1534;
                                    if (_1029.y < 6.5)
                                    {
                                        float3 _1529 = mix(float3(0.07999999821186065673828125, 0.800000011920928955078125, 0.36000001430511474609375), float3(0.7599999904632568359375, 1.0, 0.86000001430511474609375), float3(powr(_1407, 1.35000002384185791015625)));
                                        _1531 = _1529 * 0.89999997615814208984375;
                                        _1532 = 0.0500000007450580596923828125;
                                        _1533 = _1529;
                                        _1534 = 0.20000000298023223876953125;
                                    }
                                    else
                                    {
                                        float3 _1523;
                                        float _1524;
                                        float3 _1525;
                                        float _1526;
                                        if (_1029.y < 7.5)
                                        {
                                            float3 _1519 = float3(powr(_1407, 1.35000002384185791015625));
                                            _1523 = mix(float3(0.85000002384185791015625, 0.2599999904632568359375, 0.0199999995529651641845703125), float3(1.14999997615814208984375, 0.680000007152557373046875, 0.20000000298023223876953125), _1519) * 0.85000002384185791015625;
                                            _1524 = 0.2800000011920928955078125;
                                            _1525 = mix(float3(0.949999988079071044921875, 0.319999992847442626953125, 0.039999999105930328369140625), float3(1.0, 0.819999992847442626953125, 0.4199999868869781494140625), _1519);
                                            _1526 = 0.23999999463558197021484375;
                                        }
                                        else
                                        {
                                            float3 _1514;
                                            float _1515;
                                            float3 _1516;
                                            float _1517;
                                            if (_1029.y < 8.5)
                                            {
                                                _1514 = float3(0.0);
                                                _1515 = 0.0500000007450580596923828125;
                                                _1516 = (float3(0.10999999940395355224609375, 0.104999996721744537353515625, 0.10999999940395355224609375) + (float3(0.07999999821186065673828125, 0.07500000298023223876953125, 0.07999999821186065673828125) * _1411)) * (1.0 - (0.3499999940395355224609375 * _1413));
                                                _1517 = 0.89999997615814208984375;
                                            }
                                            else
                                            {
                                                float3 _1505;
                                                float _1506;
                                                float3 _1507;
                                                float _1508;
                                                if (_1029.y < 9.5)
                                                {
                                                    float3 _1503 = mix(in.in_var_STOPS.xyz * 0.550000011920928955078125, fast::clamp((in.in_var_STOPS.xyz * 1.14999997615814208984375) + float3(0.119999997317790985107421875), float3(0.0), float3(1.0)), float3(powr(_1407, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1403))));
                                                    _1505 = _1503 * 0.75;
                                                    _1506 = 0.0500000007450580596923828125;
                                                    _1507 = _1503;
                                                    _1508 = 0.2199999988079071044921875;
                                                }
                                                else
                                                {
                                                    float3 _1490;
                                                    float _1491;
                                                    float3 _1492;
                                                    float _1493;
                                                    if (_1029.y < 10.5)
                                                    {
                                                        float3 _1488 = mix(in.in_var_STOPS.xyz * 0.75, fast::clamp((in.in_var_STOPS.xyz * 0.60000002384185791015625) + float3(0.4199999868869781494140625), float3(0.0), float3(1.0)), float3(powr(_1407, 1.2000000476837158203125) * (0.5 + (0.5 * _1403))));
                                                        _1490 = _1488 * 0.60000002384185791015625;
                                                        _1491 = 0.039999999105930328369140625;
                                                        _1492 = _1488;
                                                        _1493 = 0.1599999964237213134765625;
                                                    }
                                                    else
                                                    {
                                                        bool _1462 = _1029.y < 11.5;
                                                        float3 _1475;
                                                        float3 _1476;
                                                        if (_1462)
                                                        {
                                                            float3 _1474 = in.in_var_STOPS.xyz * 0.5;
                                                            _1475 = _1474;
                                                            _1476 = _1474;
                                                        }
                                                        else
                                                        {
                                                            float3 _1470 = float3(powr(_1407, 2.2000000476837158203125) * (0.5 + (0.5 * _1403)));
                                                            _1475 = mix(float3(0.550000011920928955078125, 0.00999999977648258209228515625, 0.0500000007450580596923828125), float3(1.14999997615814208984375, 0.180000007152557373046875, 0.2199999988079071044921875), _1470) * 0.800000011920928955078125;
                                                            _1476 = mix(float3(0.4199999868869781494140625, 0.00999999977648258209228515625, 0.0500000007450580596923828125), float3(0.949999988079071044921875, 0.1599999964237213134765625, 0.20000000298023223876953125), _1470);
                                                        }
                                                        _1490 = _1475;
                                                        _1491 = _1462 ? 0.0 : 0.0500000007450580596923828125;
                                                        _1492 = _1476;
                                                        _1493 = _1462 ? 0.300000011920928955078125 : 0.180000007152557373046875;
                                                    }
                                                    _1505 = _1490;
                                                    _1506 = _1491;
                                                    _1507 = _1492;
                                                    _1508 = _1493;
                                                }
                                                _1514 = _1505;
                                                _1515 = _1506;
                                                _1516 = _1507;
                                                _1517 = _1508;
                                            }
                                            _1523 = _1514;
                                            _1524 = _1515;
                                            _1525 = _1516;
                                            _1526 = _1517;
                                        }
                                        _1531 = _1523;
                                        _1532 = _1524;
                                        _1533 = _1525;
                                        _1534 = _1526;
                                    }
                                    _1539 = _1531;
                                    _1540 = _1532;
                                    _1541 = _1533;
                                    _1542 = _1534;
                                }
                                _1548 = _1539;
                                _1549 = _1540;
                                _1550 = _1541;
                                _1551 = _1542;
                            }
                            _1560 = _1548;
                            _1561 = _1549;
                            _1562 = _1550;
                            _1563 = _1551;
                        }
                        _1572 = _1560;
                        _1573 = _1561;
                        _1574 = _1562;
                        _1575 = _1563;
                    }
                    _1582 = _1572;
                    _1583 = _1573;
                    _1584 = _1574;
                    _1585 = _1575;
                }
                _1594 = _1582;
                _1595 = _1583;
                _1596 = _1584;
                _1597 = _1585;
            }
            bool _1626 = (isunordered(_1029.y, 1.5) || _1029.y >= 1.5);
            bool _1634;
            if (_1626)
            {
                bool _1633;
                if (_1029.y > 3.5)
                {
                    _1633 = _1029.y < 4.5;
                }
                else
                {
                    _1633 = false;
                }
                _1634 = _1633;
            }
            else
            {
                _1634 = true;
            }
            bool _1639;
            if (!_1634)
            {
                _1639 = _1029.y > 7.5;
            }
            else
            {
                _1639 = true;
            }
            float3 _1655;
            if (_1639)
            {
                _1655 = (float3(1.0, 0.7400000095367431640625, 0.14000000059604644775390625) * (exp(precise::max(_1029.z, 0.0) * (-11.5)) * 0.1599999964237213134765625)) + (float3(0.07999999821186065673828125, 0.86000001430511474609375, 1.0) * (exp(precise::max(_1029.w, 0.0) * (-11.5)) * 0.1599999964237213134765625));
            }
            else
            {
                _1655 = float3(0.0);
            }
            bool _1663;
            if (_1626)
            {
                bool _1662;
                if (_1029.y > 3.5)
                {
                    _1662 = _1029.y < 4.5;
                }
                else
                {
                    _1662 = false;
                }
                _1663 = _1662;
            }
            else
            {
                _1663 = true;
            }
            float3 _1679;
            if (_1663)
            {
                float _1666 = 1.32000005245208740234375 / _463;
                _1679 = _1594 + ((float3(1.0, 0.839999973773956298828125, 0.2800000011920928955078125) * (smoothstep(_1666, 0.0, precise::max(_1029.z, 0.0)) * 0.550000011920928955078125)) + (float3(0.20000000298023223876953125, 0.939999997615814208984375, 1.0) * (smoothstep(_1666, 0.0, precise::max(_1029.w, 0.0)) * 0.60000002384185791015625)));
            }
            else
            {
                _1679 = _1594;
            }
            float3 _1699 = ((((((_1596 * (1.0 - (_1595 * 0.4000000059604644775390625))) * ((((mix(float3(0.07999999821186065673828125, 0.10999999940395355224609375, 0.17000000178813934326171875), float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875), float3((_1153.y * 0.5) + 0.5)) * 0.4799999892711639404296875) * _1276) + (float3(0.36000001430511474609375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((0.3400000035762786865234375 * precise::max(dot(_1153, fast::normalize(float3(0.7200000286102294921875, 0.37999999523162841796875, -0.550000011920928955078125))), 0.0)) * _1276))) + (float3(1.0, 0.959999978542327880859375, 0.89999997615814208984375) * (((1.2799999713897705078125 * _1403) * _1401) * _1276)))) + (((mix(float3(0.039999999105930328369140625), _1596, float3(_1595)) * powr(precise::max(dot(_1153, fast::normalize(_1155 - _460)), 0.0), mix(80.0, 12.0, _1597))) * (1.35000002384185791015625 - _1597)) * _1401)) + (float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((powr(precise::max(1.0 - _1407, 0.0), 3.2000000476837158203125) * (0.2800000011920928955078125 * (1.0 - (_1597 * 0.449999988079071044921875)))) * (0.449999988079071044921875 + (0.550000011920928955078125 * precise::max(_1153.y, 0.0)))))) + _1655) + _1679) * mix(0.7200000286102294921875, 1.0, smoothstep(0.0, 0.1500000059604644775390625, _876.y));
            float _1710 = 1.0 - _666;
            _1721 = float4(fast::clamp((fast::clamp((_1699 * ((_1699 * 2.5099999904632568359375) + float3(0.02999999932944774627685546875))) / ((_1699 * ((_1699 * 2.4300000667572021484375) + float3(0.589999973773956298828125))) + float3(0.14000000059604644775390625)), float3(0.0), float3(1.0)) * _666) + (_873 * _1710), float3(0.0), float3(1.0)), fast::clamp(_666 + (_872 * _1710), 0.0, 1.0));
            break;
        } while(false);
        float4 _1724 = _1721 * (in.in_var_COLOR0.w * _419);
        uint _1726 = in.in_var_MODE.x >> 8u;
        if (_1726 == 0u)
        {
            _2428 = _1724;
            break;
        }
        float4 _2427;
        do
        {
            if (_1726 == 1u)
            {
                _2427 = float4(0.0, 0.0, 0.0, _419);
                break;
            }
            bool _1740;
            if (_1726 != 6u)
            {
                _1740 = _1726 == 14u;
            }
            else
            {
                _1740 = true;
            }
            if (_1740)
            {
                _2427 = float4(_419) - _1724;
                break;
            }
            bool _1745 = _1726 == 2u;
            bool _1750;
            if (!_1745)
            {
                _1750 = _1726 == 5u;
            }
            else
            {
                _1750 = true;
            }
            bool _1755;
            if (!_1750)
            {
                _1755 = _1726 == 7u;
            }
            else
            {
                _1755 = true;
            }
            bool _1760;
            if (!_1755)
            {
                _1760 = _1726 == 10u;
            }
            else
            {
                _1760 = true;
            }
            bool _1765;
            if (!_1760)
            {
                _1765 = _1726 >= 15u;
            }
            else
            {
                _1765 = true;
            }
            if (_1765)
            {
                float4 _2426;
                do
                {
                    float4 _1778 = gowakuBackdrop.read(uint2(int3(int2(floor(gl_FragCoord.xy)), 0).xy), 0);
                    float4 _1780 = _1778 * (1.0 - _419);
                    if (_1745)
                    {
                        _2426 = _1724 + _1780;
                        break;
                    }
                    if (_1726 == 5u)
                    {
                        _2426 = (_1724 * _1778.w) + _1780;
                        break;
                    }
                    if (_1726 == 7u)
                    {
                        _2426 = (_1724 * (1.0 - _1778.w)) + _1780;
                        break;
                    }
                    if (_1726 == 10u)
                    {
                        _2426 = ((_1724 * (1.0 - _1778.w)) + (_1778 * _1724.w)) + _1780;
                        break;
                    }
                    float _1807 = _1724.w;
                    if (_1807 <= 0.0)
                    {
                        _2426 = float4(0.0);
                        break;
                    }
                    float3 _1814 = fast::clamp(_1724.xyz / float3(_1807), float3(0.0), float3(1.0));
                    float _1815 = _1778.w;
                    float3 _1824;
                    if (_1815 > 0.0)
                    {
                        _1824 = fast::clamp(_1778.xyz / float3(_1815), float3(0.0), float3(1.0));
                    }
                    else
                    {
                        _1824 = float3(0.0);
                    }
                    float3 _2417;
                    do
                    {
                        if (_1726 == 15u)
                        {
                            _2417 = _1824 * _1814;
                            break;
                        }
                        if (_1726 == 16u)
                        {
                            float _1836 = _1814.x;
                            float _1849;
                            if (_1824.x <= 0.5)
                            {
                                _1849 = (_1836 * 2.0) * _1824.x;
                            }
                            else
                            {
                                float _1843 = (2.0 * _1824.x) - 1.0;
                                _1849 = (_1836 + _1843) - (_1836 * _1843);
                            }
                            float _1850 = _1814.y;
                            float _1863;
                            if (_1824.y <= 0.5)
                            {
                                _1863 = (_1850 * 2.0) * _1824.y;
                            }
                            else
                            {
                                float _1857 = (2.0 * _1824.y) - 1.0;
                                _1863 = (_1850 + _1857) - (_1850 * _1857);
                            }
                            float _1864 = _1814.z;
                            float _1877;
                            if (_1824.z <= 0.5)
                            {
                                _1877 = (_1864 * 2.0) * _1824.z;
                            }
                            else
                            {
                                float _1871 = (2.0 * _1824.z) - 1.0;
                                _1877 = (_1864 + _1871) - (_1864 * _1871);
                            }
                            _2417 = float3(_1849, _1863, _1877);
                            break;
                        }
                        if (_1726 == 17u)
                        {
                            _2417 = precise::min(_1824, _1814);
                            break;
                        }
                        if (_1726 == 18u)
                        {
                            _2417 = precise::max(_1824, _1814);
                            break;
                        }
                        if (_1726 == 19u)
                        {
                            float _1891 = _1814.x;
                            float _1905;
                            do
                            {
                                if (_1824.x <= 0.0)
                                {
                                    _1905 = 0.0;
                                    break;
                                }
                                float _1904;
                                if (_1891 >= 1.0)
                                {
                                    _1904 = 1.0;
                                }
                                else
                                {
                                    _1904 = precise::min(1.0, _1824.x / (1.0 - _1891));
                                }
                                _1905 = _1904;
                                break;
                            } while(false);
                            float _1907 = _1814.y;
                            float _1921;
                            do
                            {
                                if (_1824.y <= 0.0)
                                {
                                    _1921 = 0.0;
                                    break;
                                }
                                float _1920;
                                if (_1907 >= 1.0)
                                {
                                    _1920 = 1.0;
                                }
                                else
                                {
                                    _1920 = precise::min(1.0, _1824.y / (1.0 - _1907));
                                }
                                _1921 = _1920;
                                break;
                            } while(false);
                            float _1923 = _1814.z;
                            float _1937;
                            do
                            {
                                if (_1824.z <= 0.0)
                                {
                                    _1937 = 0.0;
                                    break;
                                }
                                float _1936;
                                if (_1923 >= 1.0)
                                {
                                    _1936 = 1.0;
                                }
                                else
                                {
                                    _1936 = precise::min(1.0, _1824.z / (1.0 - _1923));
                                }
                                _1937 = _1936;
                                break;
                            } while(false);
                            _2417 = float3(_1905, _1921, _1937);
                            break;
                        }
                        if (_1726 == 20u)
                        {
                            float _1943 = _1814.x;
                            float _1958;
                            do
                            {
                                if (_1824.x >= 1.0)
                                {
                                    _1958 = 1.0;
                                    break;
                                }
                                float _1957;
                                if (_1943 <= 0.0)
                                {
                                    _1957 = 0.0;
                                }
                                else
                                {
                                    _1957 = 1.0 - precise::min(1.0, (1.0 - _1824.x) / _1943);
                                }
                                _1958 = _1957;
                                break;
                            } while(false);
                            float _1960 = _1814.y;
                            float _1975;
                            do
                            {
                                if (_1824.y >= 1.0)
                                {
                                    _1975 = 1.0;
                                    break;
                                }
                                float _1974;
                                if (_1960 <= 0.0)
                                {
                                    _1974 = 0.0;
                                }
                                else
                                {
                                    _1974 = 1.0 - precise::min(1.0, (1.0 - _1824.y) / _1960);
                                }
                                _1975 = _1974;
                                break;
                            } while(false);
                            float _1977 = _1814.z;
                            float _1992;
                            do
                            {
                                if (_1824.z >= 1.0)
                                {
                                    _1992 = 1.0;
                                    break;
                                }
                                float _1991;
                                if (_1977 <= 0.0)
                                {
                                    _1991 = 0.0;
                                }
                                else
                                {
                                    _1991 = 1.0 - precise::min(1.0, (1.0 - _1824.z) / _1977);
                                }
                                _1992 = _1991;
                                break;
                            } while(false);
                            _2417 = float3(_1958, _1975, _1992);
                            break;
                        }
                        if (_1726 == 21u)
                        {
                            float _1998 = _1814.x;
                            float _2010;
                            if (_1998 <= 0.5)
                            {
                                _2010 = (_1824.x * 2.0) * _1998;
                            }
                            else
                            {
                                float _2004 = (2.0 * _1998) - 1.0;
                                _2010 = (_1824.x + _2004) - (_1824.x * _2004);
                            }
                            float _2012 = _1814.y;
                            float _2024;
                            if (_2012 <= 0.5)
                            {
                                _2024 = (_1824.y * 2.0) * _2012;
                            }
                            else
                            {
                                float _2018 = (2.0 * _2012) - 1.0;
                                _2024 = (_1824.y + _2018) - (_1824.y * _2018);
                            }
                            float _2026 = _1814.z;
                            float _2038;
                            if (_2026 <= 0.5)
                            {
                                _2038 = (_1824.z * 2.0) * _2026;
                            }
                            else
                            {
                                float _2032 = (2.0 * _2026) - 1.0;
                                _2038 = (_1824.z + _2032) - (_1824.z * _2032);
                            }
                            _2417 = float3(_2010, _2024, _2038);
                            break;
                        }
                        if (_1726 == 22u)
                        {
                            float _2044 = _1814.x;
                            float _2072;
                            do
                            {
                                if (_2044 <= 0.5)
                                {
                                    _2072 = _1824.x - (((1.0 - (2.0 * _2044)) * _1824.x) * (1.0 - _1824.x));
                                    break;
                                }
                                float _2066;
                                if (_1824.x <= 0.25)
                                {
                                    _2066 = ((((16.0 * _1824.x) - 12.0) * _1824.x) + 4.0) * _1824.x;
                                }
                                else
                                {
                                    _2066 = sqrt(_1824.x);
                                }
                                _2072 = _1824.x + (((2.0 * _2044) - 1.0) * (_2066 - _1824.x));
                                break;
                            } while(false);
                            float _2074 = _1814.y;
                            float _2102;
                            do
                            {
                                if (_2074 <= 0.5)
                                {
                                    _2102 = _1824.y - (((1.0 - (2.0 * _2074)) * _1824.y) * (1.0 - _1824.y));
                                    break;
                                }
                                float _2096;
                                if (_1824.y <= 0.25)
                                {
                                    _2096 = ((((16.0 * _1824.y) - 12.0) * _1824.y) + 4.0) * _1824.y;
                                }
                                else
                                {
                                    _2096 = sqrt(_1824.y);
                                }
                                _2102 = _1824.y + (((2.0 * _2074) - 1.0) * (_2096 - _1824.y));
                                break;
                            } while(false);
                            float _2104 = _1814.z;
                            float _2132;
                            do
                            {
                                if (_2104 <= 0.5)
                                {
                                    _2132 = _1824.z - (((1.0 - (2.0 * _2104)) * _1824.z) * (1.0 - _1824.z));
                                    break;
                                }
                                float _2126;
                                if (_1824.z <= 0.25)
                                {
                                    _2126 = ((((16.0 * _1824.z) - 12.0) * _1824.z) + 4.0) * _1824.z;
                                }
                                else
                                {
                                    _2126 = sqrt(_1824.z);
                                }
                                _2132 = _1824.z + (((2.0 * _2104) - 1.0) * (_2126 - _1824.z));
                                break;
                            } while(false);
                            _2417 = float3(_2072, _2102, _2132);
                            break;
                        }
                        if (_1726 == 23u)
                        {
                            _2417 = abs(_1824 - _1814);
                            break;
                        }
                        if (_1726 == 24u)
                        {
                            _2417 = (_1824 + _1814) - ((_1824 * 2.0) * _1814);
                            break;
                        }
                        if (_1726 == 25u)
                        {
                            float _2157 = _1814.x;
                            float _2158 = _1814.y;
                            float _2160 = _1814.z;
                            float _2161 = precise::min(precise::min(_2157, _2158), _2160);
                            float _2163 = precise::max(precise::max(_2157, _2158), _2160);
                            float3 _2174;
                            if (_2163 > _2161)
                            {
                                _2174 = ((_1814 - float3(_2161)) * (precise::max(precise::max(_1824.x, _1824.y), _1824.z) - precise::min(precise::min(_1824.x, _1824.y), _1824.z))) / float3(_2163 - _2161);
                            }
                            else
                            {
                                _2174 = float3(0.0);
                            }
                            float3 _2190 = _2174 + float3((((0.300000011920928955078125 * _1824.x) + (0.589999973773956298828125 * _1824.y)) + (0.10999999940395355224609375 * _1824.z)) - (((0.300000011920928955078125 * _2174.x) + (0.589999973773956298828125 * _2174.y)) + (0.10999999940395355224609375 * _2174.z)));
                            float _2191 = _2190.x;
                            float _2193 = _2190.y;
                            float _2196 = _2190.z;
                            float _2198 = ((0.300000011920928955078125 * _2191) + (0.589999973773956298828125 * _2193)) + (0.10999999940395355224609375 * _2196);
                            float _2200 = precise::min(precise::min(_2191, _2193), _2196);
                            float _2202 = precise::max(precise::max(_2191, _2193), _2196);
                            float3 _2213;
                            if (_2200 < 0.0)
                            {
                                float3 _2206 = float3(_2198);
                                _2213 = _2206 + (((_2190 - _2206) * _2198) / float3(_2198 - _2200));
                            }
                            else
                            {
                                _2213 = _2190;
                            }
                            float3 _2225;
                            if (_2202 > 1.0)
                            {
                                float3 _2217 = float3(_2198);
                                _2225 = _2217 + (((_2213 - _2217) * (1.0 - _2198)) / float3(_2202 - _2198));
                            }
                            else
                            {
                                _2225 = _2213;
                            }
                            _2417 = _2225;
                            break;
                        }
                        if (_1726 == 26u)
                        {
                            float _2229 = _1814.x;
                            float _2230 = _1814.y;
                            float _2232 = _1814.z;
                            float _2241 = precise::min(precise::min(_1824.x, _1824.y), _1824.z);
                            float _2243 = precise::max(precise::max(_1824.x, _1824.y), _1824.z);
                            float3 _2254;
                            if (_2243 > _2241)
                            {
                                _2254 = ((_1824 - float3(_2241)) * (precise::max(precise::max(_2229, _2230), _2232) - precise::min(precise::min(_2229, _2230), _2232))) / float3(_2243 - _2241);
                            }
                            else
                            {
                                _2254 = float3(0.0);
                            }
                            float3 _2270 = _2254 + float3((((0.300000011920928955078125 * _1824.x) + (0.589999973773956298828125 * _1824.y)) + (0.10999999940395355224609375 * _1824.z)) - (((0.300000011920928955078125 * _2254.x) + (0.589999973773956298828125 * _2254.y)) + (0.10999999940395355224609375 * _2254.z)));
                            float _2271 = _2270.x;
                            float _2273 = _2270.y;
                            float _2276 = _2270.z;
                            float _2278 = ((0.300000011920928955078125 * _2271) + (0.589999973773956298828125 * _2273)) + (0.10999999940395355224609375 * _2276);
                            float _2280 = precise::min(precise::min(_2271, _2273), _2276);
                            float _2282 = precise::max(precise::max(_2271, _2273), _2276);
                            float3 _2293;
                            if (_2280 < 0.0)
                            {
                                float3 _2286 = float3(_2278);
                                _2293 = _2286 + (((_2270 - _2286) * _2278) / float3(_2278 - _2280));
                            }
                            else
                            {
                                _2293 = _2270;
                            }
                            float3 _2305;
                            if (_2282 > 1.0)
                            {
                                float3 _2297 = float3(_2278);
                                _2305 = _2297 + (((_2293 - _2297) * (1.0 - _2278)) / float3(_2282 - _2278));
                            }
                            else
                            {
                                _2305 = _2293;
                            }
                            _2417 = _2305;
                            break;
                        }
                        if (_1726 == 27u)
                        {
                            float3 _2327 = _1814 + float3((((0.300000011920928955078125 * _1824.x) + (0.589999973773956298828125 * _1824.y)) + (0.10999999940395355224609375 * _1824.z)) - (((0.300000011920928955078125 * _1814.x) + (0.589999973773956298828125 * _1814.y)) + (0.10999999940395355224609375 * _1814.z)));
                            float _2328 = _2327.x;
                            float _2330 = _2327.y;
                            float _2333 = _2327.z;
                            float _2335 = ((0.300000011920928955078125 * _2328) + (0.589999973773956298828125 * _2330)) + (0.10999999940395355224609375 * _2333);
                            float _2337 = precise::min(precise::min(_2328, _2330), _2333);
                            float _2339 = precise::max(precise::max(_2328, _2330), _2333);
                            float3 _2350;
                            if (_2337 < 0.0)
                            {
                                float3 _2343 = float3(_2335);
                                _2350 = _2343 + (((_2327 - _2343) * _2335) / float3(_2335 - _2337));
                            }
                            else
                            {
                                _2350 = _2327;
                            }
                            float3 _2362;
                            if (_2339 > 1.0)
                            {
                                float3 _2354 = float3(_2335);
                                _2362 = _2354 + (((_2350 - _2354) * (1.0 - _2335)) / float3(_2339 - _2335));
                            }
                            else
                            {
                                _2362 = _2350;
                            }
                            _2417 = _2362;
                            break;
                        }
                        float3 _2381 = _1824 + float3((((0.300000011920928955078125 * _1814.x) + (0.589999973773956298828125 * _1814.y)) + (0.10999999940395355224609375 * _1814.z)) - (((0.300000011920928955078125 * _1824.x) + (0.589999973773956298828125 * _1824.y)) + (0.10999999940395355224609375 * _1824.z)));
                        float _2382 = _2381.x;
                        float _2384 = _2381.y;
                        float _2387 = _2381.z;
                        float _2389 = ((0.300000011920928955078125 * _2382) + (0.589999973773956298828125 * _2384)) + (0.10999999940395355224609375 * _2387);
                        float _2391 = precise::min(precise::min(_2382, _2384), _2387);
                        float _2393 = precise::max(precise::max(_2382, _2384), _2387);
                        float3 _2404;
                        if (_2391 < 0.0)
                        {
                            float3 _2397 = float3(_2389);
                            _2404 = _2397 + (((_2381 - _2397) * _2389) / float3(_2389 - _2391));
                        }
                        else
                        {
                            _2404 = _2381;
                        }
                        float3 _2416;
                        if (_2393 > 1.0)
                        {
                            float3 _2408 = float3(_2389);
                            _2416 = _2408 + (((_2404 - _2408) * (1.0 - _2389)) / float3(_2393 - _2389));
                        }
                        else
                        {
                            _2416 = _2404;
                        }
                        _2417 = _2416;
                        break;
                    } while(false);
                    _2426 = float4(((_1814 * (1.0 - _1815)) + (fast::clamp(_2417, float3(0.0), float3(1.0)) * _1815)) * _1807, _1807);
                    break;
                } while(false);
                _2427 = _2426;
                break;
            }
            _2427 = _1724;
            break;
        } while(false);
        _2428 = _2427;
        break;
    } while(false);
    out.out_var_SV_Target = _2428;
    return out;
}

