// objects.hlsl: High-craft GPU 3D raymarched SDF models matching the Screeps concept sheet.
// - Volumetric emissive bloom (cyan & yellow halos) + local colored bounce light (GI).
// - Zero-cost tetrahedral Laplacian curvature for crisp steel-blue bevel highlights & dark crevice lines.
// - Layered translucent-core shading for crystals & energy cubes + vertical gradient faction domes.
//
// Params:
//   params[0] = (kind, cosYaw, sinYaw, energyRatio)
//   params[1] = (colR, colG, colB, flags)
//               creep flags: 0=harvester, 1=hauler, 2=builder, 3=upgrader, 4=scout, 5=defender/combat,
//                            6=dismantler, 7=healer/medic, 8=skirmisher, 9=claimer/reserver,
//                            10=mineralHarvester, 11=pioneer/remoteBuilder
//               spawn flags: 4=actively spawning
//               lab flags: the fraction of its mineral capacity filled
//               factory and deposit flags: the fraction of its cooldown left
//   params[2] = (anchorX, anchorY, scalePx, 0)

float smin(float a, float b, float k) {
    float h = clamp(0.5 + 0.5 * (b - a) / k, 0.0, 1.0);
    return lerp(b, a, h) - k * h * (1.0 - h);
}

float smax(float a, float b, float k) {
    return -smin(-a, -b, k);
}

float sdEllipsoid(float3 p, float3 r) {
    float k0 = length(p / r);
    float k1 = length(p / (r * r));
    return k0 * (k0 - 1.0) / max(k1, 1e-4);
}

float sdCapsule(float3 p, float3 a, float3 b, float r) {
    float3 pa = p - a, ba = b - a;
    float h = clamp(dot(pa, ba) / max(dot(ba, ba), 1e-5), 0.0, 1.0);
    return length(pa - ba * h) - r;
}

float sdRoundBox(float3 p, float3 b, float r) {
    float3 q = abs(p) - b;
    return length(max(q, 0.0)) + min(max(q.x, max(q.y, q.z)), 0.0) - r;
}

float sdPyramid4(float3 p, float w, float h) {
    float3 q = p;
    q.xz = abs(q.xz);
    float m = max(q.x, q.z);
    float slope = (m - w * (1.0 - clamp(q.y / max(h, 0.01), 0.0, 1.0))) * 0.7071;
    return max(slope, max(q.y - h, -q.y));
}

float sdOctahedron(float3 p, float s) {
    p = abs(p);
    return (p.x + p.y + p.z - s) * 0.57735027;
}

// A hexagonal crystal standing on y = 0: a column of flat-to-flat radius r up to h, then a
// six-faced point tip high. A bound rather than an exact distance, which is close enough here.
float sdCrystal(float3 p, float r, float h, float tip) {
    float2 a = abs(p.xz);
    float hexR = max(a.x * 0.8660254 + a.y * 0.5, a.y);
    float tipD = (hexR * tip + (p.y - h - tip) * r) * rsqrt(tip * tip + r * r);
    return max(max(hexR - r, -p.y), tipD);
}

float sdTorus(float3 p, float2 tr) {
    float2 q = float2(length(p.xz) - tr.x, p.y);
    return length(q) - tr.y;
}

float2 rot2(float2 p, float a) {
    float c = cos(a), s = sin(a);
    return float2(p.x * c - p.y * s, p.x * s + p.y * c);
}

// materialID:
//   0 = dark slate armor / architecture
//   1 = faction dome (vertical cerulean gradient)
//   2 = glowing warm yellow energy (white-hot core + amber rim)
//   3 = glowing electric cyan crystal / neon / holo
//   4 = brushed metallic steel (claws, crane, barrel)
//   5 = glowing neon magenta/violet (Spawn well, Claimer spire/halo, Mineral/Extractor crystals)
//   6 = glowing emerald healing green (Healer/Medic cross & emitter tips)
//   7 = glowing fiery siege orange (Dismantler rotary saw core & teeth, ruin embers & flames)
//   8 = charred soot (ruined tower)
//   9 = glowing mineral in the object colour (lab contents and rim, mineral crystals)
//  10 = pale crystal in the object colour, lighter at its core (deposit crystals)
//  11 = lit strip in the object colour (deposit ring)
//  12 = glowing crimson power (power bank crystal, power spawn core, their lit arcs)
//
// mapScene returns float4(minDist, matID, dYellowEmissive, dCyanEmissive)
void addMat(inout float4 res, float d, float matID) {
    if (d < res.x) {
        res.x = d;
        res.y = matID;
    }
    if (matID > 1.5 && matID < 2.5) {
        res.z = min(res.z, d);
    } else if ((matID > 2.5 && matID < 3.5) || (matID > 9.5 && matID < 10.5) || matID > 11.5) {
        res.w = min(res.w, d);
    }
}

float4 mapScene(float3 p, float kind, float energy, float flags, float t) {
    float4 res = float4(1e5, 0.0, 1e5, 1e5);

    // 1. SPAWN: Two-tier beveled plinth + 4 corner brackets + magenta trim + recessed well + levitating cyan crystal
    if (kind < 1.5) {
        float bob = sin(t * 2.6) * 0.045;
        float3 ap = float3(abs(p.x), p.y, abs(p.z));

        // Stepped base plinth with corner armor tabs
        float plinth = sdRoundBox(p - float3(0.0, 0.08, 0.0), float3(0.74, 0.08, 0.74), 0.025);
        float deck = sdRoundBox(p - float3(0.0, 0.30, 0.0), float3(0.54, 0.16, 0.54), 0.025);
        float well = sdRoundBox(p - float3(0.0, 0.46, 0.0), float3(0.32, 0.14, 0.32), 0.02);
        float hull = min(plinth, max(deck, -well));

        // 4 raised corner armor brackets framing the crystal well
        float bracket = sdRoundBox(ap - float3(0.46, 0.38, 0.46), float3(0.13, 0.16, 0.13), 0.02);
        float cornerPad = sdRoundBox(ap - float3(0.68, 0.09, 0.68), float3(0.11, 0.09, 0.11), 0.02);
        hull = min(hull, min(bracket, cornerPad));

        // Neon magenta-violet trim wrapping upper deck (flashes yellow when actively spawning)
        float mTrim = sdRoundBox(p - float3(0.0, 0.31, 0.0), float3(0.555, 0.032, 0.555), 0.01);
        // Cyan energy strip around lower plinth + glowing inner well floor
        float baseTrim = sdRoundBox(p - float3(0.0, 0.10, 0.0), float3(0.755, 0.022, 0.755), 0.008);
        float pool = sdRoundBox(p - float3(0.0, 0.36, 0.0), float3(0.28, 0.03, 0.28), 0.01);

        // Crisp faceted floating cyan diamond crystal
        float3 cp = p - float3(0.0, 0.90 + bob, 0.0);
        cp.xz = rot2(cp.xz, t * 0.75);
        float crystal = sdOctahedron(cp * float3(1.18, 0.62, 1.18), 0.35) * 0.70;

        addMat(res, hull, 0.0);
        addMat(res, mTrim, (flags > 3.5) ? 2.0 : 5.0);
        addMat(res, min(baseTrim, min(pool, crystal)), 3.0);
        return res;
    }

    // 2. CONTROLLER: Circular concentric dark-slate stepped dais + glowing cyan rings + floating crystal!
    if (kind < 2.5) {
        float bob = sin(t * 2.2) * 0.05;
        float rXZ = length(p.xz);

        // Two-tier circular beveled plinth with recessed outer & inner cyan energy rings
        float baseDisc = max(rXZ - 0.74, abs(p.y - 0.08) - 0.08);
        float upperDisc = max(rXZ - 0.50, abs(p.y - 0.19) - 0.06);
        float centerPad = max(rXZ - 0.24, abs(p.y - 0.25) - 0.04);

        // 4 cardinal dark-slate armor ribs bridging the rings
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float ribX = sdRoundBox(ap - float3(0.46, 0.18, 0.0), float3(0.24, 0.065, 0.075), 0.015);
        float ribZ = sdRoundBox(ap - float3(0.0, 0.18, 0.46), float3(0.075, 0.065, 0.24), 0.015);
        float hull = min(min(baseDisc, upperDisc), min(centerPad, min(ribX, ribZ)));

        // Glowing concentric cyan rings + luminous center emitter pad
        float ringOuter = sdTorus(p - float3(0.0, 0.165, 0.0), float2(0.60, 0.030));
        float ringInner = sdTorus(p - float3(0.0, 0.255, 0.0), float2(0.36, 0.028));
        float coreGlow = max(rXZ - 0.17, abs(p.y - 0.295) - 0.018);

        // Tall levitating faceted cyan diamond crystal above the emitter
        float3 cp = p - float3(0.0, 0.96 + bob, 0.0);
        cp.xz = rot2(cp.xz, t * 0.85);
        float crystal = sdOctahedron(cp * float3(1.22, 0.56, 1.22), 0.34) * 0.68;

        addMat(res, hull, 0.0);
        addMat(res, min(min(ringOuter, ringInner), min(coreGlow, crystal)), 3.0);
        return res;
    }

    // 3. SOURCE: Dark basalt plinth with glowing golden crystal pyramids
    if (kind < 3.5) {
        float pulse = 0.5 + 0.5 * sin(t * 2.4);
        float rock = sdRoundBox(p - float3(0.0, 0.09, 0.0), float3(0.58, 0.09, 0.58), 0.035);
        float k1 = sdPyramid4(p - float3(-0.12, 0.13, 0.04), 0.27, 0.90 + 0.04 * pulse);
        float k2 = sdPyramid4(p - float3(0.20, 0.13, -0.08), 0.21, 0.66);
        float k3 = sdPyramid4(p - float3(0.06, 0.13, 0.22), 0.17, 0.50);
        addMat(res, rock, 0.0);
        addMat(res, min(k1, min(k2, k3)), 2.0);
        return res;
    }

    // 4. MINERAL: a faceted basalt geode split open at the top, its hollow packed with crystals
    // in the mineral's colour (the object colour, material 9). flags is 1 while the mineral holds
    // any, 0 while it regenerates, when the crystals are dull metal.
    if (kind < 4.5) {
        float3 q = p - float3(0.0, 0.25, 0.0);
        float outer = sdEllipsoid(q, float3(0.54, 0.44, 0.52));
        outer = max(outer, dot(q, normalize(float3(0.80, 0.35, 0.20))) - 0.44);
        outer = max(outer, dot(q, normalize(float3(-0.70, 0.40, 0.45))) - 0.44);
        outer = max(outer, dot(q, normalize(float3(0.15, 0.30, -0.90))) - 0.44);
        outer = max(outer, dot(q, normalize(float3(-0.45, 0.25, -0.75))) - 0.45);
        outer = max(outer, dot(q, normalize(float3(0.50, 0.20, 0.80))) - 0.45);
        outer = max(outer, -p.y);
        float inner = sdEllipsoid(q - float3(0.0, 0.06, 0.0), float3(0.42, 0.36, 0.40));
        float ang = atan2(q.z, q.x);
        float rim = 0.08 + 0.06 * sin(ang * 5.0) + 0.03 * sin(ang * 11.0 + 1.3);
        float shell = max(max(outer, -inner), q.y - rim);

        float3 c0 = q - float3(0.0, 0.16, 0.0);
        float k0 = sdOctahedron(c0 * float3(1.8, 1.0, 1.8), 0.46) * 0.55;
        float3 c1 = q - float3(0.17, 0.10, 0.08);
        c1.xy = rot2(c1.xy, 0.45);
        float k1 = sdOctahedron(c1 * float3(1.9, 1.0, 1.9), 0.34) * 0.52;
        float3 c2 = q - float3(-0.16, 0.09, 0.10);
        c2.xy = rot2(c2.xy, -0.50);
        float k2 = sdOctahedron(c2 * float3(1.9, 1.0, 1.9), 0.32) * 0.52;
        float3 c3 = q - float3(0.04, 0.08, -0.18);
        c3.yz = rot2(c3.yz, 0.50);
        float k3 = sdOctahedron(c3 * float3(1.9, 1.0, 1.9), 0.30) * 0.52;
        float3 c4 = q - float3(-0.13, 0.03, -0.10);
        c4.xy = rot2(c4.xy, -0.35);
        c4.yz = rot2(c4.yz, 0.35);
        float k4 = sdOctahedron(c4 * float3(2.0, 1.0, 2.0), 0.26) * 0.5;
        float3 c5 = q - float3(0.19, 0.03, -0.11);
        c5.xy = rot2(c5.xy, 0.40);
        c5.yz = rot2(c5.yz, 0.40);
        float k5 = sdOctahedron(c5 * float3(2.0, 1.0, 2.0), 0.24) * 0.5;
        float crystals = max(min(min(min(k0, k1), min(k2, k3)), min(k4, k5)), inner + 0.02);
        crystals = min(crystals, k0);

        addMat(res, shell, 0.0);
        addMat(res, crystals, (flags > 0.5) ? 9.0 : 4.0);
        return res;
    }

    // 5. EXTENSION: Beveled square dark-slate pad + 4 corner tabs + recessed socket + glowing yellow cube!
    if (kind < 5.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float pad = sdRoundBox(p - float3(0.0, 0.08, 0.0), float3(0.47, 0.08, 0.47), 0.022);
        float tab = sdRoundBox(ap - float3(0.42, 0.09, 0.42), float3(0.09, 0.08, 0.09), 0.018);
        float collar = sdRoundBox(p - float3(0.0, 0.17, 0.0), float3(0.28, 0.04, 0.28), 0.015);
        float hull = min(min(pad, tab), collar);

        float trim = sdRoundBox(p - float3(0.0, 0.10, 0.0), float3(0.485, 0.018, 0.485), 0.006);
        float cubeH = 0.13 + 0.13 * energy;
        float cube = sdRoundBox(p - float3(0.0, 0.20 + cubeH * 0.62, 0.0), float3(0.21, cubeH, 0.21), 0.028);

        addMat(res, hull, 0.0);
        addMat(res, trim, 3.0);
        addMat(res, cube, (energy > 0.05) ? 2.0 : 4.0);
        return res;
    }

    // 6. TOWER: Beveled plinth with 4 cyan corner lights + armored neck + chamfered turret head with yellow optics!
    if (kind < 6.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float base = sdRoundBox(p - float3(0.0, 0.10, 0.0), float3(0.60, 0.10, 0.60), 0.025);
        float plinth2 = sdRoundBox(p - float3(0.0, 0.21, 0.0), float3(0.42, 0.07, 0.42), 0.02);
        float neck = sdRoundBox(p - float3(-0.05, 0.48, 0.0), float3(0.18, 0.24, 0.20), 0.025);
        float head = sdRoundBox(p - float3(0.06, 0.80, 0.0), float3(0.30, 0.19, 0.25), 0.035);
        float hull = min(min(base, plinth2), min(neck, head));

        // 4 cyan corner indicator strips on base
        float cLight = sdRoundBox(ap - float3(0.44, 0.12, 0.61), float3(0.11, 0.022, 0.015), 0.006);
        float cLight2 = sdRoundBox(ap - float3(0.61, 0.12, 0.44), float3(0.015, 0.022, 0.11), 0.006);

        // Brushed-metal rail barrel + yellow side optic bars & muzzle tip
        float barrel = sdRoundBox(p - float3(0.44, 0.78, 0.0), float3(0.20, 0.09, 0.12), 0.02);
        float optic = sdRoundBox(float3(p.x, p.y, abs(p.z)) - float3(0.12, 0.83, 0.245), float3(0.13, 0.07, 0.03), 0.012);
        float muzzle = sdRoundBox(p - float3(0.65, 0.78, 0.0), float3(0.035, 0.065, 0.09), 0.012);

        addMat(res, hull, 0.0);
        addMat(res, barrel, 4.0);
        addMat(res, min(cLight, cLight2), 3.0);
        addMat(res, min(optic, muzzle), 2.0);
        return res;
    }

    // 7. STORAGE / TERMINAL: Heavy ribbed bunker with 3 raised armor arches, 4 glowing yellow cargo bays & cyan base!
    if (kind < 7.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float base = sdRoundBox(p - float3(0.0, 0.09, 0.0), float3(0.68, 0.09, 0.68), 0.025);
        float baseTrim = sdRoundBox(p - float3(0.0, 0.11, 0.0), float3(0.695, 0.022, 0.695), 0.008);
        float body = sdRoundBox(p - float3(0.0, 0.38, 0.0), float3(0.52, 0.23, 0.54), 0.035);

        // 3 raised dark-slate armor ribs arching across the roof
        float ribCenter = sdRoundBox(p - float3(0.0, 0.43, 0.0), float3(0.56, 0.25, 0.07), 0.02);
        float ribOuter  = sdRoundBox(ap - float3(0.0, 0.43, 0.46), float3(0.56, 0.25, 0.08), 0.02);
        float ribSpine  = sdRoundBox(p - float3(0.0, 0.63, 0.0), float3(0.06, 0.07, 0.55), 0.018);
        float hull = min(min(base, body), min(min(ribCenter, ribOuter), ribSpine));

        // 4 glowing yellow cargo cells seated crisply between the armor ribs + side status bars
        float topCell = sdRoundBox(ap - float3(0.24, 0.64, 0.23), float3(0.14, 0.055, 0.13), 0.016);
        float sideCell = sdRoundBox(ap - float3(0.54, 0.38, 0.23), float3(0.035, 0.12, 0.13), 0.012);

        addMat(res, hull, 0.0);
        addMat(res, baseTrim, 3.0);
        addMat(res, min(topCell, sideCell), 2.0);
        return res;
    }

    // 8. CONTAINER: Heavy beveled dark-slate industrial cargo crate with corner armor posts & yellow gauge bars!
    if (kind < 8.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float base = sdRoundBox(p - float3(0.0, 0.06, 0.0), float3(0.47, 0.06, 0.47), 0.02);
        float body = sdRoundBox(p - float3(0.0, 0.24, 0.0), float3(0.41, 0.17, 0.41), 0.025);
        float lid = sdRoundBox(p - float3(0.0, 0.42, 0.0), float3(0.44, 0.045, 0.44), 0.02);
        float post = sdRoundBox(ap - float3(0.39, 0.24, 0.39), float3(0.065, 0.18, 0.065), 0.015);
        float hull = min(min(base, body), min(lid, post));

        // Top lid recessed dark-slate trim + twin glowing yellow status bars
        float fillW = 0.08 + 0.15 * max(energy, 0.12);
        float topBar = sdRoundBox(ap - float3(0.16, 0.47, 0.0), float3(0.05, 0.02, 0.22), 0.008);
        // Side recessed glowing yellow energy gauge bars on all 4 faces
        float sideX = sdRoundBox(ap - float3(0.425, 0.24, 0.0), float3(0.022, 0.045, fillW), 0.008);
        float sideZ = sdRoundBox(ap - float3(0.0, 0.24, 0.425), float3(fillW, 0.045, 0.022), 0.008);
        float sideLoX = sdRoundBox(ap - float3(0.425, 0.14, 0.0), float3(0.02, 0.022, 0.22), 0.006);
        float sideLoZ = sdRoundBox(ap - float3(0.0, 0.14, 0.425), float3(0.22, 0.022, 0.02), 0.006);

        addMat(res, hull, 0.0);
        addMat(res, min(sideLoX, sideLoZ), 4.0);
        if (energy > 0.02) {
            addMat(res, min(topBar, min(sideX, sideZ)), 2.0);
        } else {
            addMat(res, topBar, 4.0);
        }
        return res;
    }

    // 9. CREEP: Rounded gradient faction dome + dark base collar + recessed cap socket + role hardware!
    // flags: 0=harvester, 1=hauler, 2=builder, 3=upgrader, 4=scout, 5=defender/combat
    if (kind < 9.5) {
        float hover = 0.06 + 0.02 * sin(t * 3.4);
        float3 q = p - float3(0.0, hover, 0.0);

        // SCOUT (flags == 4): Sleek aerodynamic teardrop pod + twin swept angular wings + twin cyan tips
        if (flags > 3.5 && flags < 4.5) {
            float pod = sdEllipsoid(q - float3(0.02, 0.26, 0.0), float3(0.38, 0.21, 0.29));
            float collar = sdEllipsoid(q - float3(0.0, 0.13, 0.0), float3(0.34, 0.08, 0.27));
            float cap = sdEllipsoid(q - float3(0.0, 0.44, 0.0), float3(0.15, 0.075, 0.13));
            float3 az = float3(q.x, q.y, abs(q.z));
            float3 wp = az - float3(-0.08, 0.27, 0.37);
            wp.xz = rot2(wp.xz, 0.22);
            float wing = sdRoundBox(wp, float3(0.38, 0.075, 0.09), 0.025);
            float tip = sdCapsule(az, float3(0.22, 0.21, 0.23), float3(0.48, 0.19, 0.25), 0.05);
            addMat(res, pod, 1.0);
            addMat(res, min(collar, wing), 0.0);
            addMat(res, cap, 2.0);
            addMat(res, tip, 3.0);
            return res;
        }

        // HAULER (flags == 1): Rounded periwinkle-blue cab dome + dark-slate flatbed with crisp cyan trim & yellow cube!
        if (flags > 0.5 && flags < 1.5) {
            float dome = sdEllipsoid(q - float3(0.25, 0.24, 0.0), float3(0.31, 0.24, 0.31));
            dome = smax(dome, -q.y + 0.04, 0.025);
            float collar = sdEllipsoid(q - float3(0.25, 0.09, 0.0), float3(0.32, 0.07, 0.32));
            float bed = sdRoundBox(q - float3(-0.22, 0.19, 0.0), float3(0.33, 0.15, 0.33), 0.028);
            float cradle = sdRoundBox(q - float3(-0.22, 0.34, 0.0), float3(0.24, 0.035, 0.24), 0.014);
            // Proud razor-thin cyan highlight strip along the dark-slate flatbed
            float trim = sdRoundBox(q - float3(-0.22, 0.15, 0.0), float3(0.362, 0.015, 0.362), 0.006);

            addMat(res, dome, 1.0);
            addMat(res, min(collar, min(bed, cradle)), 0.0);
            addMat(res, trim, 3.0);
            if (energy > 0.02) {
                float cubeH = 0.09 + 0.09 * energy;
                float cube = sdRoundBox(q - float3(-0.22, 0.37 + cubeH * 0.72, 0.0), float3(0.19, cubeH, 0.19), 0.025);
                addMat(res, cube, 2.0);
            } else {
                // Empty bay: sleek low warm-amber indicator pad instead of a tall grey block
                float pad = sdRoundBox(q - float3(-0.22, 0.385, 0.0), float3(0.16, 0.02, 0.16), 0.008);
                addMat(res, pad, 2.0);
            }
            return res;
        }

        // PIONEER / REMOTE BUILDER (flags == 11): Ruggedized chassis + amber beacon antenna + side cargo pack + wrench arm
        if (flags > 10.5) {
            float dome = sdEllipsoid(q - float3(0.0, 0.27, 0.0), float3(0.36, 0.28, 0.36));
            dome = smax(dome, -q.y + 0.04, 0.025);
            float collar = sdEllipsoid(q - float3(0.0, 0.09, 0.0), float3(0.38, 0.075, 0.38));
            float pack = sdRoundBox(q - float3(-0.30, 0.25, 0.0), float3(0.16, 0.17, 0.24), 0.03);
            float packStrip = sdRoundBox(q - float3(-0.46, 0.25, 0.0), float3(0.02, 0.07, 0.14), 0.008);
            float mast = sdCapsule(q, float3(-0.28, 0.42, 0.14), float3(-0.28, 0.80, 0.14), 0.024);
            float beacon = length(q - float3(-0.28, 0.84, 0.14)) - 0.062;
            float arm1 = sdCapsule(q, float3(0.10, 0.34, 0.30), float3(0.34, 0.50, 0.30), 0.055);
            float arm2 = sdCapsule(q, float3(0.34, 0.50, 0.30), float3(0.55, 0.30, 0.22), 0.048);
            float jaw1 = sdCapsule(q, float3(0.55, 0.30, 0.22), float3(0.67, 0.24, 0.28), 0.036);
            float jaw2 = sdCapsule(q, float3(0.55, 0.30, 0.22), float3(0.67, 0.19, 0.14), 0.036);
            addMat(res, dome, 1.0);
            addMat(res, min(collar, pack), 0.0);
            addMat(res, min(mast, min(min(arm1, arm2), min(jaw1, jaw2))), 4.0);
            addMat(res, min(packStrip, beacon), 2.0);
            return res;
        }

        // MINERAL HARVESTER (flags == 10): Armored chassis + glowing violet crystal canisters + conical crystal drill
        if (flags > 9.5) {
            float body = sdRoundBox(q - float3(-0.08, 0.27, 0.0), float3(0.36, 0.21, 0.28), 0.06);
            float collar = sdEllipsoid(q - float3(-0.04, 0.09, 0.0), float3(0.40, 0.075, 0.34));
            float3 az = float3(q.x, q.y, abs(q.z));
            float canister = sdCapsule(az, float3(-0.30, 0.28, 0.26), float3(0.06, 0.28, 0.26), 0.105);
            float shroud = sdCapsule(q, float3(0.22, 0.24, 0.0), float3(0.38, 0.24, 0.0), 0.16);
            // Tapered conical crystal auger pointing along +X
            float3 dp = q - float3(0.40, 0.24, 0.0);
            float drillFrac = clamp(dp.x / 0.34, 0.0, 1.0);
            float drillR = lerp(0.135, 0.02, drillFrac);
            float drill = max(length(dp.yz) - drillR, max(-dp.x, dp.x - 0.34));
            addMat(res, min(body, collar), 0.0);
            addMat(res, shroud, 4.0);
            addMat(res, min(canister, drill), 5.0);
            return res;
        }

        // CLAIMER / RESERVER (flags == 9): Tiered faction dome + tall central violet crystal spire + floating magenta halo
        if (flags > 8.5) {
            float base = sdEllipsoid(q - float3(0.0, 0.10, 0.0), float3(0.42, 0.085, 0.42));
            float dome = sdEllipsoid(q - float3(0.0, 0.26, 0.0), float3(0.35, 0.24, 0.35));
            dome = smax(dome, -q.y + 0.05, 0.025);
            float ringBase = sdTorus(q - float3(0.0, 0.40, 0.0), float2(0.22, 0.042));
            // Tall central purple crystal spire
            float3 sp = q - float3(0.0, 0.42, 0.0);
            float spire = sdPyramid4(sp, 0.125, 0.54);
            // Floating rotating magenta energy halo ring around the spire
            float3 hp = q - float3(0.0, 0.66 + 0.025 * sin(t * 3.8), 0.0);
            hp.xz = rot2(hp.xz, t * 1.4);
            float halo = sdTorus(hp, float2(0.32, 0.028));
            addMat(res, base, 0.0);
            addMat(res, dome, 1.0);
            addMat(res, ringBase, 4.0);
            addMat(res, min(spire, halo), 5.0);
            return res;
        }

        // SKIRMISHER (flags == 8): Agile faction dome + slate shoulder pods + twin forward cyan-vented railguns
        if (flags > 7.5) {
            float dome = sdEllipsoid(q - float3(-0.04, 0.27, 0.0), float3(0.33, 0.25, 0.31));
            dome = smax(dome, -q.y + 0.04, 0.025);
            float collar = sdEllipsoid(q - float3(-0.04, 0.09, 0.0), float3(0.35, 0.07, 0.33));
            float3 az = float3(q.x, q.y, abs(q.z));
            float pod = sdRoundBox(az - float3(-0.06, 0.27, 0.34), float3(0.20, 0.14, 0.095), 0.03);
            float barrel = sdRoundBox(az - float3(0.32, 0.27, 0.33), float3(0.30, 0.055, 0.055), 0.018);
            float muzzle = sdRoundBox(az - float3(0.46, 0.27, 0.33), float3(0.14, 0.026, 0.062), 0.008);
            float cap = sdEllipsoid(q - float3(-0.04, 0.49, 0.0), float3(0.14, 0.055, 0.14));
            addMat(res, dome, 1.0);
            addMat(res, min(collar, pod), 0.0);
            addMat(res, barrel, 4.0);
            addMat(res, min(muzzle, cap), 3.0);
            return res;
        }

        // HEALER / MEDIC (flags == 7): Clean support dome + glowing emerald top cross + twin green nanite emitters
        if (flags > 6.5) {
            float dome = sdEllipsoid(q - float3(0.0, 0.27, 0.0), float3(0.38, 0.28, 0.38));
            dome = smax(dome, -q.y + 0.04, 0.025);
            float collar = sdEllipsoid(q - float3(0.0, 0.09, 0.0), float3(0.40, 0.075, 0.40));
            // Glowing emerald medical cross recessed on crown
            float cross1 = sdRoundBox(q - float3(0.0, 0.52, 0.0), float3(0.17, 0.035, 0.055), 0.012);
            float cross2 = sdRoundBox(q - float3(0.0, 0.52, 0.0), float3(0.055, 0.035, 0.17), 0.012);
            float3 az = float3(q.x, q.y, abs(q.z));
            float pod = sdRoundBox(az - float3(0.02, 0.22, 0.39), float3(0.16, 0.10, 0.085), 0.025);
            float nozzle = sdCapsule(az, float3(0.16, 0.22, 0.39), float3(0.36, 0.20, 0.36), 0.042);
            float tip = length(az - float3(0.41, 0.19, 0.35)) - 0.058;
            addMat(res, dome, 1.0);
            addMat(res, min(collar, pod), 0.0);
            addMat(res, nozzle, 4.0);
            addMat(res, min(min(cross1, cross2), tip), 6.0);
            return res;
        }

        // DISMANTLER (flags == 6): Heavy siege chassis + amber vents + front yoke + spinning orange rotary demolition saw!
        if (flags > 5.5) {
            float hull = sdRoundBox(q - float3(-0.10, 0.27, 0.0), float3(0.34, 0.20, 0.29), 0.05);
            float collar = sdEllipsoid(q - float3(-0.08, 0.09, 0.0), float3(0.38, 0.075, 0.34));
            float3 az = float3(q.x, q.y, abs(q.z));
            float vent = sdRoundBox(az - float3(-0.14, 0.27, 0.32), float3(0.14, 0.08, 0.03), 0.012);
            float yoke = sdCapsule(az, float3(0.16, 0.24, 0.24), float3(0.42, 0.24, 0.14), 0.052);
            // Spinning circular saw blade in XY plane at front (x = 0.48)
            float3 sp = q - float3(0.46, 0.24, 0.0);
            sp.xy = rot2(sp.xy, t * 4.5);
            float ang = atan2(sp.y, sp.x);
            float tooth = 0.032 * sin(ang * 10.0);
            float bladeDisc = max(length(sp.xy) - (0.22 + tooth), abs(sp.z) - 0.032);
            float bladeHub = max(length(sp.xy) - 0.095, abs(sp.z) - 0.055);
            addMat(res, min(hull, collar), 0.0);
            addMat(res, yoke, 4.0);
            addMat(res, vent, 2.0);
            addMat(res, min(bladeDisc, bladeHub), 7.0);
            return res;
        }

        // Common rounded faction dome + dark base collar + recessed cap bezel + glowing yellow top cap
        float dome = sdEllipsoid(q - float3(0.0, 0.28, 0.0), float3(0.38, 0.31, 0.38));
        dome = smax(dome, -q.y + 0.04, 0.025);
        float collar = sdEllipsoid(q - float3(0.0, 0.09, 0.0), float3(0.39, 0.075, 0.39));
        float bezel = sdEllipsoid(q - float3(0.0, 0.54, 0.0), float3(0.21, 0.065, 0.21));
        float cap = sdEllipsoid(q - float3(0.0, 0.57, 0.0), float3(0.17, 0.085, 0.17));

        addMat(res, dome, 1.0);
        addMat(res, min(collar, bezel), 0.0);
        addMat(res, cap, 2.0);

        // DEFENDER / COMBAT (flags >= 5): Heavy curved slate pauldrons + kite riot shield with cyan emblem!
        if (flags >= 4.5) {
            float3 az = float3(q.x, q.y, abs(q.z));
            float pauldron = sdRoundBox(az - float3(-0.04, 0.30, 0.40), float3(0.22, 0.25, 0.095), 0.038);
            float shield = sdRoundBox(q - float3(0.43, 0.28, 0.0), float3(0.075, 0.24, 0.23), 0.035);
            float emblem = sdRoundBox(q - float3(0.505, 0.28, 0.0), float3(0.022, 0.13, 0.13), 0.015);
            addMat(res, min(pauldron, shield), 0.0);
            addMat(res, emblem, 3.0);
            return res;
        }

        // UPGRADER (flags == 3): Side slate pack (translucent cyan glass holo-panel is ray-intersected in shade())
        if (flags > 2.5 && flags < 3.5) {
            float pack = sdRoundBox(q - float3(-0.34, 0.22, 0.0), float3(0.14, 0.16, 0.22), 0.028);
            addMat(res, pack, 0.0);
            return res;
        }

        // BUILDER (flags == 2): Side slate pack + articulated elbow crane arm & C-shaped wrench claw!
        if (flags > 1.5 && flags < 2.5) {
            float pack = sdRoundBox(q - float3(-0.32, 0.22, 0.0), float3(0.14, 0.16, 0.22), 0.028);
            float arm1 = sdCapsule(q, float3(0.08, 0.36, 0.32), float3(0.32, 0.56, 0.34), 0.06);
            float arm2 = sdCapsule(q, float3(0.32, 0.56, 0.34), float3(0.54, 0.36, 0.26), 0.05);
            float jaw1 = sdCapsule(q, float3(0.54, 0.36, 0.26), float3(0.66, 0.30, 0.32), 0.04);
            float jaw2 = sdCapsule(q, float3(0.54, 0.36, 0.26), float3(0.66, 0.24, 0.18), 0.04);
            addMat(res, pack, 0.0);
            addMat(res, min(min(arm1, arm2), min(jaw1, jaw2)), 4.0);
            return res;
        }

        // HARVESTER (flags == 0): Rounded dome + side slate pods + single front cyan rotary mining beam nozzle!
        float3 az = float3(q.x, q.y, abs(q.z));
        float pod = sdRoundBox(az - float3(-0.08, 0.18, 0.38), float3(0.20, 0.12, 0.085), 0.028);
        float barrel = sdCapsule(q, float3(0.20, 0.22, 0.0), float3(0.42, 0.20, 0.0), 0.155);
        float nozzleRing = sdCapsule(q, float3(0.42, 0.20, 0.0), float3(0.54, 0.19, 0.0), 0.12);
        float beamTip = length(q - float3(0.58, 0.19, 0.0)) - 0.105;
        addMat(res, pod, 0.0);
        addMat(res, min(barrel, nozzleRing), 4.0);
        addMat(res, beamTip, 3.0);
        return res;
    }

    // 10. DROPPED RESOURCE: Glowing golden energy cube
    if (kind < 10.5) {
        float3 cp = p - float3(0.0, 0.22 + 0.03 * sin(t * 3.0), 0.0);
        cp.xz = rot2(cp.xz, t * 1.1);
        addMat(res, sdRoundBox(cp, float3(0.18, 0.18, 0.18), 0.028), 2.0);
        return res;
    }

    // 11. CONSTRUCTED WALL: Crisp beveled dark fortification block with recessed horizontal seam
    if (kind < 11.5) {
        float wall = sdRoundBox(p - float3(0.0, 0.34, 0.0), float3(0.60, 0.34, 0.60), 0.035);
        float seam = sdRoundBox(p - float3(0.0, 0.36, 0.0), float3(0.62, 0.025, 0.62), 0.008);
        addMat(res, max(wall, -seam), 0.0);
        return res;
    }

    // 12. TOMBSTONE / RUIN: Rounded-arch dark-slate memorial headstone on rocky base with glowing cyan glyph!
    if (kind < 12.5) {
        // Stepped rocky dark-slate pedestal mound + accent stones
        float mound = sdEllipsoid(p - float3(0.0, 0.06, 0.0), float3(0.56, 0.11, 0.46));
        mound = smax(mound, -p.y, 0.02);
        float plinth = sdRoundBox(p - float3(0.0, 0.13, 0.0), float3(0.42, 0.07, 0.24), 0.025);
        float rockL = sdEllipsoid(p - float3(-0.38, 0.10, 0.22), float3(0.14, 0.09, 0.12));
        float rockR = sdEllipsoid(p - float3(0.36, 0.09, -0.18), float3(0.13, 0.08, 0.11));

        // Upright rounded-arch headstone slab + recessed front tablet face
        float slabBody = sdRoundBox(p - float3(0.0, 0.44, 0.0), float3(0.30, 0.28, 0.10), 0.03);
        float arch = sdCapsule(p, float3(0.0, 0.64, -0.06), float3(0.0, 0.64, 0.06), 0.31);
        float stone = smin(slabBody, arch, 0.04);
        // Subtle recessed front face so the outer stone rim catches bevel highlights
        float recess = sdRoundBox(p - float3(0.0, 0.46, 0.11), float3(0.21, 0.24, 0.035), 0.02);
        stone = max(stone, -recess);
        float hull = min(min(mound, plinth), min(min(rockL, rockR), stone));

        // Glowing cyan memorial emblem + 2 horizontal epitaph lines on front & back faces
        float az = abs(p.z);
        float skull = sdEllipsoid(float3(p.x, p.y, az) - float3(0.0, 0.60, 0.095), float3(0.09, 0.09, 0.025));
        float line1 = sdRoundBox(float3(p.x, p.y, az) - float3(0.0, 0.42, 0.095), float3(0.14, 0.022, 0.02), 0.008);
        float line2 = sdRoundBox(float3(p.x, p.y, az) - float3(0.0, 0.33, 0.095), float3(0.10, 0.022, 0.02), 0.008);
        float glyph = min(skull, min(line1, line2));

        addMat(res, hull, 0.0);
        addMat(res, glyph, 3.0);
        return res;
    }

    // 13. EXTRACTOR: 3-legged dark-slate tripod mining rig arching over glowing purple mineral crystals!
    if (kind < 13.5) {
        float mound = sdEllipsoid(p - float3(0.0, 0.06, 0.0), float3(0.72, 0.12, 0.72));
        mound = smax(mound, -p.y, 0.02);

        // 3 heavy arched industrial tripod legs spaced at 120 degrees
        float legs = 1e5;
        float footPads = 1e5;
        for (int i = 0; i < 3; i++) {
            float a = float(i) * 2.0943951;
            float2 d = float2(cos(a), sin(a));
            float3 foot = float3(d.x * 0.62, 0.08, d.y * 0.62);
            float3 knee = float3(d.x * 0.44, 0.56, d.y * 0.44);
            float3 topP = float3(d.x * 0.16, 0.88, d.y * 0.16);
            legs = min(legs, min(sdCapsule(p, foot, knee, 0.075), sdCapsule(p, knee, topP, 0.068)));
            footPads = min(footPads, sdRoundBox(p - float3(d.x * 0.62, 0.06, d.y * 0.62), float3(0.11, 0.06, 0.11), 0.02));
        }

        // Central apex extraction collar + vertical extractor core with amber status bars
        float head = sdRoundBox(p - float3(0.0, 0.88, 0.0), float3(0.19, 0.14, 0.19), 0.035);
        float core = sdCapsule(p, float3(0.0, 0.46, 0.0), float3(0.0, 0.78, 0.0), 0.095);
        float3 absXZ = float3(abs(p.x), p.y, abs(p.z));
        float gauge = min(
            sdRoundBox(absXZ - float3(0.195, 0.88, 0.0), float3(0.018, 0.07, 0.05), 0.006),
            sdRoundBox(absXZ - float3(0.0, 0.88, 0.195), float3(0.05, 0.07, 0.018), 0.006)
        );

        // Glowing purple/violet mineral crystal spires underneath the rig
        float c1 = sdPyramid4(p - float3(0.0, 0.06, 0.0), 0.17, 0.44);
        float c2 = sdPyramid4(p - float3(-0.20, 0.05, 0.14), 0.12, 0.30);
        float c3 = sdPyramid4(p - float3(0.20, 0.05, -0.12), 0.12, 0.32);
        float c4 = sdPyramid4(p - float3(0.06, 0.05, 0.22), 0.10, 0.24);
        float crystals = min(min(c1, c2), min(c3, c4));

        addMat(res, min(min(mound, footPads), min(legs, head)), 0.0);
        addMat(res, core, 4.0);
        addMat(res, gauge, 2.0);
        addMat(res, crystals, 5.0);
        return res;
    }

    // 14. LINK: Beveled dark-slate pad + 4 corner tabs + raised glowing circular cyan energy pad & ring!
    if (kind < 14.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float pad = sdRoundBox(p - float3(0.0, 0.10, 0.0), float3(0.56, 0.10, 0.56), 0.035);
        float corner = sdRoundBox(ap - float3(0.46, 0.16, 0.46), float3(0.11, 0.06, 0.11), 0.02);
        float rXZ = length(p.xz);
        float bezel = max(rXZ - 0.36, abs(p.y - 0.23) - 0.045);
        float cyanRing = sdTorus(p - float3(0.0, 0.28, 0.0), float2(0.28, 0.032));
        float cyanCore = max(rXZ - (0.18 + 0.05 * energy), abs(p.y - 0.285) - 0.032);
        addMat(res, min(pad, min(corner, bezel)), 0.0);
        addMat(res, min(cyanRing, cyanCore), 3.0);
        return res;
    }

    // 15. TERMINAL: Dark-slate plinth + yellow/cyan trim + tilted parabolic communications dish!
    if (kind < 15.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float base = sdRoundBox(p - float3(0.0, 0.10, 0.0), float3(0.64, 0.10, 0.64), 0.03);
        float ped = sdRoundBox(p - float3(0.0, 0.28, 0.0), float3(0.26, 0.12, 0.26), 0.03);
        float mast = sdCapsule(p, float3(0.0, 0.36, 0.0), float3(0.0, 0.62, 0.0), 0.09);
        float baseTrim = sdRoundBox(p - float3(0.0, 0.05, 0.0), float3(0.66, 0.018, 0.66), 0.008);
        float cornerGlow = sdRoundBox(ap - float3(0.52, 0.21, 0.52), float3(0.06, 0.02, 0.06), 0.008);

        // Tilted parabolic dish bowl + glowing yellow receiver feed horn
        float3 dp = p - float3(0.0, 0.80, 0.0);
        dp.xy = rot2(dp.xy, -0.58);
        float outerShell = sdEllipsoid(dp, float3(0.46, 0.20, 0.46));
        float innerCut = sdEllipsoid(dp - float3(0.0, 0.10, 0.0), float3(0.41, 0.19, 0.41));
        float dish = max(outerShell, max(-innerCut, dp.y - 0.06));
        float feedStem = sdCapsule(dp, float3(0.0, -0.04, 0.0), float3(0.0, 0.22, 0.0), 0.032);
        float feedTip = length(dp - float3(0.0, 0.25, 0.0)) - 0.065;

        addMat(res, min(base, min(ped, mast)), 0.0);
        addMat(res, min(dish, feedStem), 4.0);
        addMat(res, baseTrim, 3.0);
        addMat(res, min(cornerGlow, feedTip), 2.0);
        return res;
    }

    // 16. RUINED TOWER: charred, cracked base glowing through its seams, the turret head knocked
    // onto its side with its torn barrel drooping to the ground, rubble, and open flames.
    if (kind < 16.5) {
        float rXZ = length(p.xz);
        float ang = atan2(p.z, p.x);

        // Scorched foundation disc, tapering slightly towards its top
        float foundation = max(rXZ - (0.56 - 0.5 * p.y), abs(p.y - 0.045) - 0.045);

        // Cracked base plate: annulus split every 45 degrees, one quadrant blown away
        float plateBand = max(max(rXZ - 0.51, 0.285 - rXZ), abs(p.y - 0.125) - 0.065);
        float segA = fmod(ang + 6.2831853, 0.7853982);
        float seamA = min(segA, 0.7853982 - segA) * rXZ;
        float plate = max(max(plateBand, 0.032 - seamA), min(p.x, p.z));
        // Molten glow filling the cracks below the plate's top
        float cracks = max(max(max(rXZ - 0.50, 0.29 - rXZ), abs(p.y - 0.10) - 0.05), seamA - 0.03);
        cracks = max(cracks, min(p.x, p.z));

        // Lower turret base: flared frustum, its top torn open
        float yb = clamp(p.y, 0.05, 0.28);
        float rb = (yb < 0.125) ? lerp(0.355, 0.38, (yb - 0.05) / 0.075) : lerp(0.38, 0.30, (yb - 0.125) / 0.155);
        float lowerBase = max(rXZ - rb, abs(p.y - 0.165) - 0.115);
        lowerBase = max(lowerBase, -(max(rXZ - 0.22, -(p.y - 0.22))));
        float pit = max(rXZ - 0.23, abs(p.y - 0.215) - 0.02);

        // Collapsed armour supports leaning in from the plate
        float supports = min(
            min(sdCapsule(p, float3(-0.2525, 0.06, 0.4375), float3(-0.1925, 0.275, 0.3334), 0.05),
                sdCapsule(p, float3(-0.4970, 0.06, -0.0877), float3(-0.3790, 0.275, -0.0668), 0.05)),
            sdCapsule(p, float3(0.1727, 0.06, -0.4745), float3(0.1317, 0.275, -0.3618), 0.05));

        // Turret head knocked off its mount: rolled onto its side and slumped onto the base rim
        float3 hc = p - float3(0.04, 0.30, 0.25);
        float3 hq = hc;
        hq.yz = rot2(hq.yz, 0.95);
        hq.xy = rot2(hq.xy, 0.22);
        float head = sdRoundBox(hq, float3(0.235, 0.17, 0.1925), 0.05);
        head = min(head, sdRoundBox(hq - float3(-0.06, 0.13, 0.0), float3(0.18, 0.08, 0.1575), 0.04));
        // A shell hole punched through the top armour
        head = max(head, -(length(hq - float3(0.02, 0.17, 0.02)) - 0.085));
        float trunnion = max(length(hq.xy - float2(0.0, 0.015)) - 0.15, abs(abs(hq.z) - 0.185) - 0.06);

        // Torn hollow barrel drooping from the head to the ground, jagged where it broke
        float3 ba = float3(0.14, 0.33, 0.23);
        float3 bAxis = float3(0.38, -0.26, 0.14);
        float bLen = length(bAxis);
        float3 bDir = bAxis / bLen;
        float3 bq = p - ba;
        float bh = dot(bq, bDir);
        float3 bRad = bq - bDir * bh;
        float br = length(bRad);
        float3 bU = normalize(cross(bDir, float3(0.0, 1.0, 0.0)));
        float3 bV = cross(bDir, bU);
        float bAng = atan2(dot(bRad, bV), dot(bRad, bU));
        float tear = bLen - 0.05 * (0.5 + 0.5 * sin(bAng * 5.0 + 0.7)) - 0.035 * (0.5 + 0.5 * sin(bAng * 3.0 + 2.1));
        float rOut = 0.11 + 0.03 * saturate((bh / bLen - 0.70) / 0.30);
        float barrel = max(max(br - rOut, 0.075 - br), max(-bh, bh - tear)) * 0.85;
        float collar = max(br - 0.14, abs(bh - bLen * 0.25) - 0.04);
        float fracture = max(abs(br - 0.08) - 0.008, abs(bh - tear + 0.012) - 0.014);

        // Rubble chunks scattered round the plate (x, z, half-size)
        float rubSteel = 1e5;
        float rubSoot = 1e5;
        if (p.y < 0.26) {
            static const float3 chunks[9] = {
                float3(0.560, 0.150, 0.090), float3(0.235, 0.442, 0.120), float3(0.166, 0.618, 0.065),
                float3(-0.386, 0.460, 0.075), float3(-0.531, 0.142, 0.100), float3(-0.356, -0.508, 0.070),
                float3(-0.129, -0.483, 0.105), float3(0.437, -0.366, 0.085), float3(0.465, -0.124, 0.095)
            };
            [loop] for (int i = 0; i < 9; i++) {
                float3 c = chunks[i];
                float3 rq = p - float3(c.x, c.z * 0.45, c.y);
                rq.xz = rot2(rq.xz, float(i) * 2.3);
                rq.xy = rot2(rq.xy, 0.35 * float(i % 3) - 0.3);
                float d = sdRoundBox(rq, c.z * float3(1.0, 0.65, 0.75), c.z * 0.2);
                if (i % 3 == 1) {
                    rubSteel = min(rubSteel, d);
                } else {
                    rubSoot = min(rubSoot, d);
                }
            }
        } else {
            rubSoot = p.y - 0.22;
        }

        // Open flames roaring out of the torn mount, on the toppled head and in the cracked plate
        float flameOuter = 1e5;
        float flameCore = 1e5;
        static const float4 fires[5] = {
            float4(-0.07, 0.20, -0.06, 0.62), float4(0.10, 0.20, -0.12, 0.44), float4(-0.15, 0.20, 0.06, 0.38),
            float4(0.08, 0.45, 0.30, 0.24), float4(-0.30, 0.14, -0.30, 0.22)
        };
        [loop] for (int f = 0; f < 5; f++) {
            float4 fi = fires[f];
            float3 fq = p - fi.xyz;
            float flick = 0.80 + 0.12 * sin(t * 11.0 + float(f) * 2.1) + 0.08 * sin(t * 23.0 + float(f) * 4.3);
            fq.xz = rot2(fq.xz, 0.7853982 * float(f) + 0.3 * sin(t * 3.0 + float(f)));
            fq.x -= 0.05 * fq.y * sin(t * 4.0 + float(f) * 1.7);
            float fh = fi.w * flick;
            float w = 0.05 + fi.w * 0.26;
            flameOuter = min(flameOuter, sdPyramid4(fq, w, fh));
            flameCore = min(flameCore, sdPyramid4(fq - float3(0.0, -0.01, 0.0), w * 0.55, fh * 0.62) - 0.004);
        }

        addMat(res, foundation, 8.0);
        addMat(res, min(min(plate, lowerBase), min(supports, min(head, rubSoot))), 8.0);
        addMat(res, min(min(trunnion, collar), min(barrel, rubSteel)), 4.0);
        addMat(res, min(min(cracks, pit), min(fracture, flameOuter)), 7.0);
        addMat(res, flameCore, 2.0);
        // Firelight: the flames and cracks feed the warm halo
        res.z = min(res.z, min(flameOuter, cracks) + 0.02);
        return res;
    }

    // 17. INVADER CORE: menacing dark-slate octagonal stronghold core with 4 angled armor
    // buttresses, pulsing fiery crimson-orange energy crystal & rings, and invulnerability halo.
    if (kind < 17.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float rXZ = length(p.xz);

        // Stepped armored octagonal plinth + 4 heavy corner buttress spikes
        float plinth = sdRoundBox(p - float3(0.0, 0.12, 0.0), float3(0.62, 0.12, 0.62), 0.04);
        float innerPad = max(rXZ - 0.48, abs(p.y - 0.24) - 0.08);
        float buttress = sdCapsule(ap, float3(0.56, 0.10, 0.56), float3(0.28, 0.72, 0.28), 0.085);
        float collar = sdTorus(p - float3(0.0, 0.36, 0.0), float2(0.36, 0.055));

        // Central floating crimson-orange energy core & rotating orbital ring
        float pulse = 0.04 * sin(t * 4.5);
        float3 cp = p - float3(0.0, 0.64 + pulse, 0.0);
        cp.xz = rot2(cp.xz, t * 0.9);
        float crystalTop = sdPyramid4(cp, 0.24, 0.42);
        float crystalBot = sdPyramid4(float3(cp.x, -cp.y, cp.z), 0.24, 0.30);
        float coreCrystal = min(crystalTop, crystalBot);

        float3 rp = p - float3(0.0, 0.64, 0.0);
        rp.xy = rot2(rp.xy, 0.45 * sin(t * 1.4));
        float ring = sdTorus(rp, float2(0.42, 0.032));

        addMat(res, min(min(plinth, innerPad), min(buttress, collar)), 0.0);
        addMat(res, coreCrystal, 7.0);
        addMat(res, ring, 2.0);
        if (flags > 0.5) {
            // Deploying / invulnerable shield ring
            float shield = sdTorus(p - float3(0.0, 0.50, 0.0), float2(0.62, 0.026));
            addMat(res, shield, 3.0);
        }
        res.z = min(res.z, coreCrystal + 0.02);
        return res;
    }

    // 18. LAB: a reactor drum on a plinth. Glass window strips on four sides show the mineral it
    // holds rising with the amount (flags: the fraction of LAB_MINERAL_CAPACITY), in the mineral's
    // colour (the object colour, material 9); a ring of that colour round the rim names it, and a
    // yellow pip on the plinth lights while it holds energy.
    if (kind < 18.5) {
        float rXZ = length(p.xz);
        float fill = saturate(flags);

        float base = sdRoundBox(p - float3(0.0, 0.08, 0.0), float3(0.56, 0.08, 0.56), 0.05);
        float baseTrim = sdRoundBox(p - float3(0.0, 0.05, 0.0), float3(0.58, 0.016, 0.58), 0.008);
        float drum = max(rXZ - 0.36, abs(p.y - 0.54) - 0.38);

        // Four window slots, one facing the camera at each quarter turn of the view (models
        // stand turned an eighth of a turn to the iso grid)
        float a = atan2(p.z, p.x) - 0.7853982;
        float aq = fmod(a + 12.566371 + 0.7853982, 1.5707963) - 0.7853982;
        float slot = max(max(abs(aq) * rXZ - 0.11, abs(p.y - 0.55) - 0.28), 0.31 - rXZ);
        drum = max(drum, -slot);

        // The core behind the glass, and the mineral filling it from the bottom
        float liquidTop = 0.27 + 0.56 * fill;
        float core = max(rXZ - 0.315, abs(p.y - 0.54) - 0.37);
        float liquid = max(rXZ - 0.318, max(0.27 - p.y, p.y - liquidTop));
        liquid = (fill > 0.001) ? liquid : 1e5;

        float bandLow = sdTorus(p - float3(0.0, 0.20, 0.0), float2(0.365, 0.028));
        float lid = sdRoundBox(p - float3(0.0, 0.95, 0.0), float3(0.16, 0.04, 0.16), 0.04);
        float rimRing = sdTorus(p - float3(0.0, 0.95, 0.0), float2(0.27, 0.05));
        float pip = sdRoundBox(p - float3(0.40, 0.17, 0.40), float3(0.06, 0.03, 0.06), 0.015);

        addMat(res, min(base, core), 0.0);
        addMat(res, min(drum, min(bandLow, lid)), 4.0);
        addMat(res, min(liquid, rimRing), 9.0);
        addMat(res, baseTrim, 3.0);
        addMat(res, pip, (energy > 0.001) ? 2.0 : 4.0);
        return res;
    }

    // 19. FACTORY: a hall on a plinth, lit windows on each side and a chimney at the back, with a
    // press on the roof whose head is in its product's colour (the object colour, material 9).
    // flags is the cooldown left, of the product's: the head drops as a run starts and rises as
    // the cooldown runs out, and an arc round the plinth in the product's colour shrinks with it.
    if (kind < 19.5) {
        float3 ap = float3(abs(p.x), p.y, abs(p.z));
        float cd = saturate(flags);
        float press = 0.14 * cd * cd;

        float base = sdRoundBox(p - float3(0.0, 0.08, 0.0), float3(0.60, 0.08, 0.60), 0.04);
        float baseTrim = sdRoundBox(p - float3(0.0, 0.05, 0.0), float3(0.62, 0.016, 0.62), 0.008);
        float hall = sdRoundBox(p - float3(0.0, 0.36, 0.0), float3(0.46, 0.20, 0.40), 0.035);
        float deck = sdRoundBox(p - float3(0.0, 0.58, 0.0), float3(0.36, 0.03, 0.32), 0.02);

        float post = sdRoundBox(ap - float3(0.20, 0.76, 0.0), float3(0.045, 0.17, 0.06), 0.012);
        float beam = sdRoundBox(p - float3(0.0, 0.94, 0.0), float3(0.26, 0.04, 0.08), 0.015);
        float ram = sdRoundBox(p - float3(0.0, 0.84 - press, 0.0), float3(0.035, 0.08, 0.035), 0.01);
        float head = sdRoundBox(p - float3(0.0, 0.74 - press, 0.0), float3(0.12, 0.035, 0.12), 0.012);
        float anvil = sdRoundBox(p - float3(0.0, 0.62, 0.0), float3(0.13, 0.02, 0.13), 0.01);

        float2 cxz = p.xz - float2(-0.30, -0.24);
        float chimney = max(length(cxz) - 0.07, abs(p.y - 0.72) - 0.22);
        float chimneyBand = max(length(cxz) - 0.078, abs(p.y - 0.86) - 0.02);

        float winX = sdRoundBox(ap - float3(0.46, 0.38, 0.18), float3(0.012, 0.06, 0.10), 0.01);
        float winZ = sdRoundBox(ap - float3(0.20, 0.38, 0.40), float3(0.12, 0.06, 0.012), 0.01);

        float turn = frac(atan2(p.z, p.x) / 6.2831853 + 0.5);
        float arc = sdTorus(p - float3(0.0, 0.17, 0.0), float2(0.53, 0.022));

        addMat(res, min(min(base, hall), min(deck, chimney)), 0.0);
        addMat(res, min(min(post, beam), min(ram, anvil)), 4.0);
        addMat(res, head, 9.0);
        addMat(res, min(min(winX, winZ), chimneyBand), 2.0);
        addMat(res, baseTrim, 3.0);
        addMat(res, arc, (turn < cd) ? 9.0 : 4.0);
        return res;
    }

    // 20. DEPOSIT: a cluster of tall hexagonal crystals in its resource's colour (the object
    // colour, pale: material 10) splaying out of a round dark plinth. flags is the cooldown left,
    // of its last: the segmented ring round the plinth (material 11) is lit in that colour where the
    // cooldown has run, so a deposit ready to harvest is ringed all round.
    if (kind < 20.5) {
        float cd = saturate(flags);
        float2 pd = float2(length(p.xz) - 0.5, abs(p.y - 0.09) - 0.09);
        float plinth = min(max(pd.x, pd.y), 0.0) + length(max(pd, 0.0)) - 0.025;
        float2 sd = float2(length(p.xz) - 0.38, abs(p.y - 0.2) - 0.03);
        plinth = min(plinth, min(max(sd.x, sd.y), 0.0) + length(max(sd, 0.0)) - 0.02);

        float turn = frac(atan2(p.z, p.x) / 6.2831853 + 0.5);
        float2 rd = float2(abs(length(p.xz) - 0.526) - 0.012, abs(p.y - 0.09) - 0.034);
        float ring = min(max(rd.x, rd.y), 0.0) + length(max(rd, 0.0));
        float seg = frac(turn * 10.0);
        ring = max(ring, 0.026 - min(seg, 1.0 - seg) * (6.2831853 * 0.526 / 10.0));

        float3 q = p - float3(0.0, 0.17, 0.0);
        float3 c0 = q;
        c0.xz = rot2(c0.xz, 0.3);
        float k = sdCrystal(c0, 0.121, 0.90, 0.33);
        float3 c1 = q - float3(0.156, 0.0, 0.036);
        c1.xy = rot2(c1.xy, 0.38);
        c1.xz = rot2(c1.xz, 1.1);
        k = min(k, sdCrystal(c1, 0.090, 0.59, 0.22));
        float3 c2 = q - float3(-0.156, 0.0, 0.060);
        c2.xy = rot2(c2.xy, -0.42);
        c2.xz = rot2(c2.xz, 0.6);
        k = min(k, sdCrystal(c2, 0.094, 0.68, 0.24));
        float3 c3 = q - float3(0.036, 0.0, 0.168);
        c3.yz = rot2(c3.yz, -0.42);
        c3.xz = rot2(c3.xz, 0.2);
        k = min(k, sdCrystal(c3, 0.083, 0.50, 0.20));
        float3 c4 = q - float3(0.048, 0.0, -0.156);
        c4.yz = rot2(c4.yz, 0.36);
        c4.xz = rot2(c4.xz, 0.9);
        k = min(k, sdCrystal(c4, 0.092, 0.74, 0.24));
        float3 c5 = q - float3(-0.132, 0.0, -0.120);
        c5.xy = rot2(c5.xy, -0.32);
        c5.yz = rot2(c5.yz, 0.30);
        k = min(k, sdCrystal(c5, 0.074, 0.46, 0.18));
        float3 c6 = q - float3(0.192, 0.0, -0.108);
        c6.xy = rot2(c6.xy, 0.50);
        c6.yz = rot2(c6.yz, 0.22);
        k = min(k, sdCrystal(c6, 0.067, 0.39, 0.15));
        float3 c7 = q - float3(-0.192, 0.0, 0.180);
        c7.xy = rot2(c7.xy, -0.52);
        c7.yz = rot2(c7.yz, -0.32);
        k = min(k, sdCrystal(c7, 0.064, 0.34, 0.14));
        float3 c8 = q - float3(0.192, 0.0, 0.192);
        c8.xy = rot2(c8.xy, 0.52);
        c8.yz = rot2(c8.yz, -0.46);
        k = min(k, sdCrystal(c8, 0.060, 0.29, 0.12));

        addMat(res, plinth, 0.0);
        addMat(res, k, 10.0);
        addMat(res, ring, (turn >= cd) ? 11.0 : 4.0);
        return res;
    }

    // 21. POWER BANK: a blocky crimson crystal (material 12) set in a square frame of dark stone on
    // a slab. energy is its hits left, of its full: cracks open across the crystal as it is hit
    // (and its glow dims, in shade). flags is its decay left: a strip along the top of the frame
    // is lit red that far round.
    if (kind < 21.5) {
        float hp = saturate(energy);
        float left = saturate(flags);
        float slab = sdRoundBox(p - float3(0.0, 0.07, 0.0), float3(0.58, 0.07, 0.58), 0.03);
        float frameOut = sdRoundBox(p - float3(0.0, 0.25, 0.0), float3(0.50, 0.12, 0.50), 0.02);
        float frame = max(frameOut, -sdRoundBox(p - float3(0.0, 0.25, 0.0), float3(0.38, 0.3, 0.38), 0.01));
        // Notches in the frame's top edge, as of stone broken away.
        float notch = sdRoundBox(p - float3(0.50, 0.36, 0.18), float3(0.06, 0.05, 0.07), 0.01);
        notch = min(notch, sdRoundBox(p - float3(-0.24, 0.37, -0.50), float3(0.08, 0.04, 0.05), 0.01));
        frame = max(frame, -notch);

        float3 q = p - float3(0.0, 0.12, 0.0);
        q.xz = rot2(q.xz, 0.7853982);
        float k = sdCrystal(q, 0.26, 0.86, 0.26);
        float3 s1 = p - float3(0.22, 0.12, 0.20);
        s1.xy = rot2(s1.xy, 0.45);
        k = min(k, sdCrystal(s1, 0.09, 0.36, 0.12));
        float3 s2 = p - float3(-0.24, 0.12, 0.14);
        s2.xy = rot2(s2.xy, -0.5);
        k = min(k, sdCrystal(s2, 0.08, 0.30, 0.10));
        // Cracks: grooves cut across the crystal, one more at each quarter of its hits lost.
        float crack = 1e5;
        if (hp < 0.75) crack = abs(dot(p - float3(0.0, 0.55, 0.0), normalize(float3(0.8, 1.0, 0.3)))) - 0.012;
        if (hp < 0.5) crack = min(crack, abs(dot(p - float3(0.0, 0.40, 0.0), normalize(float3(-0.6, 1.0, 0.5)))) - 0.012);
        if (hp < 0.25) crack = min(crack, abs(dot(p - float3(0.05, 0.70, 0.0), normalize(float3(0.2, 0.4, -1.0)))) - 0.010);
        k = max(k, -crack);

        // The decay strip, a square inlaid along the top of the frame.
        float turn = frac(atan2(p.z, p.x) / 6.2831853 + 0.5);
        float ring = max(abs(max(abs(p.x), abs(p.z)) - 0.44) - 0.022, abs(p.y - 0.37) - 0.014);

        addMat(res, min(slab, frame), 0.0);
        addMat(res, k, 12.0);
        addMat(res, ring, (turn < left) ? 12.0 : 4.0);
        return res;
    }

    // 22. POWER SPAWN: an octagonal base with a ring standing on it round a crimson core
    // (material 12). energy is its energy, of its 5,000: an arc on the left of the base's rim is
    // lit yellow that far; flags is its power, of its 100: an arc on the right is lit red.
    if (kind < 22.5) {
        float oct = max(max(abs(p.x), abs(p.z)), (abs(p.x) + abs(p.z)) * 0.7071068) - 0.54;
        float base = max(oct, abs(p.y - 0.08) - 0.08) - 0.015;
        float deck = max(oct + 0.12, abs(p.y - 0.19) - 0.03) - 0.01;
        float pedestal = sdRoundBox(p - float3(0.0, 0.27, 0.0), float3(0.13, 0.07, 0.10), 0.02);
        float3 q = p - float3(0.0, 0.68, 0.0);
        float ring = length(float2(length(q.xy) - 0.36, q.z)) - 0.06;
        float ringBand = length(float2(length(q.xy) - 0.36, q.z)) - 0.067;
        ringBand = max(ringBand, abs(q.z) - 0.012);
        float core = length(q) - (0.19 + 0.012 * sin(t * 3.0));

        float turn = frac(atan2(p.z, p.x) / 6.2831853 + 0.5);
        float rim = sdTorus(p - float3(0.0, 0.17, 0.0), float2(0.50, 0.022));
        float half1 = turn * 2.0;
        float lit = (turn < 0.5) ? ((half1 < saturate(energy)) ? 2.0 : 4.0)
                                 : ((half1 - 1.0 < saturate(flags)) ? 12.0 : 4.0);

        addMat(res, min(base, pedestal), 0.0);
        addMat(res, min(deck, ring), 4.0);
        addMat(res, min(core, ringBand), 12.0);
        addMat(res, rim, lit);
        return res;
    }

    // 23. OBSERVER: a dish on a slim mast over a square plinth, with a cyan feed at its focus.
    // flags is 1 while it observes a room: the dish turns, scanning.
    if (kind < 23.5) {
        float plinth = sdRoundBox(p - float3(0.0, 0.06, 0.0), float3(0.30, 0.06, 0.30), 0.02);
        float collar = sdRoundBox(p - float3(0.0, 0.15, 0.0), float3(0.12, 0.03, 0.12), 0.015);
        float mast = sdCapsule(p, float3(0.0, 0.12, 0.0), float3(0.0, 0.66, 0.0), 0.035);
        float az = 0.8 + ((flags > 0.5) ? t * 0.7 : 0.0);
        float3 q = p - float3(0.0, 0.74, 0.0);
        q.xz = rot2(q.xz, az);
        q.xy = rot2(q.xy, 0.85);
        float R = 0.34;
        float shell = abs(length(q - float3(0.0, R, 0.0)) - R) - 0.016;
        float dish = max(shell, q.y - 0.14);
        float hub = sdRoundBox(q - float3(0.0, -0.02, 0.0), float3(0.05, 0.04, 0.05), 0.01);
        float strut = sdCapsule(q, float3(0.0, 0.0, 0.0), float3(0.0, 0.22, 0.0), 0.010);
        float feed = length(q - float3(0.0, 0.24, 0.0)) - 0.035;

        addMat(res, min(plinth, collar), 0.0);
        addMat(res, min(min(mast, dish), min(hub, strut)), 4.0);
        addMat(res, feed, 3.0);
        return res;
    }

    // 24. POWER CREEP: a tall capsule in its owner's colour (material 1) hovering over a cyan pad,
    // with a cyan visor band and a golden halo floating over it.
    {
        float bob = 0.025 * sin(t * 2.2);
        float3 q = p - float3(0.0, bob, 0.0);
        float body = sdCapsule(q, float3(0.0, 0.40, 0.0), float3(0.0, 0.80, 0.0), 0.21);
        float visor = max(abs(length(q.xz) - 0.208) - 0.014, abs(q.y - 0.78) - 0.034);
        float collar = sdTorus(q - float3(0.0, 0.30, 0.0), float2(0.16, 0.032));
        float halo = sdTorus(q - float3(0.0, 1.17, 0.0), float2(0.17, 0.026));
        float pad = sdEllipsoid(p - float3(0.0, 0.10, 0.0), float3(0.21, 0.03, 0.21));

        addMat(res, body, 1.0);
        addMat(res, collar, 4.0);
        addMat(res, min(visor, pad), 3.0);
        addMat(res, halo, 2.0);
        return res;
    }
}

// Computes surface normal AND tetrahedral Laplacian curvature in 4 taps (zero extra cost).
// curvature > 0 on convex bevel edges (cool catchlight), < 0 in concave seams (dark crease).
float3 calcNormalAndCurv(float3 p, float d0, float kind, float energy, float flags, float t, out float curv) {
    float h = 0.005;
    float2 e = float2(h, -h);
    // A loop rather than four calls, so the compiler inlines mapScene once here.
    const float3 taps[4] = { e.xyy, e.yyx, e.yxy, e.xxx };
    float sum = 0.0;
    float3 g = float3(0.0, 0.0, 0.0);
    [loop] for (int k = 0; k < 4; k++) {
        float dk = mapScene(p + taps[k], kind, energy, flags, t).x;
        sum += dk;
        g += taps[k] * dk;
    }
    curv = (sum - 4.0 * d0) / (h * 4.0);
    float len = length(g);
    return len > 1e-6 ? g / len : float3(0.0, 1.0, 0.0);
}

float calcSoftShadow(float3 ro, float3 rd, float kind, float energy, float flags, float t) {
    float res = 1.0;
    float d = 0.035;
    [loop] for (int s = 0; s < 12; s++) {
        float h = mapScene(ro + rd * d, kind, energy, flags, t).x;
        res = min(res, 7.0 * h / max(d, 0.015));
        d += clamp(h, 0.03, 0.18);
        if (res < 0.04 || d > 1.7) {
            break;
        }
    }
    return clamp(res, 0.24, 1.0);
}

float calcAO(float3 pos, float3 N, float kind, float energy, float flags, float t) {
    float occ = 0.0;
    const float2 taps[3] = { float2(0.05, 1.0), float2(0.14, 0.65), float2(0.30, 0.35) };
    [loop] for (int k = 0; k < 3; k++) {
        float dk = mapScene(pos + N * taps[k].x, kind, energy, flags, t).x;
        occ += (taps[k].x - dk) * taps[k].y;
    }
    return clamp(1.0 - 2.6 * occ, 0.22, 1.0);
}

float sdSeg2D(float2 p, float2 a, float2 b) {
    float2 pa = p - a, ba = b - a;
    float h = clamp(dot(pa, ba) / max(dot(ba, ba), 1e-5), 0.0, 1.0);
    return length(pa - ba * h);
}

// Evaluates the Upgrader's translucent cyan glass holo-panel with glowing border & upward chevron (^)
// Returns premultiplied float4(rgb, alpha) if the ray hits the glass in front of maxT, else float4(0).
float4 evalUpgraderGlass(float3 ro, float3 rd, float maxT, float t, float px) {
    float hover = 0.06 + 0.02 * sin(t * 3.4);
    float3 center = float3(0.48, 0.35 + hover, 0.0);
    float c = cos(0.22), s = sin(0.22);
    float3 nPlane = float3(c, s, 0.0);
    float denom = dot(rd, nPlane);
    if (abs(denom) < 1e-4) {
        return float4(0.0, 0.0, 0.0, 0.0);
    }
    float tHit = dot(center - ro, nPlane) / denom;
    if (tHit <= 0.0 || tHit >= maxT) {
        return float4(0.0, 0.0, 0.0, 0.0);
    }
    float3 hp = (ro + rd * tHit) - center;
    float3 tUp = float3(-s, c, 0.0);
    float2 uv = float2(hp.z, dot(hp, tUp));
    float2 q = abs(uv) - float2(0.20, 0.21);
    float dRect = length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - 0.03;
    float mask = smoothstep(px, -px * 0.5, dRect);
    if (mask <= 0.002) {
        return float4(0.0, 0.0, 0.0, 0.0);
    }

    // Glowing cyan glass edge rim + subtle vertical scanline sheen
    float rim = smoothstep(0.036, 0.008, abs(dRect));
    // Crisp glowing upward double-chevron (^) icon in the center of the glass
    float2 auv = float2(abs(uv.x), uv.y);
    float chev1 = sdSeg2D(auv, float2(0.0, 0.095), float2(0.095, -0.005));
    float chev2 = sdSeg2D(auv, float2(0.0, 0.015), float2(0.080, -0.070));
    float chev = smoothstep(0.028, 0.010, min(chev1, chev2));

    float glassA = (0.24 + 0.56 * rim + 0.65 * chev) * mask;
    glassA = saturate(glassA);
    float3 glassCol = float3(0.10, 0.84, 0.98) * (0.34 + 0.65 * rim) +
                      float3(0.75, 1.00, 1.00) * (0.95 * chev + 0.30 * rim);
    return float4(saturate(glassCol) * mask, glassA);
}

float4 shade(ShaderInput i) {
#ifdef OBJ_KIND
    float kind = OBJ_KIND; // one model per compiled shader; see the Makefile
#else
    float kind = i.params[0].x;
#endif
    float cosY = i.params[0].y;
    float sinY = i.params[0].z;
    float energy = i.params[0].w;

    float3 factionCol = i.params[1].rgb;
#ifdef OBJ_FLAGS
    float flags = OBJ_FLAGS; // the creep model is compiled once per role; see the Makefile
#else
    float flags = i.params[1].w;
#endif

    float anchorX = i.params[2].x;
    float anchorY = i.params[2].y;
    float scalePx = max(i.params[2].z, 1.0);

    float sx = (i.pos.x - anchorX) / scalePx;
    float sy = -(i.pos.y - anchorY) / scalePx;

    float3 camRight = float3(1.0, 0.0, 0.0);
    float3 camUp    = float3(0.0, 0.8660254, -0.5);
    float3 camFwd   = float3(0.0, -0.5, -0.8660254);

    float3 roCam = sx * camRight + sy * camUp - 3.6 * camFwd;
    float3 rdCam = camFwd;

    float3 ro = float3(roCam.x * cosY + roCam.z * sinY, roCam.y, -roCam.x * sinY + roCam.z * cosY);
    float3 rd = float3(rdCam.x * cosY + rdCam.z * sinY, rdCam.y, -rdCam.x * sinY + rdCam.z * cosY);

    // Exact physical pixel width in SDF units for zero-cost 1-pixel silhouette & seam AA
    float px = 1.20 / max(scalePx * max(i.scale, 1.0), 1.0);

    float dist = 0.0;
    float4 hit = float4(10.0, -1.0, 10.0, 10.0);
    float minYel = 10.0;
    float minCyn = 10.0;
    float bestDist = 10.0;
    float bestT = 0.0;
    bool didHit = false;

    [loop] for (int step = 0; step < 44; step++) {
        float3 p = ro + rd * dist;
        hit = mapScene(p, kind, energy, flags, i.time);
        minYel = min(minYel, hit.z);
        minCyn = min(minCyn, hit.w);
        if (hit.x < bestDist) {
            bestDist = hit.x;
            bestT = dist;
        }
        if (hit.x < 0.0035) {
            didHit = true;
            break;
        }
        dist += hit.x;
        if (dist > 7.5) {
            break;
        }
    }

    // Tight, subtle additive volumetric glow (gowaku uses premultiplied alpha: rgb adds, a occludes).
    // A deposit's crystals (not its ring, whose glow on the ground would lift it off it) glow
    // wider, in its resource's colour, where the rest glow cyan.
    bool isDeposit = kind > 19.5 && kind < 20.5;
    bool isPower = kind > 20.5 && kind < 22.5;
    float3 glowCol = isDeposit ? saturate(factionCol * 0.8 + 0.25)
                   : (isPower ? float3(1.0, 0.16, 0.20) : float3(0.14, 0.92, 1.0));
    float glowFall = isDeposit ? 11.0 : 22.0;
    float glowAmt = isDeposit ? 0.4 : 0.18;
    float3 haloCol = float3(1.0, 0.80, 0.22) * (exp(-max(minYel, 0.0) * 24.0) * 0.16) +
                     glowCol * (exp(-max(minCyn, 0.0) * glowFall) * glowAmt);

    // Analytic silhouette coverage: 1.0 on solid hit, smooth 1-pixel ramp on grazing misses
    float cov = didHit ? 1.0 : smoothstep(px, 0.0035, bestDist);

    bool isUpgrader = (kind > 8.5 && kind < 9.5 && flags > 2.5 && flags < 3.5);
    float4 glass = float4(0.0, 0.0, 0.0, 0.0);
    if (isUpgrader) {
        float glassMaxT = didHit ? dist : 10.0;
        glass = evalUpgraderGlass(ro, rd, glassMaxT, i.time, px);
    }

    // Background shadow + halo (needed when cov < 1.0 for smooth silhouette compositing)
    float bgA = 0.0;
    float3 bgRgb = float3(0.0, 0.0, 0.0);
    if (cov < 0.999) {
        float3 spill = float3(0.0, 0.0, 0.0);
        if (abs(rd.y) > 0.01) {
            float tG = -ro.y / rd.y;
            if (tG > 0.0) {
                float3 gp = ro + rd * tG;
                float3 sp = gp - float3(0.11, 0.12, 0.11);
                float4 gHit = mapScene(sp, kind, energy, flags, i.time);
                bgA = (1.0 - smoothstep(-0.05, 0.26, gHit.x)) * 0.52;
                if (isDeposit) {
                    // A dark contact shadow round the plinth's foot, to seat it on the ground.
                    float foot = length(gp.xz) - 0.5;
                    bgA = max(bgA, (1.0 - smoothstep(0.0, 0.14, foot)) * 0.7);
                }
                spill = float3(1.0, 0.78, 0.20) * (exp(-max(gHit.z, 0.0) * 14.0) * 0.07) +
                        glowCol * (exp(-max(gHit.w, 0.0) * 14.0) * (isDeposit ? 0.14 : 0.08));
            }
        }
        bgRgb = saturate(spill + haloCol);
        if (cov < 0.004) {
            float3 resRgb = glass.rgb + bgRgb * (1.0 - glass.a);
            float resA = glass.a + bgA * (1.0 - glass.a);
            if (resA < 0.005 && max(resRgb.r, max(resRgb.g, resRgb.b)) < 0.004) {
                return float4(0.0, 0.0, 0.0, 0.0);
            }
            return float4(saturate(resRgb), saturate(resA));
        }
    }

    float3 pos = ro + rd * (didHit ? dist : bestT);
    if (!didHit) {
        hit = mapScene(pos, kind, energy, flags, i.time);
    }
    float curv = 0.0;
    float3 N = calcNormalAndCurv(pos, hit.x, kind, energy, flags, i.time, curv);
    float3 V = -rd;

    float3 L = normalize(float3(-0.62, 0.72, 0.32));
    float3 Lfill = normalize(float3(0.72, 0.38, -0.55));
    float3 H = normalize(L + V);
    float3 sunCol = float3(1.00, 0.96, 0.90);
    float3 skyCol = float3(0.34, 0.46, 0.68);
    float3 gndCol = float3(0.08, 0.11, 0.17);

    float ao = calcAO(pos, N, kind, energy, flags, i.time);
    float sh = calcSoftShadow(pos + N * 0.015, L, kind, energy, flags, i.time);
    float ndl = max(dot(N, L), 0.0);
    float ndlFill = max(dot(N, Lfill), 0.0);
    float ndv = saturate(dot(N, V));
    float ndh = max(dot(N, H), 0.0);

    // Subtle convex edge catchlight & crisp concave crevice darkening
    float edgeHi = saturate(curv * 2.6);
    float crevice = saturate(-curv * 4.8);

    float luma = dot(factionCol, float3(0.299, 0.587, 0.114));
    float3 tacticalCol = lerp(float3(luma, luma, luma), factionCol, 1.05);

    float3 albedo;
    float roughness = 0.62;
    float metallic = 0.18;
    float3 emissiveCol = float3(0.0, 0.0, 0.0);

    if (hit.y < 0.5) {
        // 0: Deep precision-machined dark slate armor with crisp steel-blue bevel edges & legible mid-tones
        albedo = float3(0.165, 0.205, 0.275);
        albedo += float3(0.20, 0.27, 0.38) * edgeHi * (0.40 + 0.60 * ndl);
        albedo *= (1.0 - 0.45 * crevice);
        roughness = 0.58;
        metallic = 0.26;
    } else if (hit.y < 1.5) {
        // 1: Studio-lit faction dome (rich cobalt-periwinkle shadow -> luminous periwinkle-blue crown)
        float vGrad = smoothstep(0.05, 0.56, pos.y);
        albedo = lerp(tacticalCol * float3(0.50, 0.52, 0.72), tacticalCol * float3(0.96, 1.00, 1.15), vGrad);
        roughness = 0.34;
        metallic = 0.10;
    } else if (hit.y < 2.5) {
        // 2: Layered warm yellow energy (rich golden-amber sides -> bright warm core on lit/front faces)
        float core = pow(ndv, 1.45) * (0.55 + 0.45 * ndl);
        albedo = lerp(float3(0.95, 0.62, 0.06), float3(1.0, 0.96, 0.74), core);
        roughness = 0.24;
        metallic = 0.04;
        emissiveCol = lerp(float3(0.72, 0.42, 0.04), float3(1.18, 1.05, 0.62), core) * 0.78;
    } else if (hit.y < 3.5) {
        // 3: Electric cyan crystal / neon / holo (deep teal-cyan facets -> icy-white lit core)
        float core = pow(ndv, 1.35) * (0.55 + 0.45 * ndl);
        albedo = lerp(float3(0.04, 0.74, 0.94), float3(0.82, 1.0, 1.0), core);
        roughness = 0.18;
        metallic = 0.06;
        emissiveCol = lerp(float3(0.05, 0.68, 0.90), float3(0.92, 1.15, 1.18), core) * 0.85;
    } else if (hit.y < 4.5) {
        // 4: Brushed titanium-grey mechanical attachments (claws, crane, rail barrel)
        albedo = float3(0.42, 0.49, 0.58) + float3(0.16, 0.20, 0.26) * edgeHi;
        albedo *= (1.0 - 0.42 * crevice);
        roughness = 0.36;
        metallic = 0.72;
    } else if (hit.y < 5.5) {
        // 5: Neon magenta-violet (Spawn trim, Claimer spire/halo, Extractor crystals)
        float core = pow(ndv, 1.35);
        albedo = lerp(float3(0.76, 0.14, 0.92), float3(1.0, 0.70, 1.0), core);
        roughness = 0.22;
        metallic = 0.05;
        emissiveCol = albedo * 0.85;
    } else if (hit.y < 6.5) {
        // 6: Glowing emerald healing green (Healer/Medic medical cross & nanite emitters)
        float core = pow(ndv, 1.35);
        albedo = lerp(float3(0.08, 0.80, 0.36), float3(0.76, 1.0, 0.86), core);
        roughness = 0.20;
        metallic = 0.05;
        emissiveCol = albedo * 0.90;
    } else if (hit.y < 7.5) {
        // 7: Glowing fiery siege orange (Dismantler rotary demolition saw, ruin embers & flames)
        float core = pow(ndv, 1.35);
        albedo = lerp(float3(0.95, 0.32, 0.04), float3(1.0, 0.82, 0.42), core);
        roughness = 0.24;
        metallic = 0.28;
        emissiveCol = lerp(float3(0.85, 0.26, 0.02), float3(1.15, 0.68, 0.20), core) * 0.85;
    } else if (hit.y < 8.5) {
        // 8: Charred soot (ruined tower), lit warm by nearby flames
        albedo = float3(0.11, 0.105, 0.11) + float3(0.08, 0.075, 0.08) * edgeHi;
        albedo *= (1.0 - 0.35 * crevice);
        roughness = 0.90;
        metallic = 0.05;
    } else if (hit.y < 9.5) {
        // 9: Glowing mineral in the object colour (a lab's contents and rim ring, a mineral's
        // crystals)
        float core = pow(ndv, 1.35) * (0.55 + 0.45 * ndl);
        albedo = lerp(factionCol * 0.55, saturate(factionCol * 1.15 + 0.12), core);
        roughness = 0.22;
        metallic = 0.05;
        emissiveCol = albedo * 0.75;
    } else if (hit.y < 10.5) {
        // 10: Pale crystal in the object colour, lighter at its core (a deposit's crystals)
        float core = pow(ndv, 1.2) * (0.5 + 0.5 * ndl);
        albedo = lerp(factionCol * 0.75, saturate(factionCol * 0.6 + 0.42), core);
        roughness = 0.16;
        metallic = 0.04;
        emissiveCol = albedo * 0.6;
    } else if (hit.y < 11.5) {
        // 11: Lit strip in the object colour (a deposit's ring)
        albedo = factionCol * 0.5;
        roughness = 0.3;
        metallic = 0.0;
        emissiveCol = factionCol * 0.5;
    } else {
        // 12: Glowing crimson power (deep red facets -> hot pink-white core); a power bank's
        // dims as it loses hits (energy)
        float core = pow(ndv, 2.2) * (0.5 + 0.5 * ndl);
        albedo = lerp(float3(0.42, 0.01, 0.05), float3(0.95, 0.16, 0.20), core);
        roughness = 0.18;
        metallic = 0.05;
        float dim = (kind > 20.5 && kind < 21.5) ? (0.45 + 0.55 * saturate(energy)) : 1.0;
        emissiveCol = lerp(float3(0.55, 0.01, 0.05), float3(1.15, 0.18, 0.22), core) * (0.8 * dim);
    }

    float specPow = lerp(80.0, 12.0, roughness);
    float3 F0 = lerp(float3(0.04, 0.04, 0.04), albedo, metallic);
    float3 specCol = F0 * pow(ndh, specPow) * (1.35 - roughness) * sh;

    // Crisp 3-plane directional contrast with cool studio fill light so shadowed faces stay rich & legible
    float3 hemi = lerp(gndCol, skyCol, N.y * 0.5 + 0.5);
    float3 fillLight = float3(0.36, 0.46, 0.68) * (0.34 * ndlFill * ao);
    float3 diffuse = albedo * (1.0 - metallic * 0.40) * (hemi * 0.48 * ao + fillLight + sunCol * (1.28 * ndl * sh * ao));

    // Tight local colored bounce light (GI) right next to yellow/cyan emissives
    float3 bounce = float3(0.0, 0.0, 0.0);
    if (hit.y < 1.5 || (hit.y > 3.5 && hit.y < 4.5) || hit.y > 7.5) {
        bounce = float3(1.0, 0.74, 0.14) * (exp(-max(hit.z, 0.0) * 11.5) * 0.16) +
                 (isPower ? float3(1.0, 0.12, 0.16) : float3(0.08, 0.86, 1.0)) * (exp(-max(hit.w, 0.0) * 11.5) * 0.16);
    }

    // Subtle 1-pixel anti-aliasing on internal glowing cyan/yellow trim seams
    if (hit.y < 1.5 || (hit.y > 3.5 && hit.y < 4.5)) {
        float aaYel = smoothstep(px * 1.1, 0.0, max(hit.z, 0.0));
        float aaCyn = smoothstep(px * 1.1, 0.0, max(hit.w, 0.0));
        emissiveCol += float3(1.0, 0.84, 0.28) * (aaYel * 0.55) +
                       (isPower ? float3(1.0, 0.2, 0.25) : float3(0.20, 0.94, 1.0)) * (aaCyn * 0.60);
    }

    float rim = pow(max(1.0 - ndv, 0.0), 3.2) * (0.28 * (1.0 - roughness * 0.45)) * (0.45 + 0.55 * max(N.y, 0.0));
    float3 lit = diffuse + specCol + skyCol * rim + bounce + emissiveCol;

    // Ground contact AO fade at y=0 (gentle so base faces don't crush to black)
    lit *= lerp(0.72, 1.0, smoothstep(0.0, 0.15, pos.y));
    // Standard ACES filmic tone curve (deep blacks, rich mid-tones, crisp glowing highlights)
    lit = (lit * (2.51 * lit + 0.03)) / (lit * (2.43 * lit + 0.59) + 0.14);
    lit = saturate(lit);

    // Premultiplied composite of anti-aliased silhouette over shadow/halo, then translucent glass over top
    float3 outRgb = lit * cov + bgRgb * (1.0 - cov);
    float outA = cov + bgA * (1.0 - cov);
    if (glass.a > 0.002) {
        outRgb = glass.rgb + outRgb * (1.0 - glass.a);
        outA = glass.a + outA * (1.0 - glass.a);
    }
    return float4(saturate(outRgb), saturate(outA));
}
