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

constant float4 _318 = {};

constant spvUnsafeArray<float3, 4> _299 = spvUnsafeArray<float3, 4>({ float3(0.004999999888241291046142578125, -0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, -0.004999999888241291046142578125, 0.004999999888241291046142578125), float3(-0.004999999888241291046142578125, 0.004999999888241291046142578125, -0.004999999888241291046142578125), float3(0.004999999888241291046142578125) });
constant spvUnsafeArray<float2, 3> _300 = spvUnsafeArray<float2, 3>({ float2(0.0500000007450580596923828125, 1.0), float2(0.14000000059604644775390625, 0.64999997615814208984375), float2(0.300000011920928955078125, 0.3499999940395355224609375) });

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
    float4 _2834;
    do
    {
        float _338 = (in.in_var_PARAMS.y > 0.0) ? in.in_var_PARAMS.y : 1.0;
        float _437;
        float2 _438;
        if (any(in.in_var_TRANSFORM0 != float4(0.0)))
        {
            float2 _356 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_TRANSFORM1;
            float _358 = _356.x;
            float _361 = _356.y;
            float _372 = (in.in_var_TRANSFORM0.x * in.in_var_TRANSFORM0.w) - (in.in_var_TRANSFORM0.y * in.in_var_TRANSFORM0.z);
            float2 _379 = in.in_var_RECT.zw * 0.5;
            float2 _381 = (in.in_var_LOGICAL - in.in_var_RECT.xy) - _379;
            float2 _383 = abs(_381) - _379;
            float _384 = _383.x;
            float _385 = _383.y;
            bool _398;
            if (_384 > 0.0)
            {
                _398 = _385 > 0.0;
            }
            else
            {
                _398 = false;
            }
            float2 _402;
            if (_398)
            {
                _402 = fast::normalize(_383);
            }
            else
            {
                _402 = select(float2(0.0, 1.0), float2(1.0, 0.0), bool2(_384 > _385));
            }
            float _411;
            if (_381.x < 0.0)
            {
                _411 = -_402.x;
            }
            else
            {
                _411 = _402.x;
            }
            float _420;
            if (_381.y < 0.0)
            {
                _420 = -_402.y;
            }
            else
            {
                _420 = _402.y;
            }
            float2 _421 = float2(_411, _420);
            _437 = fast::clamp(0.5 - ((precise::min(precise::max(_384, _385), 0.0) + length(precise::max(_383, float2(0.0)))) / precise::max(length(float2(dot(_421, float2(in.in_var_TRANSFORM0.w, -in.in_var_TRANSFORM0.y)), dot(_421, float2(-in.in_var_TRANSFORM0.z, in.in_var_TRANSFORM0.x)))) / (abs(_372) * GowakuFrame.gowakuScale), 9.9999999600419720025001879548654e-13)), 0.0, 1.0);
            _438 = fast::clamp((float2((in.in_var_TRANSFORM0.w * _358) - (in.in_var_TRANSFORM0.z * _361), (in.in_var_TRANSFORM0.x * _361) - (in.in_var_TRANSFORM0.y * _358)) / float2(_372)) - in.in_var_RECT.xy, float2(0.0), in.in_var_RECT.zw);
        }
        else
        {
            _437 = 1.0;
            _438 = (gl_FragCoord.xy / float2(GowakuFrame.gowakuScale)) - in.in_var_RECT.xy;
        }
        float2 _440 = _438 / float2(_338);
        float4 _2127;
        do
        {
            float _454 = precise::max(in.in_var_GRADIENT1.z, 1.0);
            float3 _465 = ((float3(1.0, 0.0, 0.0) * ((_440.x - in.in_var_GRADIENT1.x) / _454)) + (float3(0.0, 0.866025388240814208984375, -0.5) * ((-(_440.y - in.in_var_GRADIENT1.y)) / _454))) - float3(0.0, -1.7999999523162841796875, -3.1176912784576416015625);
            float _466 = _465.x;
            float _468 = _465.z;
            float _471 = _465.y;
            float3 _476 = float3((_466 * in.in_var_RADII.y) + (_468 * in.in_var_RADII.z), _471, ((-_466) * in.in_var_RADII.z) + (_468 * in.in_var_RADII.y));
            float3 _479 = float3((-0.866025388240814208984375) * in.in_var_RADII.z, -0.5, (-0.866025388240814208984375) * in.in_var_RADII.y);
            float _482 = precise::max(_454 * precise::max(GowakuFrame.gowakuScale * _338, 1.0), 1.0);
            float4 _496;
            _496 = float4(10.0, -1.0, 10.0, 10.0);
            float _486;
            float _489;
            float _491;
            float _493;
            float4 _497;
            float _499;
            float4 _727;
            float _728;
            float _729;
            float _730;
            bool _731;
            float _732;
            float _733;
            float _485 = 10.0;
            float _488 = 10.0;
            float _490 = 10.0;
            float _492 = 0.0;
            int _494 = 0;
            float _498 = 0.0;
            for (;;)
            {
                if (_494 < 44)
                {
                    float3 _504 = _476 + (_479 * _492);
                    float3 _513 = float3(abs(_504.x), _504.y, abs(_504.z));
                    float3 _516 = abs(_504 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                    float3 _529 = abs(_504 - float3(0.0, 0.300000011920928955078125, 0.0)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                    float3 _542 = abs(_504 - float3(0.0, 0.4600000083446502685546875, 0.0)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                    float3 _557 = abs(_513 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                    float3 _570 = abs(_513 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                    float _582 = precise::min(precise::min((length(precise::max(_516, float3(0.0))) + precise::min(precise::max(_516.x, precise::max(_516.y, _516.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_529, float3(0.0))) + precise::min(precise::max(_529.x, precise::max(_529.y, _529.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_542, float3(0.0))) + precise::min(precise::max(_542.x, precise::max(_542.y, _542.z)), 0.0)))), precise::min((length(precise::max(_557, float3(0.0))) + precise::min(precise::max(_557.x, precise::max(_557.y, _557.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_570, float3(0.0))) + precise::min(precise::max(_570.x, precise::max(_570.y, _570.z)), 0.0)) - 0.0199999995529651641845703125));
                    float3 _585 = abs(_504 - float3(0.0, 0.310000002384185791015625, 0.0)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                    float _595 = (length(precise::max(_585, float3(0.0))) + precise::min(precise::max(_585.x, precise::max(_585.y, _585.z)), 0.0)) - 0.00999999977648258209228515625;
                    float3 _598 = abs(_504 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                    float3 _611 = abs(_504 - float3(0.0, 0.36000001430511474609375, 0.0)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                    float3 _624 = _504 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                    float _625 = in.in_var_PARAMS.x * 0.75;
                    float _626 = cos(_625);
                    float _627 = sin(_625);
                    float _628 = _624.x;
                    float _630 = _624.z;
                    float2 _636 = float2((_628 * _626) - (_630 * _627), (_628 * _627) + (_630 * _626));
                    float3 _639 = abs(float3(_636.x, _624.y, _636.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                    float4 _652;
                    if (_582 < 100000.0)
                    {
                        float4 _650 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        _650.x = _582;
                        _650.y = 0.0;
                        _652 = _650;
                    }
                    else
                    {
                        _652 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    bool _653 = in.in_var_STOPS.w > 3.5;
                    float4 _661;
                    if (_595 < _652.x)
                    {
                        float4 _659 = _652;
                        _659.x = _595;
                        _659.y = _653 ? 2.0 : 5.0;
                        _661 = _659;
                    }
                    else
                    {
                        _661 = _652;
                    }
                    bool _662 = true;
                    bool _663 = true;
                    bool _668;
                    if (true)
                    {
                        bool _666 = true;
                        bool _667 = false;
                        _668 = _653;
                    }
                    else
                    {
                        _668 = false;
                    }
                    float4 _706;
                    if (_668)
                    {
                        float4 _705 = _661;
                        _705.z = precise::min(_661.z, _595);
                        _706 = _705;
                    }
                    else
                    {
                        bool _672 = false;
                        bool _673 = true;
                        bool _679;
                        if (!_653)
                        {
                            bool _677 = true;
                            bool _678 = false;
                            _679 = _653;
                        }
                        else
                        {
                            _679 = false;
                        }
                        bool _690;
                        if (!_679)
                        {
                            bool _683 = false;
                            bool _684 = false;
                            bool _689;
                            if (false)
                            {
                                bool _687 = true;
                                bool _688 = true;
                                _689 = true;
                            }
                            else
                            {
                                _689 = false;
                            }
                            _690 = _689;
                        }
                        else
                        {
                            _690 = true;
                        }
                        bool _696;
                        if (!_690)
                        {
                            bool _694 = false;
                            bool _695 = false;
                            _696 = false;
                        }
                        else
                        {
                            _696 = true;
                        }
                        float4 _702;
                        if (_696)
                        {
                            float4 _701 = _661;
                            _701.w = precise::min(_661.w, _595);
                            _702 = _701;
                        }
                        else
                        {
                            _702 = _661;
                        }
                        _706 = _702;
                    }
                    float _708 = precise::min((length(precise::max(_598, float3(0.0))) + precise::min(precise::max(_598.x, precise::max(_598.y, _598.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_611, float3(0.0))) + precise::min(precise::max(_611.x, precise::max(_611.y, _611.z)), 0.0)) - 0.00999999977648258209228515625, (((_639.x + _639.y) + _639.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                    float4 _715;
                    if (_708 < _706.x)
                    {
                        float4 _713 = _706;
                        _713.x = _708;
                        _713.y = 3.0;
                        _715 = _713;
                    }
                    else
                    {
                        _715 = _706;
                    }
                    float _717 = precise::min(_715.w, _708);
                    _497 = _715;
                    _497.w = _717;
                    _491 = precise::min(_490, _715.z);
                    _489 = precise::min(_488, _717);
                    bool _720 = _715.x < _485;
                    _499 = _720 ? _492 : _498;
                    _486 = _720 ? _715.x : _485;
                    if (_715.x < 0.0035000001080334186553955078125)
                    {
                        _727 = _497;
                        _728 = _499;
                        _729 = _492;
                        _730 = _486;
                        _731 = true;
                        _732 = _489;
                        _733 = _491;
                        break;
                    }
                    _493 = _492 + _715.x;
                    if (_493 > 7.5)
                    {
                        _727 = _497;
                        _728 = _499;
                        _729 = _493;
                        _730 = _486;
                        _731 = false;
                        _732 = _489;
                        _733 = _491;
                        break;
                    }
                    _485 = _486;
                    _488 = _489;
                    _490 = _491;
                    _492 = _493;
                    _494++;
                    _496 = _497;
                    _498 = _499;
                    continue;
                }
                else
                {
                    _727 = _496;
                    _728 = _498;
                    _729 = _492;
                    _730 = _485;
                    _731 = false;
                    _732 = _488;
                    _733 = _490;
                    break;
                }
            }
            float _749;
            if (_731)
            {
                _749 = 1.0;
            }
            else
            {
                _749 = smoothstep(1.2000000476837158203125 / _482, 0.0035000001080334186553955078125, _730);
            }
            float _1018;
            float3 _1019;
            if (_749 < 0.999000012874603271484375)
            {
                float _992;
                float3 _993;
                if (abs(-0.5) > 0.00999999977648258209228515625)
                {
                    float _757 = _471 * 2.0;
                    float _990;
                    float3 _991;
                    if (_757 > 0.0)
                    {
                        float3 _762 = _476 + (_479 * _757);
                        float3 _763 = _762 - float3(0.10999999940395355224609375, 0.119999997317790985107421875, 0.10999999940395355224609375);
                        float3 _772 = float3(abs(_763.x), _763.y, abs(_763.z));
                        float3 _775 = abs(_762 - float3(0.10999999940395355224609375, 0.199999988079071044921875, 0.10999999940395355224609375)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                        float3 _788 = abs(_762 - float3(0.10999999940395355224609375, 0.420000016689300537109375, 0.10999999940395355224609375)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                        float3 _801 = abs(_762 - float3(0.10999999940395355224609375, 0.579999983310699462890625, 0.10999999940395355224609375)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                        float3 _816 = abs(_772 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                        float3 _829 = abs(_772 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                        float _841 = precise::min(precise::min((length(precise::max(_775, float3(0.0))) + precise::min(precise::max(_775.x, precise::max(_775.y, _775.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_788, float3(0.0))) + precise::min(precise::max(_788.x, precise::max(_788.y, _788.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_801, float3(0.0))) + precise::min(precise::max(_801.x, precise::max(_801.y, _801.z)), 0.0)))), precise::min((length(precise::max(_816, float3(0.0))) + precise::min(precise::max(_816.x, precise::max(_816.y, _816.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_829, float3(0.0))) + precise::min(precise::max(_829.x, precise::max(_829.y, _829.z)), 0.0)) - 0.0199999995529651641845703125));
                        float3 _844 = abs(_762 - float3(0.10999999940395355224609375, 0.430000007152557373046875, 0.10999999940395355224609375)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                        float _854 = (length(precise::max(_844, float3(0.0))) + precise::min(precise::max(_844.x, precise::max(_844.y, _844.z)), 0.0)) - 0.00999999977648258209228515625;
                        float3 _857 = abs(_762 - float3(0.10999999940395355224609375, 0.2199999988079071044921875, 0.10999999940395355224609375)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                        float3 _870 = abs(_762 - float3(0.10999999940395355224609375, 0.480000019073486328125, 0.10999999940395355224609375)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                        float3 _883 = _763 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                        float _884 = in.in_var_PARAMS.x * 0.75;
                        float _885 = cos(_884);
                        float _886 = sin(_884);
                        float _887 = _883.x;
                        float _889 = _883.z;
                        float2 _895 = float2((_887 * _885) - (_889 * _886), (_887 * _886) + (_889 * _885));
                        float3 _898 = abs(float3(_895.x, _883.y, _895.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                        float4 _910;
                        if (_841 < 100000.0)
                        {
                            float4 _909 = float4(100000.0, 0.0, 100000.0, 100000.0);
                            _909.x = _841;
                            _910 = _909;
                        }
                        else
                        {
                            _910 = float4(100000.0, 0.0, 100000.0, 100000.0);
                        }
                        bool _911 = in.in_var_STOPS.w > 3.5;
                        float4 _918;
                        if (_854 < _910.x)
                        {
                            float4 _917 = _910;
                            _917.x = _854;
                            _918 = _917;
                        }
                        else
                        {
                            _918 = _910;
                        }
                        bool _919 = true;
                        bool _920 = true;
                        bool _925;
                        if (true)
                        {
                            bool _923 = true;
                            bool _924 = false;
                            _925 = _911;
                        }
                        else
                        {
                            _925 = false;
                        }
                        float4 _963;
                        if (_925)
                        {
                            float4 _962 = _918;
                            _962.z = precise::min(_918.z, _854);
                            _963 = _962;
                        }
                        else
                        {
                            bool _929 = false;
                            bool _930 = true;
                            bool _936;
                            if (!_911)
                            {
                                bool _934 = true;
                                bool _935 = false;
                                _936 = _911;
                            }
                            else
                            {
                                _936 = false;
                            }
                            bool _947;
                            if (!_936)
                            {
                                bool _940 = false;
                                bool _941 = false;
                                bool _946;
                                if (false)
                                {
                                    bool _944 = true;
                                    bool _945 = true;
                                    _946 = true;
                                }
                                else
                                {
                                    _946 = false;
                                }
                                _947 = _946;
                            }
                            else
                            {
                                _947 = true;
                            }
                            bool _953;
                            if (!_947)
                            {
                                bool _951 = false;
                                bool _952 = false;
                                _953 = false;
                            }
                            else
                            {
                                _953 = true;
                            }
                            float4 _959;
                            if (_953)
                            {
                                float4 _958 = _918;
                                _958.w = precise::min(_918.w, _854);
                                _959 = _958;
                            }
                            else
                            {
                                _959 = _918;
                            }
                            _963 = _959;
                        }
                        float _965 = precise::min((length(precise::max(_857, float3(0.0))) + precise::min(precise::max(_857.x, precise::max(_857.y, _857.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_870, float3(0.0))) + precise::min(precise::max(_870.x, precise::max(_870.y, _870.z)), 0.0)) - 0.00999999977648258209228515625, (((_898.x + _898.y) + _898.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                        float4 _971;
                        if (_965 < _963.x)
                        {
                            float4 _970 = _963;
                            _970.x = _965;
                            _971 = _970;
                        }
                        else
                        {
                            _971 = _963;
                        }
                        _990 = (1.0 - smoothstep(-0.0500000007450580596923828125, 0.2599999904632568359375, _971.x)) * 0.519999980926513671875;
                        _991 = (float3(1.0, 0.7799999713897705078125, 0.20000000298023223876953125) * (exp(precise::max(_971.z, 0.0) * (-14.0)) * 0.070000000298023223876953125)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(precise::min(_971.w, _965), 0.0) * (-14.0)) * 0.07999999821186065673828125));
                    }
                    else
                    {
                        _990 = 0.0;
                        _991 = float3(0.0);
                    }
                    _992 = _990;
                    _993 = _991;
                }
                else
                {
                    _992 = 0.0;
                    _993 = float3(0.0);
                }
                float3 _995 = fast::clamp(_993 + ((float3(1.0, 0.800000011920928955078125, 0.2199999988079071044921875) * (exp(precise::max(_733, 0.0) * (-24.0)) * 0.1599999964237213134765625)) + (float3(0.14000000059604644775390625, 0.920000016689300537109375, 1.0) * (exp(precise::max(_732, 0.0) * (-22.0)) * 0.17999999225139617919921875))), float3(0.0), float3(1.0));
                if (_749 < 0.0040000001899898052215576171875)
                {
                    float3 _999 = _995 * 1.0;
                    bool _1009;
                    if (_992 < 0.004999999888241291046142578125)
                    {
                        _1009 = precise::max(_999.x, precise::max(_999.y, _999.z)) < 0.0040000001899898052215576171875;
                    }
                    else
                    {
                        _1009 = false;
                    }
                    if (_1009)
                    {
                        _2127 = float4(0.0);
                        break;
                    }
                    _2127 = float4(fast::clamp(_999, float3(0.0), float3(1.0)), fast::clamp(_992, 0.0, 1.0));
                    break;
                }
                _1018 = _992;
                _1019 = _995;
            }
            else
            {
                _1018 = 0.0;
                _1019 = float3(0.0);
            }
            float3 _1022 = _476 + (_479 * (_731 ? _729 : _728));
            float4 _1240;
            if (!_731)
            {
                float3 _1034 = float3(abs(_1022.x), _1022.y, abs(_1022.z));
                float3 _1037 = abs(_1022 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                float3 _1050 = abs(_1022 - float3(0.0, 0.300000011920928955078125, 0.0)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                float3 _1063 = abs(_1022 - float3(0.0, 0.4600000083446502685546875, 0.0)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                float3 _1078 = abs(_1034 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                float3 _1091 = abs(_1034 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                float _1103 = precise::min(precise::min((length(precise::max(_1037, float3(0.0))) + precise::min(precise::max(_1037.x, precise::max(_1037.y, _1037.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_1050, float3(0.0))) + precise::min(precise::max(_1050.x, precise::max(_1050.y, _1050.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_1063, float3(0.0))) + precise::min(precise::max(_1063.x, precise::max(_1063.y, _1063.z)), 0.0)))), precise::min((length(precise::max(_1078, float3(0.0))) + precise::min(precise::max(_1078.x, precise::max(_1078.y, _1078.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_1091, float3(0.0))) + precise::min(precise::max(_1091.x, precise::max(_1091.y, _1091.z)), 0.0)) - 0.0199999995529651641845703125));
                float3 _1106 = abs(_1022 - float3(0.0, 0.310000002384185791015625, 0.0)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                float _1116 = (length(precise::max(_1106, float3(0.0))) + precise::min(precise::max(_1106.x, precise::max(_1106.y, _1106.z)), 0.0)) - 0.00999999977648258209228515625;
                float3 _1119 = abs(_1022 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                float3 _1132 = abs(_1022 - float3(0.0, 0.36000001430511474609375, 0.0)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                float3 _1145 = _1022 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                float _1146 = in.in_var_PARAMS.x * 0.75;
                float _1147 = cos(_1146);
                float _1148 = sin(_1146);
                float _1149 = _1145.x;
                float _1151 = _1145.z;
                float2 _1157 = float2((_1149 * _1147) - (_1151 * _1148), (_1149 * _1148) + (_1151 * _1147));
                float3 _1160 = abs(float3(_1157.x, _1145.y, _1157.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                float4 _1173;
                if (_1103 < 100000.0)
                {
                    float4 _1171 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    _1171.x = _1103;
                    _1171.y = 0.0;
                    _1173 = _1171;
                }
                else
                {
                    _1173 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                bool _1174 = in.in_var_STOPS.w > 3.5;
                float4 _1182;
                if (_1116 < _1173.x)
                {
                    float4 _1180 = _1173;
                    _1180.x = _1116;
                    _1180.y = _1174 ? 2.0 : 5.0;
                    _1182 = _1180;
                }
                else
                {
                    _1182 = _1173;
                }
                bool _1183 = true;
                bool _1184 = true;
                bool _1189;
                if (true)
                {
                    bool _1187 = true;
                    bool _1188 = false;
                    _1189 = _1174;
                }
                else
                {
                    _1189 = false;
                }
                float4 _1227;
                if (_1189)
                {
                    float4 _1226 = _1182;
                    _1226.z = precise::min(_1182.z, _1116);
                    _1227 = _1226;
                }
                else
                {
                    bool _1193 = false;
                    bool _1194 = true;
                    bool _1200;
                    if (!_1174)
                    {
                        bool _1198 = true;
                        bool _1199 = false;
                        _1200 = _1174;
                    }
                    else
                    {
                        _1200 = false;
                    }
                    bool _1211;
                    if (!_1200)
                    {
                        bool _1204 = false;
                        bool _1205 = false;
                        bool _1210;
                        if (false)
                        {
                            bool _1208 = true;
                            bool _1209 = true;
                            _1210 = true;
                        }
                        else
                        {
                            _1210 = false;
                        }
                        _1211 = _1210;
                    }
                    else
                    {
                        _1211 = true;
                    }
                    bool _1217;
                    if (!_1211)
                    {
                        bool _1215 = false;
                        bool _1216 = false;
                        _1217 = false;
                    }
                    else
                    {
                        _1217 = true;
                    }
                    float4 _1223;
                    if (_1217)
                    {
                        float4 _1222 = _1182;
                        _1222.w = precise::min(_1182.w, _1116);
                        _1223 = _1222;
                    }
                    else
                    {
                        _1223 = _1182;
                    }
                    _1227 = _1223;
                }
                float _1229 = precise::min((length(precise::max(_1119, float3(0.0))) + precise::min(precise::max(_1119.x, precise::max(_1119.y, _1119.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_1132, float3(0.0))) + precise::min(precise::max(_1132.x, precise::max(_1132.y, _1132.z)), 0.0)) - 0.00999999977648258209228515625, (((_1160.x + _1160.y) + _1160.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                float4 _1236;
                if (_1229 < _1227.x)
                {
                    float4 _1234 = _1227;
                    _1234.x = _1229;
                    _1234.y = 3.0;
                    _1236 = _1234;
                }
                else
                {
                    _1236 = _1227;
                }
                float4 _1239 = _1236;
                _1239.w = precise::min(_1236.w, _1229);
                _1240 = _1239;
            }
            else
            {
                _1240 = _727;
            }
            float3 _1243;
            float _1246;
            _1243 = float3(0.0);
            _1246 = 0.0;
            float3 _1244;
            float _1247;
            for (int _1248 = 0; _1248 < 4; _1243 = _1244, _1246 = _1247, _1248++)
            {
                float3 _1255 = _1022 + _299[_1248];
                float3 _1264 = float3(abs(_1255.x), _1255.y, abs(_1255.z));
                float3 _1267 = abs(_1255 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                float3 _1280 = abs(_1255 - float3(0.0, 0.300000011920928955078125, 0.0)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                float3 _1293 = abs(_1255 - float3(0.0, 0.4600000083446502685546875, 0.0)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                float3 _1308 = abs(_1264 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                float3 _1321 = abs(_1264 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                float _1333 = precise::min(precise::min((length(precise::max(_1267, float3(0.0))) + precise::min(precise::max(_1267.x, precise::max(_1267.y, _1267.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_1280, float3(0.0))) + precise::min(precise::max(_1280.x, precise::max(_1280.y, _1280.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_1293, float3(0.0))) + precise::min(precise::max(_1293.x, precise::max(_1293.y, _1293.z)), 0.0)))), precise::min((length(precise::max(_1308, float3(0.0))) + precise::min(precise::max(_1308.x, precise::max(_1308.y, _1308.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_1321, float3(0.0))) + precise::min(precise::max(_1321.x, precise::max(_1321.y, _1321.z)), 0.0)) - 0.0199999995529651641845703125));
                float3 _1336 = abs(_1255 - float3(0.0, 0.310000002384185791015625, 0.0)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                float _1346 = (length(precise::max(_1336, float3(0.0))) + precise::min(precise::max(_1336.x, precise::max(_1336.y, _1336.z)), 0.0)) - 0.00999999977648258209228515625;
                float3 _1349 = abs(_1255 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                float3 _1362 = abs(_1255 - float3(0.0, 0.36000001430511474609375, 0.0)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                float3 _1375 = _1255 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                float _1376 = in.in_var_PARAMS.x * 0.75;
                float _1377 = cos(_1376);
                float _1378 = sin(_1376);
                float _1379 = _1375.x;
                float _1381 = _1375.z;
                float2 _1387 = float2((_1379 * _1377) - (_1381 * _1378), (_1379 * _1378) + (_1381 * _1377));
                float3 _1390 = abs(float3(_1387.x, _1375.y, _1387.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                float4 _1402;
                if (_1333 < 100000.0)
                {
                    float4 _1401;
                    _1401.x = _1333;
                    _1402 = _1401;
                }
                else
                {
                    _1402 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1408;
                if (_1346 < _1402.x)
                {
                    float4 _1407;
                    _1407.x = _1346;
                    _1408 = _1407;
                }
                else
                {
                    _1408 = _1402;
                }
                float _1410 = precise::min((length(precise::max(_1349, float3(0.0))) + precise::min(precise::max(_1349.x, precise::max(_1349.y, _1349.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_1362, float3(0.0))) + precise::min(precise::max(_1362.x, precise::max(_1362.y, _1362.z)), 0.0)) - 0.00999999977648258209228515625, (((_1390.x + _1390.y) + _1390.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                float4 _1416;
                if (_1410 < _1408.x)
                {
                    float4 _1415;
                    _1415.x = _1410;
                    _1416 = _1415;
                }
                else
                {
                    _1416 = _1408;
                }
                _1247 = _1246 + _1416.x;
                _1244 = _1243 + (_299[_1248] * _1416.x);
            }
            float _1421 = _1246 - (4.0 * _1240.x);
            float _1422 = length(_1243);
            float3 _1429;
            if (_1422 > 9.9999999747524270787835121154785e-07)
            {
                _1429 = _1243 / float3(_1422);
            }
            else
            {
                _1429 = float3(0.0, 1.0, 0.0);
            }
            float3 _1431 = fast::normalize(float3(-0.62000000476837158203125, 0.7200000286102294921875, 0.319999992847442626953125));
            float _1436;
            _1436 = 0.0;
            float _1437;
            for (int _1439 = 0; _1439 < 3; _1436 = _1437, _1439++)
            {
                float3 _1447 = _1022 + (_1429 * _300[_1439].x);
                float3 _1456 = float3(abs(_1447.x), _1447.y, abs(_1447.z));
                float3 _1459 = abs(_1447 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                float3 _1472 = abs(_1447 - float3(0.0, 0.300000011920928955078125, 0.0)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                float3 _1485 = abs(_1447 - float3(0.0, 0.4600000083446502685546875, 0.0)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                float3 _1500 = abs(_1456 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                float3 _1513 = abs(_1456 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                float _1525 = precise::min(precise::min((length(precise::max(_1459, float3(0.0))) + precise::min(precise::max(_1459.x, precise::max(_1459.y, _1459.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_1472, float3(0.0))) + precise::min(precise::max(_1472.x, precise::max(_1472.y, _1472.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_1485, float3(0.0))) + precise::min(precise::max(_1485.x, precise::max(_1485.y, _1485.z)), 0.0)))), precise::min((length(precise::max(_1500, float3(0.0))) + precise::min(precise::max(_1500.x, precise::max(_1500.y, _1500.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_1513, float3(0.0))) + precise::min(precise::max(_1513.x, precise::max(_1513.y, _1513.z)), 0.0)) - 0.0199999995529651641845703125));
                float3 _1528 = abs(_1447 - float3(0.0, 0.310000002384185791015625, 0.0)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                float _1538 = (length(precise::max(_1528, float3(0.0))) + precise::min(precise::max(_1528.x, precise::max(_1528.y, _1528.z)), 0.0)) - 0.00999999977648258209228515625;
                float3 _1541 = abs(_1447 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                float3 _1554 = abs(_1447 - float3(0.0, 0.36000001430511474609375, 0.0)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                float3 _1567 = _1447 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                float _1568 = in.in_var_PARAMS.x * 0.75;
                float _1569 = cos(_1568);
                float _1570 = sin(_1568);
                float _1571 = _1567.x;
                float _1573 = _1567.z;
                float2 _1579 = float2((_1571 * _1569) - (_1573 * _1570), (_1571 * _1570) + (_1573 * _1569));
                float3 _1582 = abs(float3(_1579.x, _1567.y, _1579.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                float4 _1594;
                if (_1525 < 100000.0)
                {
                    float4 _1593;
                    _1593.x = _1525;
                    _1594 = _1593;
                }
                else
                {
                    _1594 = float4(100000.0, 0.0, 100000.0, 100000.0);
                }
                float4 _1600;
                if (_1538 < _1594.x)
                {
                    float4 _1599;
                    _1599.x = _1538;
                    _1600 = _1599;
                }
                else
                {
                    _1600 = _1594;
                }
                float _1602 = precise::min((length(precise::max(_1541, float3(0.0))) + precise::min(precise::max(_1541.x, precise::max(_1541.y, _1541.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_1554, float3(0.0))) + precise::min(precise::max(_1554.x, precise::max(_1554.y, _1554.z)), 0.0)) - 0.00999999977648258209228515625, (((_1582.x + _1582.y) + _1582.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                float4 _1608;
                if (_1602 < _1600.x)
                {
                    float4 _1607;
                    _1607.x = _1602;
                    _1608 = _1607;
                }
                else
                {
                    _1608 = _1600;
                }
                _1437 = _1436 + ((_300[_1439].x - _1608.x) * _300[_1439].y);
            }
            float _1617 = fast::clamp(1.0 - (2.599999904632568359375 * _1436), 0.2199999988079071044921875, 1.0);
            float3 _1619 = _1022 + (_1429 * 0.014999999664723873138427734375);
            float _1622;
            float _1625;
            float _1806;
            float _1621 = 1.0;
            float _1624 = 0.0350000001490116119384765625;
            int _1626 = 0;
            for (;;)
            {
                if (_1626 < 12)
                {
                    float3 _1632 = _1619 + (_1431 * _1624);
                    float3 _1641 = float3(abs(_1632.x), _1632.y, abs(_1632.z));
                    float3 _1644 = abs(_1632 - float3(0.0, 0.07999999821186065673828125, 0.0)) - float3(0.7400000095367431640625, 0.07999999821186065673828125, 0.7400000095367431640625);
                    float3 _1657 = abs(_1632 - float3(0.0, 0.300000011920928955078125, 0.0)) - float3(0.540000021457672119140625, 0.1599999964237213134765625, 0.540000021457672119140625);
                    float3 _1670 = abs(_1632 - float3(0.0, 0.4600000083446502685546875, 0.0)) - float3(0.319999992847442626953125, 0.14000000059604644775390625, 0.319999992847442626953125);
                    float3 _1685 = abs(_1641 - float3(0.4600000083446502685546875, 0.37999999523162841796875, 0.4600000083446502685546875)) - float3(0.12999999523162841796875, 0.1599999964237213134765625, 0.12999999523162841796875);
                    float3 _1698 = abs(_1641 - float3(0.680000007152557373046875, 0.0900000035762786865234375, 0.680000007152557373046875)) - float3(0.10999999940395355224609375, 0.0900000035762786865234375, 0.10999999940395355224609375);
                    float _1710 = precise::min(precise::min((length(precise::max(_1644, float3(0.0))) + precise::min(precise::max(_1644.x, precise::max(_1644.y, _1644.z)), 0.0)) - 0.02500000037252902984619140625, precise::max((length(precise::max(_1657, float3(0.0))) + precise::min(precise::max(_1657.x, precise::max(_1657.y, _1657.z)), 0.0)) - 0.02500000037252902984619140625, 0.0199999995529651641845703125 - (length(precise::max(_1670, float3(0.0))) + precise::min(precise::max(_1670.x, precise::max(_1670.y, _1670.z)), 0.0)))), precise::min((length(precise::max(_1685, float3(0.0))) + precise::min(precise::max(_1685.x, precise::max(_1685.y, _1685.z)), 0.0)) - 0.0199999995529651641845703125, (length(precise::max(_1698, float3(0.0))) + precise::min(precise::max(_1698.x, precise::max(_1698.y, _1698.z)), 0.0)) - 0.0199999995529651641845703125));
                    float3 _1713 = abs(_1632 - float3(0.0, 0.310000002384185791015625, 0.0)) - float3(0.555000007152557373046875, 0.0320000015199184417724609375, 0.555000007152557373046875);
                    float _1723 = (length(precise::max(_1713, float3(0.0))) + precise::min(precise::max(_1713.x, precise::max(_1713.y, _1713.z)), 0.0)) - 0.00999999977648258209228515625;
                    float3 _1726 = abs(_1632 - float3(0.0, 0.100000001490116119384765625, 0.0)) - float3(0.75499999523162841796875, 0.02199999988079071044921875, 0.75499999523162841796875);
                    float3 _1739 = abs(_1632 - float3(0.0, 0.36000001430511474609375, 0.0)) - float3(0.2800000011920928955078125, 0.02999999932944774627685546875, 0.2800000011920928955078125);
                    float3 _1752 = _1632 - float3(0.0, 0.89999997615814208984375 + (sin(in.in_var_PARAMS.x * 2.599999904632568359375) * 0.04500000178813934326171875), 0.0);
                    float _1753 = in.in_var_PARAMS.x * 0.75;
                    float _1754 = cos(_1753);
                    float _1755 = sin(_1753);
                    float _1756 = _1752.x;
                    float _1758 = _1752.z;
                    float2 _1764 = float2((_1756 * _1754) - (_1758 * _1755), (_1756 * _1755) + (_1758 * _1754));
                    float3 _1767 = abs(float3(_1764.x, _1752.y, _1764.y) * float3(1.17999994754791259765625, 0.62000000476837158203125, 1.17999994754791259765625));
                    float4 _1779;
                    if (_1710 < 100000.0)
                    {
                        float4 _1778;
                        _1778.x = _1710;
                        _1779 = _1778;
                    }
                    else
                    {
                        _1779 = float4(100000.0, 0.0, 100000.0, 100000.0);
                    }
                    float4 _1785;
                    if (_1723 < _1779.x)
                    {
                        float4 _1784;
                        _1784.x = _1723;
                        _1785 = _1784;
                    }
                    else
                    {
                        _1785 = _1779;
                    }
                    float _1787 = precise::min((length(precise::max(_1726, float3(0.0))) + precise::min(precise::max(_1726.x, precise::max(_1726.y, _1726.z)), 0.0)) - 0.008000000379979610443115234375, precise::min((length(precise::max(_1739, float3(0.0))) + precise::min(precise::max(_1739.x, precise::max(_1739.y, _1739.z)), 0.0)) - 0.00999999977648258209228515625, (((_1767.x + _1767.y) + _1767.z) - 0.3499999940395355224609375) * 0.404145181179046630859375));
                    float4 _1793;
                    if (_1787 < _1785.x)
                    {
                        float4 _1792;
                        _1792.x = _1787;
                        _1793 = _1792;
                    }
                    else
                    {
                        _1793 = _1785;
                    }
                    _1622 = precise::min(_1621, (7.0 * _1793.x) / precise::max(_1624, 0.014999999664723873138427734375));
                    _1625 = _1624 + fast::clamp(_1793.x, 0.02999999932944774627685546875, 0.180000007152557373046875);
                    bool _1803;
                    if ((isunordered(_1622, 0.039999999105930328369140625) || _1622 >= 0.039999999105930328369140625))
                    {
                        _1803 = _1625 > 1.7000000476837158203125;
                    }
                    else
                    {
                        _1803 = true;
                    }
                    if (_1803)
                    {
                        _1806 = _1622;
                        break;
                    }
                    _1621 = _1622;
                    _1624 = _1625;
                    _1626++;
                    continue;
                }
                else
                {
                    _1806 = _1621;
                    break;
                }
            }
            float _1807 = fast::clamp(_1806, 0.23999999463558197021484375, 1.0);
            float _1809 = precise::max(dot(_1429, _1431), 0.0);
            float _1813 = fast::clamp(dot(_1429, -_479), 0.0, 1.0);
            float _1817 = fast::clamp(_1421 * 130.0, 0.0, 1.0);
            float _1819 = fast::clamp(_1421 * (-240.0000152587890625), 0.0, 1.0);
            float3 _1822 = mix(float3(dot(in.in_var_STOPS.xyz, float3(0.2989999949932098388671875, 0.58700001239776611328125, 0.114000000059604644775390625))), in.in_var_STOPS.xyz, float3(1.0499999523162841796875));
            float3 _2000;
            float _2001;
            float3 _2002;
            float _2003;
            if (_1240.y < 0.5)
            {
                _2000 = float3(0.0);
                _2001 = 0.2599999904632568359375;
                _2002 = (float3(0.16500000655651092529296875, 0.20499999821186065673828125, 0.2750000059604644775390625) + ((float3(0.20000000298023223876953125, 0.2700000107288360595703125, 0.37999999523162841796875) * _1817) * (0.4000000059604644775390625 + (0.60000002384185791015625 * _1809)))) * (1.0 - (0.449999988079071044921875 * _1819));
                _2003 = 0.579999983310699462890625;
            }
            else
            {
                float3 _1988;
                float _1989;
                float3 _1990;
                float _1991;
                if (_1240.y < 1.5)
                {
                    _1988 = float3(0.0);
                    _1989 = 0.100000001490116119384765625;
                    _1990 = mix(_1822 * float3(0.5, 0.519999980926513671875, 0.7200000286102294921875), _1822 * float3(0.959999978542327880859375, 1.0, 1.14999997615814208984375), float3(smoothstep(0.0500000007450580596923828125, 0.560000002384185791015625, _1022.y)));
                    _1991 = 0.3400000035762786865234375;
                }
                else
                {
                    float3 _1978;
                    float _1979;
                    float3 _1980;
                    float _1981;
                    if (_1240.y < 2.5)
                    {
                        float3 _1974 = float3(powr(_1813, 1.4500000476837158203125) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1809)));
                        _1978 = mix(float3(0.7200000286102294921875, 0.4199999868869781494140625, 0.039999999105930328369140625), float3(1.17999994754791259765625, 1.0499999523162841796875, 0.62000000476837158203125), _1974) * 0.7799999713897705078125;
                        _1979 = 0.039999999105930328369140625;
                        _1980 = mix(float3(0.949999988079071044921875, 0.62000000476837158203125, 0.0599999986588954925537109375), float3(1.0, 0.959999978542327880859375, 0.7400000095367431640625), _1974);
                        _1981 = 0.23999999463558197021484375;
                    }
                    else
                    {
                        float3 _1966;
                        float _1967;
                        float3 _1968;
                        float _1969;
                        if (_1240.y < 3.5)
                        {
                            float3 _1962 = float3(powr(_1813, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1809)));
                            _1966 = mix(float3(0.0500000007450580596923828125, 0.680000007152557373046875, 0.89999997615814208984375), float3(0.920000016689300537109375, 1.14999997615814208984375, 1.17999994754791259765625), _1962) * 0.85000002384185791015625;
                            _1967 = 0.0599999986588954925537109375;
                            _1968 = mix(float3(0.039999999105930328369140625, 0.7400000095367431640625, 0.939999997615814208984375), float3(0.819999992847442626953125, 1.0, 1.0), _1962);
                            _1969 = 0.180000007152557373046875;
                        }
                        else
                        {
                            float3 _1954;
                            float _1955;
                            float3 _1956;
                            float _1957;
                            if (_1240.y < 4.5)
                            {
                                _1954 = float3(0.0);
                                _1955 = 0.7200000286102294921875;
                                _1956 = (float3(0.4199999868869781494140625, 0.4900000095367431640625, 0.579999983310699462890625) + (float3(0.1599999964237213134765625, 0.20000000298023223876953125, 0.2599999904632568359375) * _1817)) * (1.0 - (0.4199999868869781494140625 * _1819));
                                _1957 = 0.36000001430511474609375;
                            }
                            else
                            {
                                float3 _1945;
                                float _1946;
                                float3 _1947;
                                float _1948;
                                if (_1240.y < 5.5)
                                {
                                    float3 _1943 = mix(float3(0.7599999904632568359375, 0.14000000059604644775390625, 0.920000016689300537109375), float3(1.0, 0.699999988079071044921875, 1.0), float3(powr(_1813, 1.35000002384185791015625)));
                                    _1945 = _1943 * 0.85000002384185791015625;
                                    _1946 = 0.0500000007450580596923828125;
                                    _1947 = _1943;
                                    _1948 = 0.2199999988079071044921875;
                                }
                                else
                                {
                                    float3 _1937;
                                    float _1938;
                                    float3 _1939;
                                    float _1940;
                                    if (_1240.y < 6.5)
                                    {
                                        float3 _1935 = mix(float3(0.07999999821186065673828125, 0.800000011920928955078125, 0.36000001430511474609375), float3(0.7599999904632568359375, 1.0, 0.86000001430511474609375), float3(powr(_1813, 1.35000002384185791015625)));
                                        _1937 = _1935 * 0.89999997615814208984375;
                                        _1938 = 0.0500000007450580596923828125;
                                        _1939 = _1935;
                                        _1940 = 0.20000000298023223876953125;
                                    }
                                    else
                                    {
                                        float3 _1929;
                                        float _1930;
                                        float3 _1931;
                                        float _1932;
                                        if (_1240.y < 7.5)
                                        {
                                            float3 _1925 = float3(powr(_1813, 1.35000002384185791015625));
                                            _1929 = mix(float3(0.85000002384185791015625, 0.2599999904632568359375, 0.0199999995529651641845703125), float3(1.14999997615814208984375, 0.680000007152557373046875, 0.20000000298023223876953125), _1925) * 0.85000002384185791015625;
                                            _1930 = 0.2800000011920928955078125;
                                            _1931 = mix(float3(0.949999988079071044921875, 0.319999992847442626953125, 0.039999999105930328369140625), float3(1.0, 0.819999992847442626953125, 0.4199999868869781494140625), _1925);
                                            _1932 = 0.23999999463558197021484375;
                                        }
                                        else
                                        {
                                            float3 _1920;
                                            float _1921;
                                            float3 _1922;
                                            float _1923;
                                            if (_1240.y < 8.5)
                                            {
                                                _1920 = float3(0.0);
                                                _1921 = 0.0500000007450580596923828125;
                                                _1922 = (float3(0.10999999940395355224609375, 0.104999996721744537353515625, 0.10999999940395355224609375) + (float3(0.07999999821186065673828125, 0.07500000298023223876953125, 0.07999999821186065673828125) * _1817)) * (1.0 - (0.3499999940395355224609375 * _1819));
                                                _1923 = 0.89999997615814208984375;
                                            }
                                            else
                                            {
                                                float3 _1911;
                                                float _1912;
                                                float3 _1913;
                                                float _1914;
                                                if (_1240.y < 9.5)
                                                {
                                                    float3 _1909 = mix(in.in_var_STOPS.xyz * 0.550000011920928955078125, fast::clamp((in.in_var_STOPS.xyz * 1.14999997615814208984375) + float3(0.119999997317790985107421875), float3(0.0), float3(1.0)), float3(powr(_1813, 1.35000002384185791015625) * (0.550000011920928955078125 + (0.449999988079071044921875 * _1809))));
                                                    _1911 = _1909 * 0.75;
                                                    _1912 = 0.0500000007450580596923828125;
                                                    _1913 = _1909;
                                                    _1914 = 0.2199999988079071044921875;
                                                }
                                                else
                                                {
                                                    float3 _1896;
                                                    float _1897;
                                                    float3 _1898;
                                                    float _1899;
                                                    if (_1240.y < 10.5)
                                                    {
                                                        float3 _1894 = mix(in.in_var_STOPS.xyz * 0.75, fast::clamp((in.in_var_STOPS.xyz * 0.60000002384185791015625) + float3(0.4199999868869781494140625), float3(0.0), float3(1.0)), float3(powr(_1813, 1.2000000476837158203125) * (0.5 + (0.5 * _1809))));
                                                        _1896 = _1894 * 0.60000002384185791015625;
                                                        _1897 = 0.039999999105930328369140625;
                                                        _1898 = _1894;
                                                        _1899 = 0.1599999964237213134765625;
                                                    }
                                                    else
                                                    {
                                                        bool _1868 = _1240.y < 11.5;
                                                        float3 _1881;
                                                        float3 _1882;
                                                        if (_1868)
                                                        {
                                                            float3 _1880 = in.in_var_STOPS.xyz * 0.5;
                                                            _1881 = _1880;
                                                            _1882 = _1880;
                                                        }
                                                        else
                                                        {
                                                            float3 _1876 = float3(powr(_1813, 2.2000000476837158203125) * (0.5 + (0.5 * _1809)));
                                                            _1881 = mix(float3(0.550000011920928955078125, 0.00999999977648258209228515625, 0.0500000007450580596923828125), float3(1.14999997615814208984375, 0.180000007152557373046875, 0.2199999988079071044921875), _1876) * 0.800000011920928955078125;
                                                            _1882 = mix(float3(0.4199999868869781494140625, 0.00999999977648258209228515625, 0.0500000007450580596923828125), float3(0.949999988079071044921875, 0.1599999964237213134765625, 0.20000000298023223876953125), _1876);
                                                        }
                                                        _1896 = _1881;
                                                        _1897 = _1868 ? 0.0 : 0.0500000007450580596923828125;
                                                        _1898 = _1882;
                                                        _1899 = _1868 ? 0.300000011920928955078125 : 0.180000007152557373046875;
                                                    }
                                                    _1911 = _1896;
                                                    _1912 = _1897;
                                                    _1913 = _1898;
                                                    _1914 = _1899;
                                                }
                                                _1920 = _1911;
                                                _1921 = _1912;
                                                _1922 = _1913;
                                                _1923 = _1914;
                                            }
                                            _1929 = _1920;
                                            _1930 = _1921;
                                            _1931 = _1922;
                                            _1932 = _1923;
                                        }
                                        _1937 = _1929;
                                        _1938 = _1930;
                                        _1939 = _1931;
                                        _1940 = _1932;
                                    }
                                    _1945 = _1937;
                                    _1946 = _1938;
                                    _1947 = _1939;
                                    _1948 = _1940;
                                }
                                _1954 = _1945;
                                _1955 = _1946;
                                _1956 = _1947;
                                _1957 = _1948;
                            }
                            _1966 = _1954;
                            _1967 = _1955;
                            _1968 = _1956;
                            _1969 = _1957;
                        }
                        _1978 = _1966;
                        _1979 = _1967;
                        _1980 = _1968;
                        _1981 = _1969;
                    }
                    _1988 = _1978;
                    _1989 = _1979;
                    _1990 = _1980;
                    _1991 = _1981;
                }
                _2000 = _1988;
                _2001 = _1989;
                _2002 = _1990;
                _2003 = _1991;
            }
            bool _2032 = (isunordered(_1240.y, 1.5) || _1240.y >= 1.5);
            bool _2040;
            if (_2032)
            {
                bool _2039;
                if (_1240.y > 3.5)
                {
                    _2039 = _1240.y < 4.5;
                }
                else
                {
                    _2039 = false;
                }
                _2040 = _2039;
            }
            else
            {
                _2040 = true;
            }
            bool _2045;
            if (!_2040)
            {
                _2045 = _1240.y > 7.5;
            }
            else
            {
                _2045 = true;
            }
            float3 _2061;
            if (_2045)
            {
                _2061 = (float3(1.0, 0.7400000095367431640625, 0.14000000059604644775390625) * (exp(precise::max(_1240.z, 0.0) * (-11.5)) * 0.1599999964237213134765625)) + (float3(0.07999999821186065673828125, 0.86000001430511474609375, 1.0) * (exp(precise::max(_1240.w, 0.0) * (-11.5)) * 0.1599999964237213134765625));
            }
            else
            {
                _2061 = float3(0.0);
            }
            bool _2069;
            if (_2032)
            {
                bool _2068;
                if (_1240.y > 3.5)
                {
                    _2068 = _1240.y < 4.5;
                }
                else
                {
                    _2068 = false;
                }
                _2069 = _2068;
            }
            else
            {
                _2069 = true;
            }
            float3 _2085;
            if (_2069)
            {
                float _2072 = 1.32000005245208740234375 / _482;
                _2085 = _2000 + ((float3(1.0, 0.839999973773956298828125, 0.2800000011920928955078125) * (smoothstep(_2072, 0.0, precise::max(_1240.z, 0.0)) * 0.550000011920928955078125)) + (float3(0.20000000298023223876953125, 0.939999997615814208984375, 1.0) * (smoothstep(_2072, 0.0, precise::max(_1240.w, 0.0)) * 0.60000002384185791015625)));
            }
            else
            {
                _2085 = _2000;
            }
            float3 _2105 = ((((((_2002 * (1.0 - (_2001 * 0.4000000059604644775390625))) * ((((mix(float3(0.07999999821186065673828125, 0.10999999940395355224609375, 0.17000000178813934326171875), float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875), float3((_1429.y * 0.5) + 0.5)) * 0.4799999892711639404296875) * _1617) + (float3(0.36000001430511474609375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((0.3400000035762786865234375 * precise::max(dot(_1429, fast::normalize(float3(0.7200000286102294921875, 0.37999999523162841796875, -0.550000011920928955078125))), 0.0)) * _1617))) + (float3(1.0, 0.959999978542327880859375, 0.89999997615814208984375) * (((1.2799999713897705078125 * _1809) * _1807) * _1617)))) + (((mix(float3(0.039999999105930328369140625), _2002, float3(_2001)) * powr(precise::max(dot(_1429, fast::normalize(_1431 - _479)), 0.0), mix(80.0, 12.0, _2003))) * (1.35000002384185791015625 - _2003)) * _1807)) + (float3(0.3400000035762786865234375, 0.4600000083446502685546875, 0.680000007152557373046875) * ((powr(precise::max(1.0 - _1813, 0.0), 3.2000000476837158203125) * (0.2800000011920928955078125 * (1.0 - (_2003 * 0.449999988079071044921875)))) * (0.449999988079071044921875 + (0.550000011920928955078125 * precise::max(_1429.y, 0.0)))))) + _2061) + _2085) * mix(0.7200000286102294921875, 1.0, smoothstep(0.0, 0.1500000059604644775390625, _1022.y));
            float _2116 = 1.0 - _749;
            _2127 = float4(fast::clamp((fast::clamp((_2105 * ((_2105 * 2.5099999904632568359375) + float3(0.02999999932944774627685546875))) / ((_2105 * ((_2105 * 2.4300000667572021484375) + float3(0.589999973773956298828125))) + float3(0.14000000059604644775390625)), float3(0.0), float3(1.0)) * _749) + (_1019 * _2116), float3(0.0), float3(1.0)), fast::clamp(_749 + (_1018 * _2116), 0.0, 1.0));
            break;
        } while(false);
        float4 _2130 = _2127 * (in.in_var_COLOR0.w * _437);
        uint _2132 = in.in_var_MODE.x >> 8u;
        if (_2132 == 0u)
        {
            _2834 = _2130;
            break;
        }
        float4 _2833;
        do
        {
            if (_2132 == 1u)
            {
                _2833 = float4(0.0, 0.0, 0.0, _437);
                break;
            }
            bool _2146;
            if (_2132 != 6u)
            {
                _2146 = _2132 == 14u;
            }
            else
            {
                _2146 = true;
            }
            if (_2146)
            {
                _2833 = float4(_437) - _2130;
                break;
            }
            bool _2151 = _2132 == 2u;
            bool _2156;
            if (!_2151)
            {
                _2156 = _2132 == 5u;
            }
            else
            {
                _2156 = true;
            }
            bool _2161;
            if (!_2156)
            {
                _2161 = _2132 == 7u;
            }
            else
            {
                _2161 = true;
            }
            bool _2166;
            if (!_2161)
            {
                _2166 = _2132 == 10u;
            }
            else
            {
                _2166 = true;
            }
            bool _2171;
            if (!_2166)
            {
                _2171 = _2132 >= 15u;
            }
            else
            {
                _2171 = true;
            }
            if (_2171)
            {
                float4 _2832;
                do
                {
                    float4 _2184 = gowakuBackdrop.read(uint2(int3(int2(floor(gl_FragCoord.xy)), 0).xy), 0);
                    float4 _2186 = _2184 * (1.0 - _437);
                    if (_2151)
                    {
                        _2832 = _2130 + _2186;
                        break;
                    }
                    if (_2132 == 5u)
                    {
                        _2832 = (_2130 * _2184.w) + _2186;
                        break;
                    }
                    if (_2132 == 7u)
                    {
                        _2832 = (_2130 * (1.0 - _2184.w)) + _2186;
                        break;
                    }
                    if (_2132 == 10u)
                    {
                        _2832 = ((_2130 * (1.0 - _2184.w)) + (_2184 * _2130.w)) + _2186;
                        break;
                    }
                    float _2213 = _2130.w;
                    if (_2213 <= 0.0)
                    {
                        _2832 = float4(0.0);
                        break;
                    }
                    float3 _2220 = fast::clamp(_2130.xyz / float3(_2213), float3(0.0), float3(1.0));
                    float _2221 = _2184.w;
                    float3 _2230;
                    if (_2221 > 0.0)
                    {
                        _2230 = fast::clamp(_2184.xyz / float3(_2221), float3(0.0), float3(1.0));
                    }
                    else
                    {
                        _2230 = float3(0.0);
                    }
                    float3 _2823;
                    do
                    {
                        if (_2132 == 15u)
                        {
                            _2823 = _2230 * _2220;
                            break;
                        }
                        if (_2132 == 16u)
                        {
                            float _2242 = _2220.x;
                            float _2255;
                            if (_2230.x <= 0.5)
                            {
                                _2255 = (_2242 * 2.0) * _2230.x;
                            }
                            else
                            {
                                float _2249 = (2.0 * _2230.x) - 1.0;
                                _2255 = (_2242 + _2249) - (_2242 * _2249);
                            }
                            float _2256 = _2220.y;
                            float _2269;
                            if (_2230.y <= 0.5)
                            {
                                _2269 = (_2256 * 2.0) * _2230.y;
                            }
                            else
                            {
                                float _2263 = (2.0 * _2230.y) - 1.0;
                                _2269 = (_2256 + _2263) - (_2256 * _2263);
                            }
                            float _2270 = _2220.z;
                            float _2283;
                            if (_2230.z <= 0.5)
                            {
                                _2283 = (_2270 * 2.0) * _2230.z;
                            }
                            else
                            {
                                float _2277 = (2.0 * _2230.z) - 1.0;
                                _2283 = (_2270 + _2277) - (_2270 * _2277);
                            }
                            _2823 = float3(_2255, _2269, _2283);
                            break;
                        }
                        if (_2132 == 17u)
                        {
                            _2823 = precise::min(_2230, _2220);
                            break;
                        }
                        if (_2132 == 18u)
                        {
                            _2823 = precise::max(_2230, _2220);
                            break;
                        }
                        if (_2132 == 19u)
                        {
                            float _2297 = _2220.x;
                            float _2311;
                            do
                            {
                                if (_2230.x <= 0.0)
                                {
                                    _2311 = 0.0;
                                    break;
                                }
                                float _2310;
                                if (_2297 >= 1.0)
                                {
                                    _2310 = 1.0;
                                }
                                else
                                {
                                    _2310 = precise::min(1.0, _2230.x / (1.0 - _2297));
                                }
                                _2311 = _2310;
                                break;
                            } while(false);
                            float _2313 = _2220.y;
                            float _2327;
                            do
                            {
                                if (_2230.y <= 0.0)
                                {
                                    _2327 = 0.0;
                                    break;
                                }
                                float _2326;
                                if (_2313 >= 1.0)
                                {
                                    _2326 = 1.0;
                                }
                                else
                                {
                                    _2326 = precise::min(1.0, _2230.y / (1.0 - _2313));
                                }
                                _2327 = _2326;
                                break;
                            } while(false);
                            float _2329 = _2220.z;
                            float _2343;
                            do
                            {
                                if (_2230.z <= 0.0)
                                {
                                    _2343 = 0.0;
                                    break;
                                }
                                float _2342;
                                if (_2329 >= 1.0)
                                {
                                    _2342 = 1.0;
                                }
                                else
                                {
                                    _2342 = precise::min(1.0, _2230.z / (1.0 - _2329));
                                }
                                _2343 = _2342;
                                break;
                            } while(false);
                            _2823 = float3(_2311, _2327, _2343);
                            break;
                        }
                        if (_2132 == 20u)
                        {
                            float _2349 = _2220.x;
                            float _2364;
                            do
                            {
                                if (_2230.x >= 1.0)
                                {
                                    _2364 = 1.0;
                                    break;
                                }
                                float _2363;
                                if (_2349 <= 0.0)
                                {
                                    _2363 = 0.0;
                                }
                                else
                                {
                                    _2363 = 1.0 - precise::min(1.0, (1.0 - _2230.x) / _2349);
                                }
                                _2364 = _2363;
                                break;
                            } while(false);
                            float _2366 = _2220.y;
                            float _2381;
                            do
                            {
                                if (_2230.y >= 1.0)
                                {
                                    _2381 = 1.0;
                                    break;
                                }
                                float _2380;
                                if (_2366 <= 0.0)
                                {
                                    _2380 = 0.0;
                                }
                                else
                                {
                                    _2380 = 1.0 - precise::min(1.0, (1.0 - _2230.y) / _2366);
                                }
                                _2381 = _2380;
                                break;
                            } while(false);
                            float _2383 = _2220.z;
                            float _2398;
                            do
                            {
                                if (_2230.z >= 1.0)
                                {
                                    _2398 = 1.0;
                                    break;
                                }
                                float _2397;
                                if (_2383 <= 0.0)
                                {
                                    _2397 = 0.0;
                                }
                                else
                                {
                                    _2397 = 1.0 - precise::min(1.0, (1.0 - _2230.z) / _2383);
                                }
                                _2398 = _2397;
                                break;
                            } while(false);
                            _2823 = float3(_2364, _2381, _2398);
                            break;
                        }
                        if (_2132 == 21u)
                        {
                            float _2404 = _2220.x;
                            float _2416;
                            if (_2404 <= 0.5)
                            {
                                _2416 = (_2230.x * 2.0) * _2404;
                            }
                            else
                            {
                                float _2410 = (2.0 * _2404) - 1.0;
                                _2416 = (_2230.x + _2410) - (_2230.x * _2410);
                            }
                            float _2418 = _2220.y;
                            float _2430;
                            if (_2418 <= 0.5)
                            {
                                _2430 = (_2230.y * 2.0) * _2418;
                            }
                            else
                            {
                                float _2424 = (2.0 * _2418) - 1.0;
                                _2430 = (_2230.y + _2424) - (_2230.y * _2424);
                            }
                            float _2432 = _2220.z;
                            float _2444;
                            if (_2432 <= 0.5)
                            {
                                _2444 = (_2230.z * 2.0) * _2432;
                            }
                            else
                            {
                                float _2438 = (2.0 * _2432) - 1.0;
                                _2444 = (_2230.z + _2438) - (_2230.z * _2438);
                            }
                            _2823 = float3(_2416, _2430, _2444);
                            break;
                        }
                        if (_2132 == 22u)
                        {
                            float _2450 = _2220.x;
                            float _2478;
                            do
                            {
                                if (_2450 <= 0.5)
                                {
                                    _2478 = _2230.x - (((1.0 - (2.0 * _2450)) * _2230.x) * (1.0 - _2230.x));
                                    break;
                                }
                                float _2472;
                                if (_2230.x <= 0.25)
                                {
                                    _2472 = ((((16.0 * _2230.x) - 12.0) * _2230.x) + 4.0) * _2230.x;
                                }
                                else
                                {
                                    _2472 = sqrt(_2230.x);
                                }
                                _2478 = _2230.x + (((2.0 * _2450) - 1.0) * (_2472 - _2230.x));
                                break;
                            } while(false);
                            float _2480 = _2220.y;
                            float _2508;
                            do
                            {
                                if (_2480 <= 0.5)
                                {
                                    _2508 = _2230.y - (((1.0 - (2.0 * _2480)) * _2230.y) * (1.0 - _2230.y));
                                    break;
                                }
                                float _2502;
                                if (_2230.y <= 0.25)
                                {
                                    _2502 = ((((16.0 * _2230.y) - 12.0) * _2230.y) + 4.0) * _2230.y;
                                }
                                else
                                {
                                    _2502 = sqrt(_2230.y);
                                }
                                _2508 = _2230.y + (((2.0 * _2480) - 1.0) * (_2502 - _2230.y));
                                break;
                            } while(false);
                            float _2510 = _2220.z;
                            float _2538;
                            do
                            {
                                if (_2510 <= 0.5)
                                {
                                    _2538 = _2230.z - (((1.0 - (2.0 * _2510)) * _2230.z) * (1.0 - _2230.z));
                                    break;
                                }
                                float _2532;
                                if (_2230.z <= 0.25)
                                {
                                    _2532 = ((((16.0 * _2230.z) - 12.0) * _2230.z) + 4.0) * _2230.z;
                                }
                                else
                                {
                                    _2532 = sqrt(_2230.z);
                                }
                                _2538 = _2230.z + (((2.0 * _2510) - 1.0) * (_2532 - _2230.z));
                                break;
                            } while(false);
                            _2823 = float3(_2478, _2508, _2538);
                            break;
                        }
                        if (_2132 == 23u)
                        {
                            _2823 = abs(_2230 - _2220);
                            break;
                        }
                        if (_2132 == 24u)
                        {
                            _2823 = (_2230 + _2220) - ((_2230 * 2.0) * _2220);
                            break;
                        }
                        if (_2132 == 25u)
                        {
                            float _2563 = _2220.x;
                            float _2564 = _2220.y;
                            float _2566 = _2220.z;
                            float _2567 = precise::min(precise::min(_2563, _2564), _2566);
                            float _2569 = precise::max(precise::max(_2563, _2564), _2566);
                            float3 _2580;
                            if (_2569 > _2567)
                            {
                                _2580 = ((_2220 - float3(_2567)) * (precise::max(precise::max(_2230.x, _2230.y), _2230.z) - precise::min(precise::min(_2230.x, _2230.y), _2230.z))) / float3(_2569 - _2567);
                            }
                            else
                            {
                                _2580 = float3(0.0);
                            }
                            float3 _2596 = _2580 + float3((((0.300000011920928955078125 * _2230.x) + (0.589999973773956298828125 * _2230.y)) + (0.10999999940395355224609375 * _2230.z)) - (((0.300000011920928955078125 * _2580.x) + (0.589999973773956298828125 * _2580.y)) + (0.10999999940395355224609375 * _2580.z)));
                            float _2597 = _2596.x;
                            float _2599 = _2596.y;
                            float _2602 = _2596.z;
                            float _2604 = ((0.300000011920928955078125 * _2597) + (0.589999973773956298828125 * _2599)) + (0.10999999940395355224609375 * _2602);
                            float _2606 = precise::min(precise::min(_2597, _2599), _2602);
                            float _2608 = precise::max(precise::max(_2597, _2599), _2602);
                            float3 _2619;
                            if (_2606 < 0.0)
                            {
                                float3 _2612 = float3(_2604);
                                _2619 = _2612 + (((_2596 - _2612) * _2604) / float3(_2604 - _2606));
                            }
                            else
                            {
                                _2619 = _2596;
                            }
                            float3 _2631;
                            if (_2608 > 1.0)
                            {
                                float3 _2623 = float3(_2604);
                                _2631 = _2623 + (((_2619 - _2623) * (1.0 - _2604)) / float3(_2608 - _2604));
                            }
                            else
                            {
                                _2631 = _2619;
                            }
                            _2823 = _2631;
                            break;
                        }
                        if (_2132 == 26u)
                        {
                            float _2635 = _2220.x;
                            float _2636 = _2220.y;
                            float _2638 = _2220.z;
                            float _2647 = precise::min(precise::min(_2230.x, _2230.y), _2230.z);
                            float _2649 = precise::max(precise::max(_2230.x, _2230.y), _2230.z);
                            float3 _2660;
                            if (_2649 > _2647)
                            {
                                _2660 = ((_2230 - float3(_2647)) * (precise::max(precise::max(_2635, _2636), _2638) - precise::min(precise::min(_2635, _2636), _2638))) / float3(_2649 - _2647);
                            }
                            else
                            {
                                _2660 = float3(0.0);
                            }
                            float3 _2676 = _2660 + float3((((0.300000011920928955078125 * _2230.x) + (0.589999973773956298828125 * _2230.y)) + (0.10999999940395355224609375 * _2230.z)) - (((0.300000011920928955078125 * _2660.x) + (0.589999973773956298828125 * _2660.y)) + (0.10999999940395355224609375 * _2660.z)));
                            float _2677 = _2676.x;
                            float _2679 = _2676.y;
                            float _2682 = _2676.z;
                            float _2684 = ((0.300000011920928955078125 * _2677) + (0.589999973773956298828125 * _2679)) + (0.10999999940395355224609375 * _2682);
                            float _2686 = precise::min(precise::min(_2677, _2679), _2682);
                            float _2688 = precise::max(precise::max(_2677, _2679), _2682);
                            float3 _2699;
                            if (_2686 < 0.0)
                            {
                                float3 _2692 = float3(_2684);
                                _2699 = _2692 + (((_2676 - _2692) * _2684) / float3(_2684 - _2686));
                            }
                            else
                            {
                                _2699 = _2676;
                            }
                            float3 _2711;
                            if (_2688 > 1.0)
                            {
                                float3 _2703 = float3(_2684);
                                _2711 = _2703 + (((_2699 - _2703) * (1.0 - _2684)) / float3(_2688 - _2684));
                            }
                            else
                            {
                                _2711 = _2699;
                            }
                            _2823 = _2711;
                            break;
                        }
                        if (_2132 == 27u)
                        {
                            float3 _2733 = _2220 + float3((((0.300000011920928955078125 * _2230.x) + (0.589999973773956298828125 * _2230.y)) + (0.10999999940395355224609375 * _2230.z)) - (((0.300000011920928955078125 * _2220.x) + (0.589999973773956298828125 * _2220.y)) + (0.10999999940395355224609375 * _2220.z)));
                            float _2734 = _2733.x;
                            float _2736 = _2733.y;
                            float _2739 = _2733.z;
                            float _2741 = ((0.300000011920928955078125 * _2734) + (0.589999973773956298828125 * _2736)) + (0.10999999940395355224609375 * _2739);
                            float _2743 = precise::min(precise::min(_2734, _2736), _2739);
                            float _2745 = precise::max(precise::max(_2734, _2736), _2739);
                            float3 _2756;
                            if (_2743 < 0.0)
                            {
                                float3 _2749 = float3(_2741);
                                _2756 = _2749 + (((_2733 - _2749) * _2741) / float3(_2741 - _2743));
                            }
                            else
                            {
                                _2756 = _2733;
                            }
                            float3 _2768;
                            if (_2745 > 1.0)
                            {
                                float3 _2760 = float3(_2741);
                                _2768 = _2760 + (((_2756 - _2760) * (1.0 - _2741)) / float3(_2745 - _2741));
                            }
                            else
                            {
                                _2768 = _2756;
                            }
                            _2823 = _2768;
                            break;
                        }
                        float3 _2787 = _2230 + float3((((0.300000011920928955078125 * _2220.x) + (0.589999973773956298828125 * _2220.y)) + (0.10999999940395355224609375 * _2220.z)) - (((0.300000011920928955078125 * _2230.x) + (0.589999973773956298828125 * _2230.y)) + (0.10999999940395355224609375 * _2230.z)));
                        float _2788 = _2787.x;
                        float _2790 = _2787.y;
                        float _2793 = _2787.z;
                        float _2795 = ((0.300000011920928955078125 * _2788) + (0.589999973773956298828125 * _2790)) + (0.10999999940395355224609375 * _2793);
                        float _2797 = precise::min(precise::min(_2788, _2790), _2793);
                        float _2799 = precise::max(precise::max(_2788, _2790), _2793);
                        float3 _2810;
                        if (_2797 < 0.0)
                        {
                            float3 _2803 = float3(_2795);
                            _2810 = _2803 + (((_2787 - _2803) * _2795) / float3(_2795 - _2797));
                        }
                        else
                        {
                            _2810 = _2787;
                        }
                        float3 _2822;
                        if (_2799 > 1.0)
                        {
                            float3 _2814 = float3(_2795);
                            _2822 = _2814 + (((_2810 - _2814) * (1.0 - _2795)) / float3(_2799 - _2795));
                        }
                        else
                        {
                            _2822 = _2810;
                        }
                        _2823 = _2822;
                        break;
                    } while(false);
                    _2832 = float4(((_2220 * (1.0 - _2221)) + (fast::clamp(_2823, float3(0.0), float3(1.0)) * _2221)) * _2213, _2213);
                    break;
                } while(false);
                _2833 = _2832;
                break;
            }
            _2833 = _2130;
            break;
        } while(false);
        _2834 = _2833;
        break;
    } while(false);
    out.out_var_SV_Target = _2834;
    return out;
}

