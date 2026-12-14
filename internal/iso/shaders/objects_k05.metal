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

constant float4 _294 = {};

constant spvUnsafeArray<float3, 4> _281 = spvUnsafeArray<float3, 4>({ float3(0.004999999888241291046142578125, -0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, -0.004999999888241291046142578125, 0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, 0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(0.004999999888241291046142578125) });
constant spvUnsafeArray<float2, 3> _282 = spvUnsafeArray<float2, 3>({ float2(0.0500000007450580596923828125, 1.0), float2(0.14000000059604644775390625, 0.64999997615814208984375), float2(0.300000011920928955078125, 0.3499999940395355224609375) });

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
    float4 _2388;
    do
    {
        float _314 = (in.in_var_PARAMS.y > 0.0) ? in.in_var_PARAMS.y : 1.0;
        float _413;
        float2 _414;
        if (any(in.in_var_TRANSFORM0 != float4(0.0)))
        {
            float2 _332 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_TRANSFORM1;
            float _334 = _332.x;
            float _337 = _332.y;
            float _348 = (in.in_var_TRANSFORM0.x * in.in_var_TRANSFORM0.w) - (in.in_var_TRANSFORM0.y * in.in_var_TRANSFORM0.z);
            float2 _355 = in.in_var_RECT.zw * 0.5;
            float2 _357 = (in.in_var_LOGICAL - in.in_var_RECT.xy) - _355;
            float2 _359 = abs(_357) - _355;
            float _360 = _359.x;
            float _361 = _359.y;
            bool _374;
            if (_360 > 0.0)
            {
                _374 = _361 > 0.0;
            }
            else
            {
                _374 = false;
            }
            float2 _378;
            if (_374)
            {
                _378 = fast::normalize(_359);
            }
            else
            {
                _378 = select(float2(0.0, 1.0), float2(1.0, 0.0), bool2(_360 > _361));
            }
            float _387;
            if (_357.x < 0.0)
            {
                _387 = -_378.x;
            }
            else
            {
                _387 = _378.x;
            }
            float _396;
            if (_357.y < 0.0)
            {
                _396 = -_378.y;
            }
            else
            {
                _396 = _378.y;
            }
            float2 _397 = float2(_387, _396);
            _413 = fast::clamp(0.5 - ((precise::min(precise::max(_360, _361), 0.0) + length(precise::max(_359, float2(0.0)))) / precise::max(length(float2(dot(_397, float2(in.in_var_TRANSFORM0.w, -in.in_var_TRANSFORM0.y)), dot(_397, float2(-in.in_var_TRANSFORM0.z, in.in_var_TRANSFORM0.x)))) / (abs(_348) * GowakuFrame.gowakuScale), 9.9999999600419720025001879548654e-13)), 0.0, 1.0);
            _414 = fast::clamp((float2((in.in_var_TRANSFORM0.w * _334) - (in.in_var_TRANSFORM0.z * _337), (in.in_var_TRANSFORM0.x * _337) - (in.in_var_TRANSFORM0.y * _334)) / float2(_348)) - in.in_var_RECT.xy, float2(0.0), in.in_var_RECT.zw);
        }
        else
        {
            _413 = 1.0;
            _414 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_RECT.xy;
        }
        float2 _416 = _414 / float2(_314);
        float4 _1681;
        do
        {
            float _429 = precise::max(in.in_var_GRADIENT1.z, 1.0);
            float3 _440 = ((float3(1.0, 0.0, 0.0) * ((_416.x - in.in_var_GRADIENT1.x) / _429)) + (float3(0.0, 0.866025388240814208984375, -0.5) * ((-(_416.y - in.in_var_GRADIENT1.y)) / _429))) - float3(0.0, -1.7999999523162841796875, -3.1176912784576416015625);
            float _441 = _440.x;
            float _443 = _440.z;
            float _446 = _440.y;
            float3 _451 = float3((_441 * in.in_var_RADII.y) + (_443 * in.in_var_RADII.z), _446, ((-_441) * in.in_var_RADII.z) + (_443 * in.in_var_RADII.y));
            float3 _454 = float3((-0.866025388240814208984375) * in.in_var_RADII.z, -0.5, (-0.866025388240814208984375) * in.in_var_RADII.y);
            float _457 = precise::max(_429 * precise::max(GowakuFrame.gowakuScale * _314, 1.0), 1.0);
            float4 _471;
            _471 = float4(10.0, -1.0, 10.0, 10.0);
            float _461;
            float _464;
            float _466;
            float _468;
            float _474;
            float4 _472;
            float4 _632;
            float _633;
            float _634;
            float _635;
            bool _636;
            float _637;
            float _638;
            float _460 = 10.0;
            float _463 = 10.0;
            float _465 = 10.0;
            float _467 = 0.0;
            int _469 = 0;
            float _473 = 0.0;
            for (;;)
            {
                if (_469 < 44)
                {
                    float3 _479 = _451 + (_454 * _467);
                    float3 _488 = abs(_479 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                    float3 _501 = abs(float3(abs(_479.x), _479.y, abs(_479.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                    float3 _514 = abs(_479 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                    float _526 = precise::min(precise::min((length(precise::max(_488, float3(0.0))) + precise::min(precise::max(_488.x, precise::max(_488.y, _488.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_501, float3(0.0))) + precise::min(precise::max(_501.x, precise::max(_501.y, _501.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_514, float3(0.0))) + precise::min(precise::max(_514.x, precise::max(_514.y, _514.z)), 0.0)) - 0.014999999664723873138427734375);
                    float3 _529 = abs(_479 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                    float _539 = (length(precise::max(_529, float3(0.0))) + precise::min(precise::max(_529.x, precise::max(_529.y, _529.z)), 0.0)) - 0.006000000052154064178466796875;
                    float _541 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                    float3 _548 = abs(_479 - float3(0.0, 0.20000000298023223876953125 + (_541 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _541, 0.20999999344348907470703125);
                    float _558 = (length(precise::max(_548, float3(0.0))) + precise::min(precise::max(_548.x, precise::max(_548.y, _548.z)), 0.0)) - 0.0280000008642673492431640625;
                    float4 _564;
                    if (_526 < 100000.0)
                    {
                        float4 _562 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        _562.x = _526;
                        _562.y = 0.0;
                        _564 = _562;
                    }
                    else
                    {
                        _564 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    float4 _571;
                    if (_539 < _564.x)
                    {
                        float4 _569 = _564;
                        _569.x = _539;
                        _569.y = 3.0;
                        _571 = _569;
                    }
                    else
                    {
                        _571 = _564;
                    }
                    float4 _574 = _571;
                    _574.w = precise::min(_571.w, _539);
                    bool _575 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                    float4 _583;
                    if (_558 < _571.x)
                    {
                        float4 _581 = _574;
                        _581.x = _558;
                        _581.y = _575 ? 2.0 : 4.0;
                        _583 = _581;
                    }
                    else
                    {
                        _583 = _574;
                    }
                    bool _584 = true;
                    bool _585 = true;
                    bool _590;
                    if (true)
                    {
                        bool _588 = true;
                        bool _589 = false;
                        _590 = _575;
                    }
                    else
                    {
                        _590 = false;
                    }
                    if (_590)
                    {
                        float4 _621 = _583;
                        _621.z = precise::min(_583.z, _558);
                        _472 = _621;
                    }
                    else
                    {
                        bool _594 = false;
                        bool _595 = true;
                        bool _601;
                        if (!_575)
                        {
                            bool _599 = true;
                            bool _600 = false;
                            _601 = _575;
                        }
                        else
                        {
                            _601 = false;
                        }
                        bool _612;
                        if (!_601)
                        {
                            bool _605 = false;
                            bool _606 = false;
                            bool _611;
                            if (false)
                            {
                                bool _609 = true;
                                bool _610 = true;
                                _611 = true;
                            }
                            else
                            {
                                _611 = false;
                            }
                            _612 = _611;
                        }
                        else
                        {
                            _612 = true;
                        }
                        float4 _618;
                        if (_612)
                        {
                            float4 _617 = _583;
                            _617.w = precise::min(_583.w, _558);
                            _618 = _617;
                        }
                        else
                        {
                            _618 = _583;
                        }
                        _472 = _618;
                    }
                    _466 = precise::min(_465, _472.z);
                    _464 = precise::min(_463, _472.w);
                    bool _625 = _472.x < _460;
                    _474 = _625 ? _467 : _473;
                    _461 = _625 ? _472.x : _460;
                    if (_472.x < 0.0035000001080334186553955078125)
                    {
                        _632 = _472;
                        _633 = _474;
                        _634 = _467;
                        _635 = _461;
                        _636 = true;
                        _637 = _464;
                        _638 = _466;
                        break;
                    }
                    _468 = _467 + _472.x;
                    if (_468 > 7.5)
                    {
                        _632 = _472;
                        _633 = _474;
                        _634 = _468;
                        _635 = _461;
                        _636 = false;
                        _637 = _464;
                        _638 = _466;
                        break;
                    }
                    _460 = _461;
                    _463 = _464;
                    _465 = _466;
                    _467 = _468;
                    _469++;
                    _471 = _472;
                    _473 = _474;
                    continue;
                }
                else
                {
                    _632 = _471;
                    _633 = _473;
                    _634 = _467;
                    _635 = _460;
                    _636 = false;
                    _637 = _463;
                    _638 = _465;
                    break;
                }
            }
            float _654;
            if (_636)
            {
                _654 = 1.0;
            }
            else
            {
                _654 = smoothstep(1.2000000476837158203125 / _457, 0.0035000001080334186553955078125, _635);
            }
            float _854;
            float3 _855;
            if (_654 < 0.999000012874603271484375)
            {
                float _828;
                float3 _829;
                if (abs(-0.5) > 0.00999999977648258209228515625)
                {
                    float _662 = _446 * 2.0;
                    float _826;
                    float3 _827;
                    if (_662 > 0.0)
                    {
                        float3 _667 = _451 + (_454 * _662);
                        float3 _668 = _667 - float3(0.10999999940395355224609375, 0.119999997317790985107421875, 0.10999999940395355224609375);
                        float3 _677 = abs(_667 - float3(0.10999999940395355224609375, 0.199999988079071044921875, 0.10999999940395355224609375)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                        float3 _690 = abs(float3(abs(_668.x), _668.y, abs(_668.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                        float3 _703 = abs(_667 - float3(0.10999999940395355224609375, 0.2899999916553497314453125, 0.10999999940395355224609375)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                        float _715 = precise::min(precise::min((length(precise::max(_677, float3(0.0))) + precise::min(precise::max(_677.x, precise::max(_677.y, _677.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_690, float3(0.0))) + precise::min(precise::max(_690.x, precise::max(_690.y, _690.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_703, float3(0.0))) + precise::min(precise::max(_703.x, precise::max(_703.y, _703.z)), 0.0)) - 0.014999999664723873138427734375);
                        float3 _718 = abs(_667 - float3(0.10999999940395355224609375, 0.2199999988079071044921875, 0.10999999940395355224609375)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                        float _728 = (length(precise::max(_718, float3(0.0))) + precise::min(precise::max(_718.x, precise::max(_718.y, _718.z)), 0.0)) - 0.006000000052154064178466796875;
                        float _730 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                        float3 _737 = abs(_668 - float3(0.0, 0.20000000298023223876953125 + (_730 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _730, 0.20999999344348907470703125);
                        float _747 = (length(precise::max(_737, float3(0.0))) + precise::min(precise::max(_737.x, precise::max(_737.y, _737.z)), 0.0)) - 0.0280000008642673492431640625;
                        float4 _752;
                        if (_715 < 100000.0)
                        {
                            float4 _751 = float4(100000.0, 0.0, 100000.0, 100000.0);
                            _751.x = _715;
                            _752 = _751;
                        }
                        else
                        {
                            _752 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        }
                        float4 _758;
                        if (_728 < _752.x)
                        {
                            float4 _757 = _752;
                            _757.x = _728;
                            _758 = _757;
                        }
                        else
                        {
                            _758 = _752;
                        }
                        float4 _761 = _758;
                        _761.w = precise::min(_758.w, _728);
                        bool _762 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                        float4 _769;
                        if (_747 < _758.x)
                        {
                            float4 _768 = _761;
                            _768.x = _747;
                            _769 = _768;
                        }
                        else
                        {
                            _769 = _761;
                        }
                        bool _770 = true;
                        bool _771 = true;
                        bool _776;
                        if (true)
                        {
                            bool _774 = true;
                            bool _775 = false;
                            _776 = _762;
                        }
                        else
                        {
                            _776 = false;
                        }
                        float4 _808;
                        if (_776)
                        {
                            float4 _807 = _769;
                            _807.z = precise::min(_769.z, _747);
                            _808 = _807;
                        }
                        else
                        {
                            bool _780 = false;
                            bool _781 = true;
                            bool _787;
                            if (!_762)
                            {
                                bool _785 = true;
                                bool _786 = false;
                                _787 = _762;
                            }
                            else
                            {
                                _787 = false;
                            }
                            bool _798;
                            if (!_787)
                            {
                                bool _791 = false;
                                bool _792 = false;
                                bool _797;
                                if (false)
                                {
                                    bool _795 = true;
                                    bool _796 = true;
                                    _797 = true;
                                }
                                else
                                {
                                    _797 = false;
                                }
                                _798 = _797;
                            }
                            else
                            {
                                _798 = true;
                            }
                            float4 _804;
                            if (_798)
                            {
                                float4 _803 = _769;
                                _803.w = precise::min(_769.w, _747);
                                _804 = _803;
                            }
                            else
                            {
                                _804 = _769;
                            }
                            _808 = _804;
                        }
                        _826 = (1.0 - smoothstep(-0.0500000007450580596923828125, 0.2599999904632568359375, _808.x)) * 0.519999980926513671875;
                        _827 = (float3(1.0, 0.7799999713897705078125, 0.20000000298023223876953125) * (exp(precise::max(_808.z, 0.0) * (-14.0)) * 0.070000000298023223876953125)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(_808.w, 0.0) * (-14.0)) * 0.07999999821186065673828125));
                    }
                    else
                    {
                        _826 = 0.0;
                        _827 = float3(0.0);
                    }
                    _828 = _826;
                    _829 = _827;
                }
                else
                {
                    _828 = 0.0;
                    _829 = float3(0.0);
                }
                float3 _831 = fast::clamp(_829 + ((float3(1.0, 0.800000011920928955078125, 0.2199999988079071044921875) * (exp(precise::max(_638, 0.0) * (-24.0)) * 0.1599999964237213134765625)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(_637, 0.0) * (-22.0)) * 0.17999999225139617919921875))), float3(0.0), float3(1.0));
                if (_654 < 0.0040000001899898052215576171875)
                {
                    float3 _835 = _831 * 1.0;
                    bool _845;
                    if (_828 < 0.004999999888241291046142578125)
                    {
                        _845 = precise::max(_835.x, precise::max(_835.y, _835.z)) < 0.0040000001899898052215576171875;
                    }
                    else
                    {
                        _845 = false;
                    }
                    if (_845)
                    {
                        _1681 = float4(0.0);
                        break;
                    }
                    _1681 = float4(fast::clamp(_835, float3(0.0), float3(1.0)), fast::clamp(_828, 0.0, 1.0));
                    break;
                }
                _854 = _828;
                _855 = _831;
            }
            else
            {
                _854 = 0.0;
                _855 = float3(0.0);
            }
            float3 _858 = _451 + (_454 * (_636 ? _634 : _633));
            float4 _1005;
            if (!_636)
            {
                float3 _870 = abs(_858 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _883 = abs(float3(abs(_858.x), _858.y, abs(_858.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _896 = abs(_858 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _908 = precise::min(precise::min((length(precise::max(_870, float3(0.0))) + precise::min(precise::max(_870.x, precise::max(_870.y, _870.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_883, float3(0.0))) + precise::min(precise::max(_883.x, precise::max(_883.y, _883.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_896, float3(0.0))) + precise::min(precise::max(_896.x, precise::max(_896.y, _896.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _911 = abs(_858 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _921 = (length(precise::max(_911, float3(0.0))) + precise::min(precise::max(_911.x, precise::max(_911.y, _911.z)), 0.0)) - 0.006000000052154064178466796875;
                float _923 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _930 = abs(_858 - float3(0.0, 0.20000000298023223876953125 + (_923 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _923, 0.20999999344348907470703125);
                float _940 = (length(precise::max(_930, float3(0.0))) + precise::min(precise::max(_930.x, precise::max(_930.y, _930.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _946;
                if (_908 < 100000.0)
                {
                    float4 _944 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    _944.x = _908;
                    _944.y = 0.0;
                    _946 = _944;
                }
                else
                {
                    _946 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _953;
                if (_921 < _946.x)
                {
                    float4 _951 = _946;
                    _951.x = _921;
                    _951.y = 3.0;
                    _953 = _951;
                }
                else
                {
                    _953 = _946;
                }
                float4 _956 = _953;
                _956.w = precise::min(_953.w, _921);
                bool _957 = in.in_var_RADII.w > 0.0500000007450580596923828125;
                float4 _965;
                if (_940 < _953.x)
                {
                    float4 _963 = _956;
                    _963.x = _940;
                    _963.y = _957 ? 2.0 : 4.0;
                    _965 = _963;
                }
                else
                {
                    _965 = _956;
                }
                bool _966 = true;
                bool _967 = true;
                bool _972;
                if (true)
                {
                    bool _970 = true;
                    bool _971 = false;
                    _972 = _957;
                }
                else
                {
                    _972 = false;
                }
                float4 _1004;
                if (_972)
                {
                    float4 _1003 = _965;
                    _1003.z = precise::min(_965.z, _940);
                    _1004 = _1003;
                }
                else
                {
                    bool _976 = false;
                    bool _977 = true;
                    bool _983;
                    if (!_957)
                    {
                        bool _981 = true;
                        bool _982 = false;
                        _983 = _957;
                    }
                    else
                    {
                        _983 = false;
                    }
                    bool _994;
                    if (!_983)
                    {
                        bool _987 = false;
                        bool _988 = false;
                        bool _993;
                        if (false)
                        {
                            bool _991 = true;
                            bool _992 = true;
                            _993 = true;
                        }
                        else
                        {
                            _993 = false;
                        }
                        _994 = _993;
                    }
                    else
                    {
                        _994 = true;
                    }
                    float4 _1000;
                    if (_994)
                    {
                        float4 _999 = _965;
                        _999.w = precise::min(_965.w, _940);
                        _1000 = _999;
                    }
                    else
                    {
                        _1000 = _965;
                    }
                    _1004 = _1000;
                }
                _1005 = _1004;
            }
            else
            {
                _1005 = _632;
            }
            float3 _1008;
            float _1011;
            _1008 = float3(0.0);
            _1011 = 0.0;
            float3 _1009;
            float _1012;
            for (int _1013 = 0; _1013 < 4; _1008 = _1009, _1011 = _1012, _1013++)
            {
                float3 _1020 = _858 + _281[_1013];
                float3 _1029 = abs(_1020 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _1042 = abs(float3(abs(_1020.x), _1020.y, abs(_1020.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _1055 = abs(_1020 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _1067 = precise::min(precise::min((length(precise::max(_1029, float3(0.0))) + precise::min(precise::max(_1029.x, precise::max(_1029.y, _1029.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1042, float3(0.0))) + precise::min(precise::max(_1042.x, precise::max(_1042.y, _1042.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1055, float3(0.0))) + precise::min(precise::max(_1055.x, precise::max(_1055.y, _1055.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _1070 = abs(_1020 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _1080 = (length(precise::max(_1070, float3(0.0))) + precise::min(precise::max(_1070.x, precise::max(_1070.y, _1070.z)), 0.0)) - 0.006000000052154064178466796875;
                float _1082 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _1089 = abs(_1020 - float3(0.0, 0.20000000298023223876953125 + (_1082 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1082, 0.20999999344348907470703125);
                float _1099 = (length(precise::max(_1089, float3(0.0))) + precise::min(precise::max(_1089.x, precise::max(_1089.y, _1089.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _1104;
                if (_1067 < 100000.0)
                {
                    float4 _1103;
                    _1103.x = _1067;
                    _1104 = _1103;
                }
                else
                {
                    _1104 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1110;
                if (_1080 < _1104.x)
                {
                    float4 _1109;
                    _1109.x = _1080;
                    _1110 = _1109;
                }
                else
                {
                    _1110 = _1104;
                }
                float4 _1116;
                if (_1099 < _1110.x)
                {
                    float4 _1115;
                    _1115.x = _1099;
                    _1116 = _1115;
                }
                else
                {
                    _1116 = _1110;
                }
                _1012 = _1011 + _1116.x;
                _1009 = _1008 + (_281[_1013] * _1116.x);
            }
            float _1121 = _1011 - (4.0 * _1005.x);
            float _1122 = length(_1008);
            float3 _1129;
            if (_1122 > 9.9999999747524270787835121154785e-07)
            {
                _1129 = _1008 / float3(_1122);
            }
            else
            {
                _1129 = float3(0.0, 1.0, 0.0);
            }
            float3 _1131 = fast::normalize(float3(-0.62000000476837158203125, 0.7200000286102294921875, 0.319999992847442626953125));
            float _1136;
            _1136 = 0.0;
            float _1137;
            for (int _1139 = 0; _1139 < 3; _1136 = _1137, _1139++)
            {
                float3 _1147 = _858 + (_1129 * _282[_1139].x);
                float3 _1156 = abs(_1147 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                float3 _1169 = abs(float3(abs(_1147.x), _1147.y, abs(_1147.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                float3 _1182 = abs(_1147 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                float _1194 = precise::min(precise::min((length(precise::max(_1156, float3(0.0))) + precise::min(precise::max(_1156.x, precise::max(_1156.y, _1156.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1169, float3(0.0))) + precise::min(precise::max(_1169.x, precise::max(_1169.y, _1169.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1182, float3(0.0))) + precise::min(precise::max(_1182.x, precise::max(_1182.y, _1182.z)), 0.0)) - 0.014999999664723873138427734375);
                float3 _1197 = abs(_1147 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                float _1207 = (length(precise::max(_1197, float3(0.0))) + precise::min(precise::max(_1197.x, precise::max(_1197.y, _1197.z)), 0.0)) - 0.006000000052154064178466796875;
                float _1209 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                float3 _1216 = abs(_1147 - float3(0.0, 0.20000000298023223876953125 + (_1209 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1209, 0.20999999344348907470703125);
                float _1226 = (length(precise::max(_1216, float3(0.0))) + precise::min(precise::max(_1216.x, precise::max(_1216.y, _1216.z)), 0.0)) - 0.0280000008642673492431640625;
                float4 _1231;
                if (_1194 < 100000.0)
                {
                    float4 _1230;
                    _1230.x = _1194;
                    _1231 = _1230;
                }
                else
                {
                    _1231 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1237;
                if (_1207 < _1231.x)
                {
                    float4 _1236;
                    _1236.x = _1207;
                    _1237 = _1236;
                }
                else
                {
                    _1237 = _1231;
                }
                float4 _1243;
                if (_1226 < _1237.x)
                {
                    float4 _1242;
                    _1242.x = _1226;
                    _1243 = _1242;
                }
                else
                {
                    _1243 = _1237;
                }
                _1137 = _1136 + ((_282[_1139].x - _1243.x) * _282[_1139].y);
            }
            float _1252 = fast::clamp(1.0 - (2.599999904632568359375 * _1136), 0.2199999988079071044921875, 1.0);
            float3 _1254 = _858 + (_1129 * 0.014999999664723873138427734375);
            float _1257;
            float _1260;
            float _1376;
            float _1256 = 1.0;
            float _1259 = 0.0350000001490116119384765625;
            int _1261 = 0;
            for (;;)
            {
                if (_1261 < 12)
                {
                    float3 _1267 = _1254 + (_1131 * _1259);
                    float3 _1276 = abs(_1267 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.4699999988079071044921875, 0.07999999821186065673828125, 0.4699999988079071044921875);
                    float3 _1289 = abs(float3(abs(_1267.x), _1267.y, abs(_1267.z)) - float3(0.4199999868869781494140625, 0.0900000035762786865234375, 0.4199999868869781494140625)) - float3(0.0900000035762786865234375, 0.07999999821186065673828125, 0.0900000035762786865234375);
                    float3 _1302 = abs(_1267 - float3(0.0, 0.17000000178813934326171875, 0.0)) - float3(0.2800000011920928955078125, 0.039999999105930328369140625, 0.2800000011920928955078125);
                    float _1314 = precise::min(precise::min((length(precise::max(_1276, float3(0.0))) + precise::min(precise::max(_1276.x, precise::max(_1276.y, _1276.z)), 0.0)) - 0.02199999988079071044921875, (length(precise::max(_1289, float3(0.0))) + precise::min(precise::max(_1289.x, precise::max(_1289.y, _1289.z)), 0.0)) - 0.017999999225139617919921875), (length(precise::max(_1302, float3(0.0))) + precise::min(precise::max(_1302.x, precise::max(_1302.y, _1302.z)), 0.0)) - 0.014999999664723873138427734375);
                    float3 _1317 = abs(_1267 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.48500001430511474609375, 0.017999999225139617919921875, 0.48500001430511474609375);
                    float _1327 = (length(precise::max(_1317, float3(0.0))) + precise::min(precise::max(_1317.x, precise::max(_1317.y, _1317.z)), 0.0)) - 0.006000000052154064178466796875;
                    float _1329 = 0.12999999523162841796875 + (0.12999999523162841796875 * in.in_var_RADII.w);
                    float3 _1336 = abs(_1267 - float3(0.0, 0.20000000298023223876953125 + (_1329 * 0.62000000476837158203125), 0.0)) - float3(0.20999999344348907470703125, _1329, 0.20999999344348907470703125);
                    float _1346 = (length(precise::max(_1336, float3(0.0))) + precise::min(precise::max(_1336.x, precise::max(_1336.y, _1336.z)), 0.0)) - 0.0280000008642673492431640625;
                    float4 _1351;
                    if (_1314 < 100000.0)
                    {
                        float4 _1350;
                        _1350.x = _1314;
                        _1351 = _1350;
                    }
                    else
                    {
                        _1351 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    float4 _1357;
                    if (_1327 < _1351.x)
                    {
                        float4 _1356;
                        _1356.x = _1327;
                        _1357 = _1356;
                    }
                    else
                    {
                        _1357 = _1351;
                    }
                    float4 _1363;
                    if (_1346 < _1357.x)
                    {
                        float4 _1362;
                        _1362.x = _1346;
                        _1363 = _1362;
                    }
                    else
                    {
                        _1363 = _1357;
                    }
                    _1257 = precise::min(_1256, (7.0 * _1363.x) / precise::max(_1259, 0.014999999664723873138427734375));
                    _1260 = _1259 + fast::clamp(_1363.x, 0.02999999932944774627685546875, 0.180000007152557373046875);
                    bool _1373;
                    if ((isunordered(_1257, 0.039999999105930328369140625) || _1257 >= 0.039999999105930328369140625))
                    {
                        _1373 = _1260 > 1.7000000476837158203125;
                    }
                    else
                    {
                        _1373 = true;
                    }
                    if (_1373)
                    {
                        _1376 = _1257;
                        break;
                    }
                    _1256 = _1257;
                    _1259 = _1260;
                    _1261++;
                    continue;
                }
                else
                {
                    _1376 = _1256;
                    break;
                }
            }
            float _1377 = fast::clamp(_1376, 0.23999999463558197021484375, 1.0);
            float _1379 = precise::max(dot(_1129, _1131), 0.0);
            float _1383 = fast::clamp(dot(_1129, -_454), 0.0, 1.0);
            float _1387 = fast::clamp(_1121 * 130.0, 0.0, 1.0);
            float _1389 = fast::clamp(_1121 * (-240.0000152587890625), 0.0, 1.0);
            float3 _1392 = mix(float3(dot(in.in_var_STOPS.xyz, float3(0.2989999949932098388671875, 0.58700001239776611328125, 0.114000000059604644775390625))), in.in_var_STOPS.xyz, float3(1.0499999523162841796875));
            float3 _1554;
            float _1555;
            float3 _1556;
            float _1557;
            if (_1005.y < 0.5)
            {
                _1554 = float3(0.0);
                _1555 = 0.2599999904632568359375;
                _1556 = (float3(0.16500000655651092529296875, 0.20499999821186065673828125, 0.2750000059604644775390625) + ((float3(0.20000000298023223876953125, 0.2700000107288360595703125, 0.37999999523162841796875) * _1387) * (0.4000000059604644775390625 + (0.60000002384185791015625 * _1379)))) * (1.0 - (0.449999988079071044921875 * _1389));
                _1557 = 0.579999983310699462890625;
            }
            else
            {
                float3 _1542;
                float _1543;
                float3 _1544;
                float _1545;
                if (_1005.y < 1.5)
                {
                    _1542 = float3(0.0);
                    _1543 = 0.100000001490116119384765625;
                    _1544 = mix(_1392 * float3(0.5, 0.519999980926513671875, 0.7200000286102294921875), _1392 * float3(0.959999978542327880859375, 1.0, 1.14999997615814208984375), float3(smoothstep(0.0500000007450580596923828125, 0.560000002384185791015625, _858.y)));
                    _1545 = 0.3400000035762786865234375;
                }
                else
                {
                    float3 _1532;
                    float _1533;
                    float3 _1534;
                    float _1535;
                    if (_1005.y < 2.5)
                    {
                        float3 _1528 = float3(powr(_1383, 1.4500000476837158203125) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1379)));
                        _1532 = mix(float3(0.7200000286102294921875, 0.4199999868869781494140625, 0.039999999105930328369140625), float3(1.17999994754791259765625, 1.0499999523162841796875, 0.62000000476837158203125), _1528) * 0.7799999713897705078125;
                        _1533 = 0.039999999105930328369140625;
                        _1534 = mix(float3(0.949999988079071044921875, 0.62000000476837158203125, 0.0599999986588954925537109375), float3(1.0, 0.959999978542327880859375, 0.7400000095367431640625), _1528);
                        _1535 = 0.23999999463558197021484375;
                    }
                    else
                    {
                        float3 _1520;
                        float _1521;
                        float3 _1522;
                        float _1523;
                        if (_1005.y < 3.5)
                        {
                            float3 _1516 = float3(powr(_1383, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1379)));
                            _1520 = mix(float3(0.0500000007450580596923828125, 0.680000007152557373046875, 0.89999997615814208984375), float3(0.920000016689300537109375, 1.14999997615814208984375, 1.17999994754791259765625), _1516) * 0.85000002384185791015625;
                            _1521 = 0.0599999986588954925537109375;
                            _1522 = mix(float3(0.039999999105930328369140625, 0.7400000095367431640625, 0.939999997615814208984375), float3(0.819999992847442626953125, 1.0, 1.0), _1516);
                            _1523 = 0.180000007152557373046875;
                        }
                        else
                        {
                            float3 _1508;
                            float _1509;
                            float3 _1510;
                            float _1511;
                            if (_1005.y < 4.5)
                            {
                                _1508 = float3(0.0);
                                _1509 = 0.7200000286102294921875;
                                _1510 = (float3(0.4199999868869781494140625, 0.4900000095367431640625, 0.579999983310699462890625) + (float3(0.1599999964237213134765625, 0.20000000298023223876953125, 0.2599999904632568359375) * _1387)) * (1.0 - (0.4199999868869781494140625 * _1389));
                                _1511 = 0.36000001430511474609375;
                            }
                            else
                            {
                                float3 _1499;
                                float _1500;
                                float3 _1501;
                                float _1502;
                                if (_1005.y < 5.5)
                                {
                                    float3 _1497 = mix(float3(0.7599999904632568359375, 0.14000000059604644775390625, 0.920000016689300537109375), float3(1.0, 0.699999988079071044921875, 1.0), float3(powr(_1383, 1.35000002384185791015625)));
                                    _1499 = _1497 * 0.85000002384185791015625;
                                    _1500 = 0.0500000007450580596923828125;
                                    _1501 = _1497;
                                    _1502 = 0.2199999988079071044921875;
                                }
                                else
                                {
                                    float3 _1491;
                                    float _1492;
                                    float3 _1493;
                                    float _1494;
                                    if (_1005.y < 6.5)
                                    {
                                        float3 _1489 = mix(float3(0.07999999821186065673828125, 0.800000011920928955078125, 0.36000001430511474609375), float3(0.7599999904632568359375, 1.0, 0.86000001430511474609375), float3(powr(_1383, 1.35000002384185791015625)));
                                        _1491 = _1489 * 0.89999997615814208984375;
                                        _1492 = 0.0500000007450580596923828125;
                                        _1493 = _1489;
                                        _1494 = 0.20000000298023223876953125;
                                    }
                                    else
                                    {
                                        float3 _1483;
                                        float _1484;
                                        float3 _1485;
                                        float _1486;
                                        if (_1005.y < 7.5)
                                        {
                                            float3 _1479 = float3(powr(_1383, 1.35000002384185791015625));
                                            _1483 = mix(float3(0.85000002384185791015625, 0.2599999904632568359375, 0.0199999995529651641845703125), float3(1.14999997615814208984375, 0.680000007152557373046875, 0.20000000298023223876953125), _1479) * 0.85000002384185791015625;
                                            _1484 = 0.2800000011920928955078125;
                                            _1485 = mix(float3(0.949999988079071044921875, 0.319999992847442626953125, 0.039999999105930328369140625), float3(1.0, 0.819999992847442626953125, 0.4199999868869781494140625), _1479);
                                            _1486 = 0.23999999463558197021484375;
                                        }
                                        else
                                        {
                                            float3 _1474;
                                            float _1475;
                                            float3 _1476;
                                            float _1477;
                                            if (_1005.y < 8.5)
                                            {
                                                _1474 = float3(0.0);
                                                _1475 = 0.0500000007450580596923828125;
                                                _1476 = (float3(0.10999999940395355224609375, 0.104999996721744537353515625, 0.10999999940395355224609375) + (float3(0.07999999821186065673828125, 0.07500000298023223876953125, 0.07999999821186065673828125) * _1387)) * (1.0 - (0.3499999940395355224609375 * _1389));
                                                _1477 = 0.89999997615814208984375;
                                            }
                                            else
                                            {
                                                float3 _1465;
                                                float _1466;
                                                float3 _1467;
                                                float _1468;
                                                if (_1005.y < 9.5)
                                                {
                                                    float3 _1463 = mix(in.in_var_STOPS.xyz * 0.550000011920928955078125, fast::clamp((in.in_var_STOPS.xyz * 1.14999997615814208984375) + float3(0.119999997317790985107421875), float3(0.0), float3(1.0)), float3(powr(_1383, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1379))));
                                                    _1465 = _1463 * 0.75;
                                                    _1466 = 0.0500000007450580596923828125;
                                                    _1467 = _1463;
                                                    _1468 = 0.2199999988079071044921875;
                                                }
                                                else
                                                {
                                                    bool _1434 = _1005.y < 10.5;
                                                    float3 _1450;
                                                    float3 _1451;
                                                    if (_1434)
                                                    {
                                                        float3 _1448 = mix(in.in_var_STOPS.xyz * 0.75, fast::clamp((in.in_var_STOPS.xyz * 0.60000002384185791015625) + float3(0.4199999868869781494140625), float3(0.0), float3(1.0)), float3(powr(_1383, 1.2000000476837158203125) * (0.5 + (0.5 * _1379))));
                                                        _1450 = _1448 * 0.60000002384185791015625;
                                                        _1451 = _1448;
                                                    }
                                                    else
                                                    {
                                                        float3 _1438 = in.in_var_STOPS.xyz * 0.5;
                                                        _1450 = _1438;
                                                        _1451 = _1438;
                                                    }
                                                    _1465 = _1450;
                                                    _1466 = _1434 ? 0.039999999105930328369140625 : 0.0;
                                                    _1467 = _1451;
                                                    _1468 = _1434 ? 0.1599999964237213134765625 : 0.300000011920928955078125;
                                                }
                                                _1474 = _1465;
                                                _1475 = _1466;
                                                _1476 = _1467;
                                                _1477 = _1468;
                                            }
                                            _1483 = _1474;
                                            _1484 = _1475;
                                            _1485 = _1476;
                                            _1486 = _1477;
                                        }
                                        _1491 = _1483;
                                        _1492 = _1484;
                                        _1493 = _1485;
                                        _1494 = _1486;
                                    }
                                    _1499 = _1491;
                                    _1500 = _1492;
                                    _1501 = _1493;
                                    _1502 = _1494;
                                }
                                _1508 = _1499;
                                _1509 = _1500;
                                _1510 = _1501;
                                _1511 = _1502;
                            }
                            _1520 = _1508;
                            _1521 = _1509;
                            _1522 = _1510;
                            _1523 = _1511;
                        }
                        _1532 = _1520;
                        _1533 = _1521;
                        _1534 = _1522;
                        _1535 = _1523;
                    }
                    _1542 = _1532;
                    _1543 = _1533;
                    _1544 = _1534;
                    _1545 = _1535;
                }
                _1554 = _1542;
                _1555 = _1543;
                _1556 = _1544;
                _1557 = _1545;
            }
            bool _1586 = (isunordered(_1005.y, 1.5) || _1005.y >= 1.5);
            bool _1594;
            if (_1586)
            {
                bool _1593;
                if (_1005.y > 3.5)
                {
                    _1593 = _1005.y < 4.5;
                }
                else
                {
                    _1593 = false;
                }
                _1594 = _1593;
            }
            else
            {
                _1594 = true;
            }
            bool _1599;
            if (!_1594)
            {
                _1599 = _1005.y > 7.5;
            }
            else
            {
                _1599 = true;
            }
            float3 _1615;
            if (_1599)
            {
                _1615 = (float3(1.0, 0.7400000095367431640625, 0.14000000059604644775390625) * (exp(precise::max(_1005.z, 0.0) * (-11.5)) * 0.1599999964237213134765625)) + (float3(0.07999999821186065673828125, 0.86000001430511474609375, 1.0) * (exp(precise::max(_1005.w, 0.0) * (-11.5)) * 0.1599999964237213134765625));
            }
            else
            {
                _1615 = float3(0.0);
            }
            bool _1623;
            if (_1586)
            {
                bool _1622;
                if (_1005.y > 3.5)
                {
                    _1622 = _1005.y < 4.5;
                }
                else
                {
                    _1622 = false;
                }
                _1623 = _1622;
            }
            else
            {
                _1623 = true;
            }
            float3 _1639;
            if (_1623)
            {
                float _1626 = 1.32000005245208740234375 / _457;
                _1639 = _1554 + ((float3(1.0, 0.839999973773956298828125, 0.2800000011920928955078125) * (smoothstep(_1626, 0.0, precise::max(_1005.z, 0.0)) * 0.550000011920928955078125)) + (float3(0.20000000298023223876953125, 0.939999997615814208984375, 1.0) * (smoothstep(_1626, 0.0, precise::max(_1005.w, 0.0)) * 0.60000002384185791015625)));
            }
            else
            {
                _1639 = _1554;
            }
            float3 _1659 = ((((((_1556 * (1.0 - (_1555 * 0.4000000059604644775390625))) * ((((mix(float3(0.07999999821186065673828125, 0.10999999940395355224609375, 0.17000000178813934326171875), float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875), float3((_1129.y * 0.5) + 0.5)) * 0.4799999892711639404296875) * _1252) + (float3(0.36000001430511474609375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((0.3400000035762786865234375 * precise::max(dot(_1129, fast::normalize(float3(0.7200000286102294921875, 0.37999999523162841796875, -0.550000011920928955078125))), 0.0)) * _1252))) + (float3(1.0, 0.959999978542327880859375, 0.89999997615814208984375) * (((1.2799999713897705078125 * _1379) * _1377) * _1252)))) + (((mix(float3(0.039999999105930328369140625), _1556, float3(_1555)) * powr(precise::max(dot(_1129, fast::normalize(_1131 - _454)), 0.0), mix(80.0, 12.0, _1557))) * (1.35000002384185791015625 - _1557)) * _1377)) + (float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((powr(precise::max(1.0 - _1383, 0.0), 3.2000000476837158203125) * (0.2800000011920928955078125 * (1.0 - (_1557 * 0.449999988079071044921875)))) * (0.449999988079071044921875 + (0.550000011920928955078125 * precise::max(_1129.y, 0.0)))))) + _1615) + _1639) * mix(0.7200000286102294921875, 1.0, smoothstep(0.0, 0.1500000059604644775390625, _858.y));
            float _1670 = 1.0 - _654;
            _1681 = float4(fast::clamp((fast::clamp((_1659 * ((_1659 * 2.5099999904632568359375) + float3(0.02999999932944774627685546875))) / ((_1659 * ((_1659 * 2.4300000667572021484375) + float3(0.589999973773956298828125))) + float3(0.14000000059604644775390625)), float3(0.0), float3(1.0)) * _654) + (_855 * _1670), float3(0.0), float3(1.0)), fast::clamp(_654 + (_854 * _1670), 0.0, 1.0));
            break;
        } while(false);
        float4 _1684 = _1681 * (in.in_var_COLOR0.w * _413);
        uint _1686 = in.in_var_MODE.x >> 8u;
        if (_1686 == 0u)
        {
            _2388 = _1684;
            break;
        }
        float4 _2387;
        do
        {
            if (_1686 == 1u)
            {
                _2387 = float4(0.0, 0.0, 0.0, _413);
                break;
            }
            bool _1700;
            if (_1686 != 6u)
            {
                _1700 = _1686 == 14u;
            }
            else
            {
                _1700 = true;
            }
            if (_1700)
            {
                _2387 = float4(_413) - _1684;
                break;
            }
            bool _1705 = _1686 == 2u;
            bool _1710;
            if (!_1705)
            {
                _1710 = _1686 == 5u;
            }
            else
            {
                _1710 = true;
            }
            bool _1715;
            if (!_1710)
            {
                _1715 = _1686 == 7u;
            }
            else
            {
                _1715 = true;
            }
            bool _1720;
            if (!_1715)
            {
                _1720 = _1686 == 10u;
            }
            else
            {
                _1720 = true;
            }
            bool _1725;
            if (!_1720)
            {
                _1725 = _1686 >= 15u;
            }
            else
            {
                _1725 = true;
            }
            if (_1725)
            {
                float4 _2386;
                do
                {
                    float4 _1738 = gowakuBackdrop.read(uint2(int3(int2(floor(gl_FragCoord.xy)), 0).xy), 0);
                    float4 _1740 = _1738 * (1.0 - _413);
                    if (_1705)
                    {
                        _2386 = _1684 + _1740;
                        break;
                    }
                    if (_1686 == 5u)
                    {
                        _2386 = (_1684 * _1738.w) + _1740;
                        break;
                    }
                    if (_1686 == 7u)
                    {
                        _2386 = (_1684 * (1.0 - _1738.w)) + _1740;
                        break;
                    }
                    if (_1686 == 10u)
                    {
                        _2386 = ((_1684 * (1.0 - _1738.w)) + (_1738 * _1684.w)) + _1740;
                        break;
                    }
                    float _1767 = _1684.w;
                    if (_1767 <= 0.0)
                    {
                        _2386 = float4(0.0);
                        break;
                    }
                    float3 _1774 = fast::clamp(_1684.xyz / float3(_1767), float3(0.0), float3(1.0));
                    float _1775 = _1738.w;
                    float3 _1784;
                    if (_1775 > 0.0)
                    {
                        _1784 = fast::clamp(_1738.xyz / float3(_1775), float3(0.0), float3(1.0));
                    }
                    else
                    {
                        _1784 = float3(0.0);
                    }
                    float3 _2377;
                    do
                    {
                        if (_1686 == 15u)
                        {
                            _2377 = _1784 * _1774;
                            break;
                        }
                        if (_1686 == 16u)
                        {
                            float _1796 = _1774.x;
                            float _1809;
                            if (_1784.x <= 0.5)
                            {
                                _1809 = (_1796 * 2.0) * _1784.x;
                            }
                            else
                            {
                                float _1803 = (2.0 * _1784.x) - 1.0;
                                _1809 = (_1796 + _1803) - (_1796 * _1803);
                            }
                            float _1810 = _1774.y;
                            float _1823;
                            if (_1784.y <= 0.5)
                            {
                                _1823 = (_1810 * 2.0) * _1784.y;
                            }
                            else
                            {
                                float _1817 = (2.0 * _1784.y) - 1.0;
                                _1823 = (_1810 + _1817) - (_1810 * _1817);
                            }
                            float _1824 = _1774.z;
                            float _1837;
                            if (_1784.z <= 0.5)
                            {
                                _1837 = (_1824 * 2.0) * _1784.z;
                            }
                            else
                            {
                                float _1831 = (2.0 * _1784.z) - 1.0;
                                _1837 = (_1824 + _1831) - (_1824 * _1831);
                            }
                            _2377 = float3(_1809, _1823, _1837);
                            break;
                        }
                        if (_1686 == 17u)
                        {
                            _2377 = precise::min(_1784, _1774);
                            break;
                        }
                        if (_1686 == 18u)
                        {
                            _2377 = precise::max(_1784, _1774);
                            break;
                        }
                        if (_1686 == 19u)
                        {
                            float _1851 = _1774.x;
                            float _1865;
                            do
                            {
                                if (_1784.x <= 0.0)
                                {
                                    _1865 = 0.0;
                                    break;
                                }
                                float _1864;
                                if (_1851 >= 1.0)
                                {
                                    _1864 = 1.0;
                                }
                                else
                                {
                                    _1864 = precise::min(1.0, _1784.x / (1.0 - _1851));
                                }
                                _1865 = _1864;
                                break;
                            } while(false);
                            float _1867 = _1774.y;
                            float _1881;
                            do
                            {
                                if (_1784.y <= 0.0)
                                {
                                    _1881 = 0.0;
                                    break;
                                }
                                float _1880;
                                if (_1867 >= 1.0)
                                {
                                    _1880 = 1.0;
                                }
                                else
                                {
                                    _1880 = precise::min(1.0, _1784.y / (1.0 - _1867));
                                }
                                _1881 = _1880;
                                break;
                            } while(false);
                            float _1883 = _1774.z;
                            float _1897;
                            do
                            {
                                if (_1784.z <= 0.0)
                                {
                                    _1897 = 0.0;
                                    break;
                                }
                                float _1896;
                                if (_1883 >= 1.0)
                                {
                                    _1896 = 1.0;
                                }
                                else
                                {
                                    _1896 = precise::min(1.0, _1784.z / (1.0 - _1883));
                                }
                                _1897 = _1896;
                                break;
                            } while(false);
                            _2377 = float3(_1865, _1881, _1897);
                            break;
                        }
                        if (_1686 == 20u)
                        {
                            float _1903 = _1774.x;
                            float _1918;
                            do
                            {
                                if (_1784.x >= 1.0)
                                {
                                    _1918 = 1.0;
                                    break;
                                }
                                float _1917;
                                if (_1903 <= 0.0)
                                {
                                    _1917 = 0.0;
                                }
                                else
                                {
                                    _1917 = 1.0 - precise::min(1.0, (1.0 - _1784.x) / _1903);
                                }
                                _1918 = _1917;
                                break;
                            } while(false);
                            float _1920 = _1774.y;
                            float _1935;
                            do
                            {
                                if (_1784.y >= 1.0)
                                {
                                    _1935 = 1.0;
                                    break;
                                }
                                float _1934;
                                if (_1920 <= 0.0)
                                {
                                    _1934 = 0.0;
                                }
                                else
                                {
                                    _1934 = 1.0 - precise::min(1.0, (1.0 - _1784.y) / _1920);
                                }
                                _1935 = _1934;
                                break;
                            } while(false);
                            float _1937 = _1774.z;
                            float _1952;
                            do
                            {
                                if (_1784.z >= 1.0)
                                {
                                    _1952 = 1.0;
                                    break;
                                }
                                float _1951;
                                if (_1937 <= 0.0)
                                {
                                    _1951 = 0.0;
                                }
                                else
                                {
                                    _1951 = 1.0 - precise::min(1.0, (1.0 - _1784.z) / _1937);
                                }
                                _1952 = _1951;
                                break;
                            } while(false);
                            _2377 = float3(_1918, _1935, _1952);
                            break;
                        }
                        if (_1686 == 21u)
                        {
                            float _1958 = _1774.x;
                            float _1970;
                            if (_1958 <= 0.5)
                            {
                                _1970 = (_1784.x * 2.0) * _1958;
                            }
                            else
                            {
                                float _1964 = (2.0 * _1958) - 1.0;
                                _1970 = (_1784.x + _1964) - (_1784.x * _1964);
                            }
                            float _1972 = _1774.y;
                            float _1984;
                            if (_1972 <= 0.5)
                            {
                                _1984 = (_1784.y * 2.0) * _1972;
                            }
                            else
                            {
                                float _1978 = (2.0 * _1972) - 1.0;
                                _1984 = (_1784.y + _1978) - (_1784.y * _1978);
                            }
                            float _1986 = _1774.z;
                            float _1998;
                            if (_1986 <= 0.5)
                            {
                                _1998 = (_1784.z * 2.0) * _1986;
                            }
                            else
                            {
                                float _1992 = (2.0 * _1986) - 1.0;
                                _1998 = (_1784.z + _1992) - (_1784.z * _1992);
                            }
                            _2377 = float3(_1970, _1984, _1998);
                            break;
                        }
                        if (_1686 == 22u)
                        {
                            float _2004 = _1774.x;
                            float _2032;
                            do
                            {
                                if (_2004 <= 0.5)
                                {
                                    _2032 = _1784.x - (((1.0 - (2.0 * _2004)) * _1784.x) * (1.0 - _1784.x));
                                    break;
                                }
                                float _2026;
                                if (_1784.x <= 0.25)
                                {
                                    _2026 = ((((16.0 * _1784.x) - 12.0) * _1784.x) + 4.0) * _1784.x;
                                }
                                else
                                {
                                    _2026 = sqrt(_1784.x);
                                }
                                _2032 = _1784.x + (((2.0 * _2004) - 1.0) * (_2026 - _1784.x));
                                break;
                            } while(false);
                            float _2034 = _1774.y;
                            float _2062;
                            do
                            {
                                if (_2034 <= 0.5)
                                {
                                    _2062 = _1784.y - (((1.0 - (2.0 * _2034)) * _1784.y) * (1.0 - _1784.y));
                                    break;
                                }
                                float _2056;
                                if (_1784.y <= 0.25)
                                {
                                    _2056 = ((((16.0 * _1784.y) - 12.0) * _1784.y) + 4.0) * _1784.y;
                                }
                                else
                                {
                                    _2056 = sqrt(_1784.y);
                                }
                                _2062 = _1784.y + (((2.0 * _2034) - 1.0) * (_2056 - _1784.y));
                                break;
                            } while(false);
                            float _2064 = _1774.z;
                            float _2092;
                            do
                            {
                                if (_2064 <= 0.5)
                                {
                                    _2092 = _1784.z - (((1.0 - (2.0 * _2064)) * _1784.z) * (1.0 - _1784.z));
                                    break;
                                }
                                float _2086;
                                if (_1784.z <= 0.25)
                                {
                                    _2086 = ((((16.0 * _1784.z) - 12.0) * _1784.z) + 4.0) * _1784.z;
                                }
                                else
                                {
                                    _2086 = sqrt(_1784.z);
                                }
                                _2092 = _1784.z + (((2.0 * _2064) - 1.0) * (_2086 - _1784.z));
                                break;
                            } while(false);
                            _2377 = float3(_2032, _2062, _2092);
                            break;
                        }
                        if (_1686 == 23u)
                        {
                            _2377 = abs(_1784 - _1774);
                            break;
                        }
                        if (_1686 == 24u)
                        {
                            _2377 = (_1784 + _1774) - ((_1784 * 2.0) * _1774);
                            break;
                        }
                        if (_1686 == 25u)
                        {
                            float _2117 = _1774.x;
                            float _2118 = _1774.y;
                            float _2120 = _1774.z;
                            float _2121 = precise::min(precise::min(_2117, _2118), _2120);
                            float _2123 = precise::max(precise::max(_2117, _2118), _2120);
                            float3 _2134;
                            if (_2123 > _2121)
                            {
                                _2134 = ((_1774 - float3(_2121)) * (precise::max(precise::max(_1784.x, _1784.y), _1784.z) - precise::min(precise::min(_1784.x, _1784.y), _1784.z))) / float3(_2123 - _2121);
                            }
                            else
                            {
                                _2134 = float3(0.0);
                            }
                            float3 _2150 = _2134 + float3((((0.300000011920928955078125 * _1784.x) + (0.589999973773956298828125 * _1784.y)) + (0.10999999940395355224609375 * _1784.z)) - (((0.300000011920928955078125 * _2134.x) + (0.589999973773956298828125 * _2134.y)) + (0.10999999940395355224609375 * _2134.z)));
                            float _2151 = _2150.x;
                            float _2153 = _2150.y;
                            float _2156 = _2150.z;
                            float _2158 = ((0.300000011920928955078125 * _2151) + (0.589999973773956298828125 * _2153)) + (0.10999999940395355224609375 * _2156);
                            float _2160 = precise::min(precise::min(_2151, _2153), _2156);
                            float _2162 = precise::max(precise::max(_2151, _2153), _2156);
                            float3 _2173;
                            if (_2160 < 0.0)
                            {
                                float3 _2166 = float3(_2158);
                                _2173 = _2166 + (((_2150 - _2166) * _2158) / float3(_2158 - _2160));
                            }
                            else
                            {
                                _2173 = _2150;
                            }
                            float3 _2185;
                            if (_2162 > 1.0)
                            {
                                float3 _2177 = float3(_2158);
                                _2185 = _2177 + (((_2173 - _2177) * (1.0 - _2158)) / float3(_2162 - _2158));
                            }
                            else
                            {
                                _2185 = _2173;
                            }
                            _2377 = _2185;
                            break;
                        }
                        if (_1686 == 26u)
                        {
                            float _2189 = _1774.x;
                            float _2190 = _1774.y;
                            float _2192 = _1774.z;
                            float _2201 = precise::min(precise::min(_1784.x, _1784.y), _1784.z);
                            float _2203 = precise::max(precise::max(_1784.x, _1784.y), _1784.z);
                            float3 _2214;
                            if (_2203 > _2201)
                            {
                                _2214 = ((_1784 - float3(_2201)) * (precise::max(precise::max(_2189, _2190), _2192) - precise::min(precise::min(_2189, _2190), _2192))) / float3(_2203 - _2201);
                            }
                            else
                            {
                                _2214 = float3(0.0);
                            }
                            float3 _2230 = _2214 + float3((((0.300000011920928955078125 * _1784.x) + (0.589999973773956298828125 * _1784.y)) + (0.10999999940395355224609375 * _1784.z)) - (((0.300000011920928955078125 * _2214.x) + (0.589999973773956298828125 * _2214.y)) + (0.10999999940395355224609375 * _2214.z)));
                            float _2231 = _2230.x;
                            float _2233 = _2230.y;
                            float _2236 = _2230.z;
                            float _2238 = ((0.300000011920928955078125 * _2231) + (0.589999973773956298828125 * _2233)) + (0.10999999940395355224609375 * _2236);
                            float _2240 = precise::min(precise::min(_2231, _2233), _2236);
                            float _2242 = precise::max(precise::max(_2231, _2233), _2236);
                            float3 _2253;
                            if (_2240 < 0.0)
                            {
                                float3 _2246 = float3(_2238);
                                _2253 = _2246 + (((_2230 - _2246) * _2238) / float3(_2238 - _2240));
                            }
                            else
                            {
                                _2253 = _2230;
                            }
                            float3 _2265;
                            if (_2242 > 1.0)
                            {
                                float3 _2257 = float3(_2238);
                                _2265 = _2257 + (((_2253 - _2257) * (1.0 - _2238)) / float3(_2242 - _2238));
                            }
                            else
                            {
                                _2265 = _2253;
                            }
                            _2377 = _2265;
                            break;
                        }
                        if (_1686 == 27u)
                        {
                            float3 _2287 = _1774 + float3((((0.300000011920928955078125 * _1784.x) + (0.589999973773956298828125 * _1784.y)) + (0.10999999940395355224609375 * _1784.z)) - (((0.300000011920928955078125 * _1774.x) + (0.589999973773956298828125 * _1774.y)) + (0.10999999940395355224609375 * _1774.z)));
                            float _2288 = _2287.x;
                            float _2290 = _2287.y;
                            float _2293 = _2287.z;
                            float _2295 = ((0.300000011920928955078125 * _2288) + (0.589999973773956298828125 * _2290)) + (0.10999999940395355224609375 * _2293);
                            float _2297 = precise::min(precise::min(_2288, _2290), _2293);
                            float _2299 = precise::max(precise::max(_2288, _2290), _2293);
                            float3 _2310;
                            if (_2297 < 0.0)
                            {
                                float3 _2303 = float3(_2295);
                                _2310 = _2303 + (((_2287 - _2303) * _2295) / float3(_2295 - _2297));
                            }
                            else
                            {
                                _2310 = _2287;
                            }
                            float3 _2322;
                            if (_2299 > 1.0)
                            {
                                float3 _2314 = float3(_2295);
                                _2322 = _2314 + (((_2310 - _2314) * (1.0 - _2295)) / float3(_2299 - _2295));
                            }
                            else
                            {
                                _2322 = _2310;
                            }
                            _2377 = _2322;
                            break;
                        }
                        float3 _2341 = _1784 + float3((((0.300000011920928955078125 * _1774.x) + (0.589999973773956298828125 * _1774.y)) + (0.10999999940395355224609375 * _1774.z)) - (((0.300000011920928955078125 * _1784.x) + (0.589999973773956298828125 * _1784.y)) + (0.10999999940395355224609375 * _1784.z)));
                        float _2342 = _2341.x;
                        float _2344 = _2341.y;
                        float _2347 = _2341.z;
                        float _2349 = ((0.300000011920928955078125 * _2342) + (0.589999973773956298828125 * _2344)) + (0.10999999940395355224609375 * _2347);
                        float _2351 = precise::min(precise::min(_2342, _2344), _2347);
                        float _2353 = precise::max(precise::max(_2342, _2344), _2347);
                        float3 _2364;
                        if (_2351 < 0.0)
                        {
                            float3 _2357 = float3(_2349);
                            _2364 = _2357 + (((_2341 - _2357) * _2349) / float3(_2349 - _2351));
                        }
                        else
                        {
                            _2364 = _2341;
                        }
                        float3 _2376;
                        if (_2353 > 1.0)
                        {
                            float3 _2368 = float3(_2349);
                            _2376 = _2368 + (((_2364 - _2368) * (1.0 - _2349)) / float3(_2353 - _2349));
                        }
                        else
                        {
                            _2376 = _2364;
                        }
                        _2377 = _2376;
                        break;
                    } while(false);
                    _2386 = float4(((_1774 * (1.0 - _1775)) + (fast::clamp(_2377, float3(0.0), float3(1.0)) * _1775)) * _1767, _1767);
                    break;
                } while(false);
                _2387 = _2386;
                break;
            }
            _2387 = _1684;
            break;
        } while(false);
        _2388 = _2387;
        break;
    } while(false);
    out.out_var_SV_Target = _2388;
    return out;
}

