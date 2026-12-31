#version 430
layout(local_size_x = 8, local_size_y = 8) in;
layout(rgba16f, binding = 0) uniform image2D outColor;    // linear light
layout(rgba16f, binding = 1) uniform image2D outMask;     // red rib, blue rib, flying balls, plastic
layout(r8ui, binding = 2) writeonly uniform uimage2D outRib;
layout(rgba16f, binding = 3) uniform image2D still;       // the scene without its flying balls

struct Prim { vec4 c; vec4 ax; vec4 ay; vec4 az; vec4 col; vec4 mat; };
struct Ball { vec4 p; vec4 v; vec4 q; vec4 w; vec4 col; vec4 a; vec4 v2; };
struct Group { vec4 bound; ivec4 range; vec4 move; };
struct Glass { vec4 o; vec4 u; vec4 v; vec4 m; vec4 move; };
struct Light { vec4 c; vec4 u; vec4 v; vec4 e; };
struct View { vec4 org; vec4 size; vec4 time; vec4 pos; vec4 X; vec4 Y; vec4 Z; vec4 turn; };
layout(std430, binding = 0) readonly buffer P { Prim prims[]; };
layout(std430, binding = 1) readonly buffer B { Ball balls[]; };
layout(std430, binding = 2) readonly buffer G { Group groups[]; };
layout(std430, binding = 3) readonly buffer L { Glass glass[]; };
layout(std430, binding = 4) readonly buffer T { Light lights[]; };
layout(std430, binding = 5) buffer C { uint seen[]; };
layout(std430, binding = 6) readonly buffer V { View views[]; };
layout(std430, binding = 7) readonly buffer K { vec4 caps[]; };   // per view: 24 streak boxes (x0 y0 x1 y1)
layout(std430, binding = 9) readonly buffer N { int inView[]; };  // per view: how many groups it can see, then which (256)

uniform vec4 jit[64];           // where in the pixel and in the lens each sample goes: lens softness included, mean exactly 0
uniform int nPanes;
uniform vec4 paneBound[12];     // clear sheets by CELL
uniform ivec2 paneRange[12];
uniform int nGroups, nGlass, nLights, nBalls, nFly, spp, seed;
uniform int view, mode;       // 0 everything, 1 without flying balls, 2 flying balls over `still`
uniform ivec2 base, stillOff;
uniform vec4 lens;            // fx, fy, cx, cy of the full frame
uniform vec2 dist, aperture;
uniform float crinkle;      // creased sheets: a lamp comes back as many flecks and broken lines
uniform float hot, gloss, sharp;   // brightest lamp the lens may see (x amb), shine of the balls, how sharp things mirror (1 = as painted plastic)
uniform float envYaw, envGain, bgGain, envPitch, inner, amb, field, thru;
uniform vec3 envTint;
uniform vec4 floorCol, outCol;
uniform vec4 floorKind;       // seam depth, texture layer or -1, uv, texture mix (outside floor)
uniform sampler2D envHdr, envBg;
uniform sampler2DArray tex;
uniform vec3 holes[26], holes2[26];
uniform vec3 ribIn[23], ribOut[23];   // planes u, h, offset of the CELL rib's inner and outer outline

uint rs;
float rnd() {
    rs = rs * 747796405u + 2891336453u;
    uint w = ((rs >> ((rs >> 28u) + 4u)) ^ rs) * 277803737u;
    return float((w >> 22u) ^ w) * 2.3283064e-10;
}
const float PI = 3.14159265, INF = 1e9;
const vec3 PIVOT = vec3(0.0, 72.0, 43.95);

vec3 qrot(vec4 q, vec3 v) { return v + 2.0 * cross(q.xyz, cross(q.xyz, v) + q.w * v); }
vec3 spin(vec3 v, vec3 w, float t) {
    float a = length(w) * t;
    if (abs(a) < 1e-6) return v;
    vec3 k = normalize(w);
    return v * cos(a) + cross(k, v) * sin(a) + k * dot(k, v) * (1.0 - cos(a));
}
vec3 rx(vec3 v, float a) { float c = cos(a), s = sin(a); return vec3(v.x, v.y * c - v.z * s, v.y * s + v.z * c); }

vec2 envUv(vec3 d) {
    float cp = cos(envPitch), sp = sin(envPitch);
    d = vec3(d.x, d.y * cp - d.z * sp, d.y * sp + d.z * cp);
    return vec2(fract(envYaw - atan(d.y, d.x) / (2.0 * PI)), acos(clamp(d.z, -1.0, 1.0)) / PI);
}
vec3 env(vec3 d, float lod) { return min(textureLod(envHdr, envUv(d), lod).rgb, vec3(30.0)) * envGain * envTint; }

float iBox(Prim p, vec3 ro, vec3 rd, out vec3 n) {
    vec3 o = ro - p.c.xyz;
    vec3 lo = vec3(dot(o, p.ax.xyz), dot(o, p.ay.xyz), dot(o, p.az.xyz));
    vec3 ld = vec3(dot(rd, p.ax.xyz), dot(rd, p.ay.xyz), dot(rd, p.az.xyz));
    ld = mix(ld, vec3(1e-9), lessThan(abs(ld), vec3(1e-9)));
    vec3 h = vec3(p.ax.w, p.ay.w, p.az.w);
    vec3 m = 1.0 / ld, k = abs(m) * h, a = -m * lo;
    vec3 t1 = a - k, t2 = a + k;
    float tn = max(max(t1.x, t1.y), t1.z), tf = min(min(t2.x, t2.y), t2.z);
    if (tn > tf || tn < 1e-3) return INF;
    vec3 s = -sign(ld) * step(t1.yzx, t1.xyz) * step(t1.zxy, t1.xyz);
    n = p.ax.xyz * s.x + p.ay.xyz * s.y + p.az.xyz * s.z;
    return tn;
}
float iCaps(Prim p, vec3 ro, vec3 rd, out vec3 n) {
    vec3 pa = p.c.xyz - p.ax.xyz * p.ax.w, ba = p.ax.xyz * 2.0 * p.ax.w, oa = ro - pa;
    float r = p.ay.w, baba = dot(ba, ba), bard = dot(ba, rd), baoa = dot(ba, oa), rdoa = dot(rd, oa), oaoa = dot(oa, oa);
    float a = baba - bard * bard, b = baba * rdoa - baoa * bard, c = baba * oaoa - baoa * baoa - r * r * baba;
    float h = b * b - a * c;
    if (h < 0.0) return INF;
    float t = (-b - sqrt(h)) / a, y = baoa + t * bard;
    if (!(y > 0.0 && y < baba)) {
        vec3 oc = y <= 0.0 ? oa : ro - (pa + ba);
        b = dot(rd, oc);
        c = dot(oc, oc) - r * r;
        h = b * b - c;
        if (h < 0.0) return INF;
        t = -b - sqrt(h);
        y = y <= 0.0 ? 0.0 : baba;
    }
    if (t < 1e-3) return INF;
    n = (oa + t * rd - ba * clamp(y / baba, 0.0, 1.0)) / r;
    return t;
}
float iCyl(Prim p, vec3 ro, vec3 rd, out vec3 n) {     // flat ended: wheels, tins
    vec3 o = ro - p.c.xyz, x = p.ax.xyz;
    float r = p.ay.w, h = p.ax.w, dx = dot(rd, x), ox = dot(o, x);
    vec3 d = rd - x * dx, q = o - x * ox;
    float a = dot(d, d), b = dot(d, q), c = dot(q, q) - r * r, k = b * b - a * c;
    if (k < 0.0) return INF;
    float s = sqrt(k), t = (-b - s) / a, y = ox + t * dx;
    if (t > 1e-3 && abs(y) < h) { n = (q + d * t) / r; return t; }
    if (abs(dx) < 1e-6) return INF;
    t = (-sign(dx) * h - ox) / dx;
    vec3 w = q + d * t;
    if (t < 1e-3 || dot(w, w) > r * r) return INF;
    n = -sign(dx) * x;
    return t;
}
// CELL rib: a rounded pentagon ring. ax = u, ay = along the arm, az = h
float iRib(Prim p, vec3 ro, vec3 rd, out vec3 n, out float rim) {
    vec3 o = ro - p.c.xyz;
    vec3 lo = vec3(dot(o, p.ax.xyz), dot(o, p.ay.xyz), dot(o, p.az.xyz));
    vec3 ld = vec3(dot(rd, p.ax.xyz), dot(rd, p.ay.xyz), dot(rd, p.az.xyz));
    if (abs(ld.y) < 1e-9) ld.y = 1e-9;
    float a = (-p.ay.w - lo.y) / ld.y, b = (p.ay.w - lo.y) / ld.y;
    float t0 = min(a, b), t1 = max(a, b);
    vec3 nn = vec3(0.0, -sign(ld.y), 0.0);
    vec2 q = lo.xz, d = ld.xz;
    for (int i = 0; i < 23; i++) {
        float dn = dot(ribOut[i].xy, d), s = (ribOut[i].z - dot(ribOut[i].xy, q)) / dn;
        if (abs(dn) < 1e-9) { if (dot(ribOut[i].xy, q) > ribOut[i].z) return INF; continue; }
        if (dn < 0.0) { if (s > t0) { t0 = s; nn = vec3(ribOut[i].x, 0.0, ribOut[i].y); } }
        else t1 = min(t1, s);
    }
    if (t0 >= t1 || t1 < 1e-3) return INF;
    float h0 = -INF, h1 = INF;
    vec3 hn = vec3(0);
    for (int i = 0; i < 23; i++) {
        float dn = dot(ribIn[i].xy, d), s = (ribIn[i].z - dot(ribIn[i].xy, q)) / dn;
        if (abs(dn) < 1e-9) { if (dot(ribIn[i].xy, q) > ribIn[i].z) { h0 = INF; break; } continue; }
        if (dn < 0.0) h0 = max(h0, s);
        else if (s < h1) { h1 = s; hn = -vec3(ribIn[i].x, 0.0, ribIn[i].y); }
    }
    float t = max(t0, 1e-3);
    if (h0 < h1 && t > h0 && t < h1) { t = h1; nn = hn; }
    if (t >= t1) return INF;
    vec3 w = lo + ld * t;
    rim = fract((abs(nn.y) > 0.5 ? 0.3 : atan(w.x, w.z - 5.0) * 5.2 + 0.25));
    n = normalize(p.ax.xyz * nn.x + p.ay.xyz * nn.y + p.az.xyz * nn.z);
    return t;
}
vec3 ballPos(int i, float t) {
    vec3 p = balls[i].p.xyz;
    if (i >= nFly) return p;
    float k = balls[i].a.w;
    vec3 a = balls[i].a.xyz;
    if (t <= k) return p + balls[i].v.xyz * t + 0.5 * a * t * t;
    p += balls[i].v.xyz * k + 0.5 * a * k * k;
    t -= k;
    return p + balls[i].v2.xyz * t + 0.5 * a * t * t;
}
bool inHole(vec3 d, float c, bool big) {
    if (c > 1.0) return false;
    if (big) { for (int k = 0; k < 26; k++) if (dot(d, holes2[k]) > c) return true; }
    else for (int k = 0; k < 26; k++) if (dot(d, holes[k]) > c) return true;
    return false;
}

struct Hit { float t; vec3 n; vec3 col; float spec; float metal; int ball; int rib; };

void iBall(int i, vec3 ro, vec3 rd, float time, inout Hit h, int count) {
    float r = balls[i].p.w;
    if (r <= 0.0) return;
    vec3 oc = ro - ballPos(i, time);
    float b = dot(oc, rd), c = dot(oc, oc) - r * r, d = b * b - c;
    if (d < 0.0) return;
    float s = sqrt(d), t = -b - s;
    if (-b + s < 1e-3) return;
    if (count >= 0) atomicAdd(seen[(count + i) * 3 + 1], 1u);
    if (t >= h.t) return;
    float ch = balls[i].v.w;
    bool big = balls[i].col.w > 0.5;
    vec4 qi = vec4(-balls[i].q.xyz, balls[i].q.w);
    vec3 n = (oc + rd * t) / r;
    if (t > 1e-3 && !inHole(qrot(qi, spin(n, -balls[i].w.xyz, time)), ch, big)) {
        h = Hit(t, n, balls[i].col.rgb, gloss, 0.0, i, 0);
        return;
    }
    t = -b + s;
    n = (oc + rd * t) / r;
    if (t < h.t && t > 1e-3 && !inHole(qrot(qi, spin(n, -balls[i].w.xyz, time)), ch, big))
        h = Hit(t, -n, balls[i].col.rgb * mix(balls[i].col.rgb, vec3(1), 0.3) * inner, 0.0, 0.0, i, 0);
}

float hash2(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float vnoise(vec2 p) {
    vec2 i = floor(p), f = fract(p);
    f = f * f * (3.0 - 2.0 * f);
    return mix(mix(hash2(i), hash2(i + vec2(1, 0)), f.x), mix(hash2(i + vec2(0, 1)), hash2(i + vec2(1, 1)), f.x), f.y);
}
bool sphereHit(vec4 s, vec3 ro, vec3 rd, float tmax) {
    vec3 oc = ro - s.xyz;
    float b = dot(oc, rd), c = dot(oc, oc) - s.w * s.w;
    if (c < 0.0) return true;
    float d = b * b - c;
    return d > 0.0 && b < 0.0 && -b - sqrt(d) < tmax;
}
vec3 back(vec3 p, vec4 mv, float t) { return rx(p - PIVOT, -mv.w * t) + PIVOT - mv.xyz * t; }

// count: -1, or where this view's ball counters start
Hit trace(vec3 ro0, vec3 rd0, float time, float tmax, int count) {
    Hit h = Hit(tmax, vec3(0), vec3(0), 0.0, 0.0, -1, 0);
    int ng = count >= 0 ? inView[view * 256] : nGroups;
    for (int gi = 0; gi < ng; gi++) {
        int g = count >= 0 ? inView[view * 256 + 1 + gi] : gi;
        vec3 ro = ro0, rd = rd0;
        vec4 mv = groups[g].move;
        bool moves = dot(mv, mv) > 0.0;
        if (moves) { ro = back(ro0, mv, time); rd = rx(rd0, -mv.w * time); }
        if (!sphereHit(groups[g].bound, ro, rd, count >= 0 && groups[g].range.w > 0 ? INF : h.t)) continue;
        ivec4 r = groups[g].range;
        for (int i = r.x; i < r.x + r.y; i++) {
            vec3 n;
            float rim = 0.0, k = prims[i].c.w, t;
            if (k < 0.5) t = iBox(prims[i], ro, rd, n);
            else if (k < 1.5) t = iCaps(prims[i], ro, rd, n);
            else if (k < 2.5) t = iRib(prims[i], ro, rd, n, rim);
            else t = iCyl(prims[i], ro, rd, n);
            if (t < h.t) {
                vec3 col = prims[i].col.rgb;
                vec4 m = prims[i].mat;
                int rib = 0;
                if (k > 1.5 && k < 2.5) {
                    rib = int(m.w);
                    col *= mix(1.0, 0.45, step(0.86, rim));
                } else if (m.z >= 0.0) {
                    vec3 q = ro + rd * t - prims[i].c.xyz;
                    vec3 an = vec3(dot(n, prims[i].ax.xyz), dot(n, prims[i].ay.xyz), dot(n, prims[i].az.xyz)), aa = abs(an);
                    vec3 l = vec3(dot(q, prims[i].ax.xyz), dot(q, prims[i].ay.xyz), dot(q, prims[i].az.xyz));
                    if (m.w > 0.0) {
                        vec2 uv = k > 0.5 ? l.xy + l.z : aa.x > 0.5 ? l.yz : aa.y > 0.5 ? l.xz : l.xy;
                        col = mix(col, textureLod(tex, vec3(uv * m.w, m.z), 0.0).rgb, prims[i].col.w);
                    } else if (m.w > -1.5 ? aa.y > 0.5 : an.z < -0.5) {    // a print over the whole face
                        vec2 uv = m.w > -1.5 ? vec2(l.x / prims[i].ax.w * an.y, -l.z / prims[i].az.w) : l.xy / vec2(prims[i].ax.w, prims[i].ay.w);
                        col = textureLod(tex, vec3(uv * 0.5 + 0.5, m.z), 0.0).rgb;
                    }
                }
                else rib = int(m.w);
                h = Hit(t, moves ? rx(n, mv.w * time) : n, col, m.x, m.y, -1, rib);
            }
        }
        for (int i = r.z; i < r.z + r.w; i++) if (mode != 1 || i >= nFly) iBall(i, ro, rd, time, h, count);
    }
    if (rd0.z < 0.0) {
        float t = -ro0.z / rd0.z;
        if (t < h.t && t > 1e-3) {
            vec2 p = (ro0 + rd0 * t).xy;
            vec2 q = p - 72.0;
            float far = max(abs(q.x), abs(q.y));
            if (far < field) {
                float n = vnoise(p * 0.15) * 0.10 + vnoise(p * 3.0) * 0.06 + vnoise(p * 9.0) * 0.05;
                vec2 s = abs(fract((p - 1.5) / 23.5 + 0.5) - 0.5) * 23.5;
                float seam = smoothstep(0.03, 0.14, min(s.x + 0.4 * abs(sin(p.y * 1.7)), s.y + 0.4 * abs(sin(p.x * 1.7))));
                h = Hit(t, vec3(0, 0, 1), floorCol.rgb * (0.9 + n) * mix(1.0 - floorKind.x, 1.0, seam), 0.02, 0.0, -1, 0);
            } else if (far < outCol.w) {
                vec3 c = outCol.rgb * (0.85 + 0.3 * vnoise(p * 0.3));
                if (floorKind.y >= 0.0) c = mix(c, textureLod(tex, vec3(p * floorKind.z, floorKind.y), 0.0).rgb, floorKind.w);
                h = Hit(t, vec3(0, 0, 1), c, 0.04, 0.0, -1, 0);
            }
        }
    }
    return h;
}

vec3 basis(vec3 n) {
    float u = rnd() * 2.0 - 1.0, a = rnd() * 2.0 * PI, s = sqrt(1.0 - u * u);
    return normalize(n + 0.999 * vec3(s * cos(a), s * sin(a), u));
}

bool onGlass(int i, vec3 ro, vec3 rd, out float t, out vec2 ab, out vec3 n) {
    n = cross(glass[i].u.xyz, glass[i].v.xyz);
    float dn = dot(rd, n);
    if (abs(dn) < 1e-9) return false;
    t = dot(glass[i].o.xyz - ro, n) / dn;
    if (t < 1e-3) return false;
    vec3 k = ro + rd * t - glass[i].o.xyz;
    ab = vec2(dot(k, glass[i].u.xyz) / dot(glass[i].u.xyz, glass[i].u.xyz), dot(k, glass[i].v.xyz) / dot(glass[i].v.xyz, glass[i].v.xyz));
    if (abs(ab.x) > 1.0 || abs(ab.y) > 1.0) return false;
    return !(glass[i].m.y > 0.5 && glass[i].m.y < 1.5 && ab.y > 1.0 - 2.0 * abs(ab.x));
}
float glassPass(vec3 ro0, vec3 rd0, float tmax, float time) {
    float tr = 1.0;
    for (int g = 0; g < nPanes; g++) if (sphereHit(paneBound[g], ro0, rd0, tmax)) for (int i = paneRange[g].x; i < paneRange[g].y; i++) {
        vec3 ro = ro0, rd = rd0, n;
        if (glass[i].move.w != 0.0) { ro = back(ro0, glass[i].move, time); rd = rx(rd0, -glass[i].move.w * time); }
        float t;
        vec2 ab;
        if (glass[i].m.w < 1.5 && onGlass(i, ro, rd, t, ab, n) && t < tmax) tr *= 0.88;
    }
    return tr;
}
vec3 lightHit(vec3 ro, vec3 rd, float tmax) {
    vec3 s = vec3(0);
    for (int i = 0; i < nLights; i++) {
        vec3 n = cross(lights[i].u.xyz, lights[i].v.xyz);
        float dn = dot(rd, n), t = dot(lights[i].c.xyz - ro, n) / dn;
        if (t < 1e-3 || t > tmax) continue;
        vec3 q = ro + rd * t - lights[i].c.xyz;
        if (abs(dot(q, lights[i].u.xyz)) < dot(lights[i].u.xyz, lights[i].u.xyz) && abs(dot(q, lights[i].v.xyz)) < dot(lights[i].v.xyz, lights[i].v.xyz)) s += lights[i].e.rgb;
    }
    return s;
}

vec4 ld;
int sampleNo;
vec3 shade(vec3 p, vec3 rd, Hit h, float time) {
    if (h.metal < 0.0) return h.col * -h.metal;          // shines by itself
    vec3 n = h.n, o = p + n * 0.01, c = vec3(0);
    float soft = h.ball >= 0 ? thru : 0.0;               // POLLEN lets some light through
    if (nLights > 0) {
        int i = sampleNo % nLights;
        vec3 lp = lights[i].c.xyz + lights[i].u.xyz * (ld.x * 2.0 - 1.0) + lights[i].v.xyz * (ld.y * 2.0 - 1.0);
        vec3 d = lp - o;
        float r2 = dot(d, d), r = sqrt(r2);
        d /= r;
        vec3 ln = cross(lights[i].u.xyz, lights[i].v.xyz);
        float area = 4.0 * length(ln), cs = dot(n, d), cl = abs(dot(normalize(ln), d));
        vec3 e = lights[i].e.rgb * cl * area / r2 / PI * float(nLights);
        if (lights[i].u.w > 0.0) {      // the sun through slats: bright and dark stripes, period u.w, lit share v.w
            float k = dot(o, normalize(lights[i].u.xyz)) / lights[i].u.w;
            e *= smoothstep(0.0, 0.06, lights[i].v.w - abs(fract(k) - 0.5) * 2.0);
        }
        if (cs > 0.0 && trace(o, d, time, r - 0.1, -1).t > r - 0.2) c += e * cs * glassPass(o, d, r, time);
        c += e * soft * 0.35;
    }
    float bz = ld.z * 2.0 - 1.0, ba = ld.w * 2.0 * PI, br = sqrt(1.0 - bz * bz);
    vec3 d = normalize(n + 0.999 * vec3(br * cos(ba), br * sin(ba), bz));
    Hit b = trace(o, d, time, INF, -1);
    c += b.t < INF * 0.5 ? (b.metal < 0.0 ? b.col * min(-b.metal, 4.0) : b.col * amb * 0.6 * envTint) : min(env(d, 5.5), vec3(8.0 * amb));
    vec3 col = c * h.col * (1.0 - h.metal);
    float f = h.metal > 0.0 ? h.metal : h.spec + (1.0 - h.spec) * pow(1.0 - max(dot(-rd, n), 0.0), 5.0) * step(0.001, h.spec);
    if (f > 0.0) {
        vec3 rr = normalize(reflect(rd, n) + 0.25 / sharp * (basis(n) - n) * 0.5);
        vec3 s = env(rr, 3.0) + min(lightHit(o, rr, INF), vec3((h.ball >= 0 ? hot : 12.0) * amb));
        if (rr.z < 0.0) s = floorCol.rgb * amb;
        col += s * f * (h.metal > 0.0 ? h.col : vec3(1));
    }
    return col;
}

void main() {
    View w = views[view];
    ivec2 lp = ivec2(gl_GlobalInvocationID.xy) + base;
    if (lp.x >= int(w.size.x) || lp.y >= int(w.size.y)) return;
    ivec2 at = lp + ivec2(w.org.zw);
    vec2 px = vec2(lp) + w.org.xy;
    int count = int(w.time.w);
    vec3 bg = vec3(0);
    if (mode == 2) {
        bg = imageLoad(still, at + stillOff).rgb;
        bool any_ = false;
        for (int i = 0; i < min(nFly, 24); i++) {
            vec4 b = caps[view * 24 + i];
            if (px.x >= b.x && px.y >= b.y && px.x <= b.z && px.y <= b.w) { any_ = true; break; }
        }
        if (!any_) { imageStore(outColor, at, vec4(bg, 1)); imageStore(outMask, at, vec4(0)); return; }
    }
    uvec2 ip = uvec2(ivec2(px));
    uint sd = uint(seed) + uint(w.size.z);
    rs = ip.x * 73856093u ^ ip.y * 19349663u ^ sd * 83492791u;
    rnd();
    // every pixel uses the same samples (lens, time, lamps): noise from pixel to pixel would turn into coloured speckle behind the Bayer filter
    vec4 off = vec4(hash2(vec2(sd, 1.0)), hash2(vec2(sd, 2.0)), hash2(vec2(sd, 3.0)), hash2(vec2(sd, 4.0))) + 0.08 * vec4(rnd(), rnd(), rnd(), rnd());
    vec3 acc = vec3(0);
    vec4 mask = vec4(0);
    int nb = 0;
    uint ribId = 0u;
    for (int s = 0; s < spp; s++) {
        uvec3 v = uvec3(7u, 11u, uint(s) + sd * 4096u) * 1664525u + 1013904223u;
        v.x += v.y * v.z; v.y += v.z * v.x; v.z += v.x * v.y;
        v ^= v >> 16u;
        v.x += v.y * v.z; v.y += v.z * v.x; v.z += v.x * v.y;
        rs = v.x;
        sampleNo = s;
        ld = fract(off + float(s / max(nLights, 1)) * vec4(0.7548777, 0.5698403, 0.0, 0.0) + float(s) * vec4(0.0, 0.0, 0.7548777, 0.5698403));
        vec2 uv = px + 0.5;
        float time = w.time.z + w.time.y * uv.y + w.time.x * (float(s) + 0.5) / float(spp);   // the row that reads this pixel
        uv += jit[s].xy;
        vec2 q = (uv - lens.zw) / lens.xy, m = q;
        for (int k = 0; k < 10; k++) {
            float r2 = dot(m, m);
            m = q / (1.0 + dist.x * r2 + dist.y * r2 * r2);
        }
        vec3 rd = normalize(w.X.xyz * m.x + w.Y.xyz * m.y + w.Z.xyz), ro = w.pos.xyz;
        rd = spin(rd, w.turn.xyz, time - w.time.z);
        if (aperture.x > 0.0) {
            vec3 f = ro + rd * (aperture.y / dot(rd, w.Z.xyz));
            ro += (w.X.xyz * jit[s].z + w.Y.xyz * jit[s].w) * aperture.x;
            rd = normalize(f - ro);
        }
        Hit h = trace(ro, rd, time, INF, count);
        bool fly = h.ball >= 0 && h.ball < nFly;
        if (h.ball >= 0 && count >= 0) atomicAdd(seen[(count + h.ball) * 3], 1u);
        if (mode == 2 && !fly) { if (h.ball < 0) continue; }
        vec3 thr = vec3(1), col = vec3(0);
        bool clear_ = false;
        for (int g = 0; g < nPanes; g++) if (sphereHit(paneBound[g], ro, rd, h.t)) for (int i = paneRange[g].x; i < paneRange[g].y; i++) {
            vec3 go = ro, gd = rd, n;
            bool mv = glass[i].move.w != 0.0;
            if (mv) { go = back(ro, glass[i].move, time); gd = rx(rd, -glass[i].move.w * time); }
            float t;
            vec2 ab;
            if (!onGlass(i, go, gd, t, ab, n) || t > h.t) continue;
            if (glass[i].m.w > 1.5) {       // a safety net between the lens and the field
                if (mode == 2 && !fly) continue;
                vec2 k = ab * vec2(length(glass[i].u.xyz), length(glass[i].v.xyz));
                k += 0.8 * vec2(vnoise(k * 0.03), vnoise(k * 0.03 + 40.0));
                k = vec2(k.x + k.y, k.x - k.y) * 0.7071 / glass[i].m.x;
                k = abs(fract(k) - 0.5) * glass[i].m.x;
                if (min(k.x, k.y) < glass[i].m.y - 2.0) { col += thr * glass[i].m.z * amb; thr = vec3(0); }
                continue;
            }
            if (glass[i].m.w > 0.5) clear_ = true;
            if (mode == 2 && !fly) continue;
            n = normalize(n);
            if (dot(n, gd) > 0.0) n = -n;
            float c = -dot(n, gd), f = 0.04 + 0.96 * pow(1.0 - c, 5.0);
            f = 2.0 * f / (1.0 + f);
            float wob = glass[i].m.z, sc = length(glass[i].u.xyz);
            vec2 g = ab * vec2(length(glass[i].u.xyz), length(glass[i].v.xyz)) + float(i) * 13.0;
            // sheets bent into grooves: waves along one side, slow bulge over both
            vec2 bend = vec2(vnoise(vec2(g.x * 0.55, g.y * 0.06)) - 0.5, vnoise(g * 0.17 + 5.0) - 0.5) + 0.35 * (vec2(vnoise(g * 0.9 + 3.0), vnoise(g * 0.8 + 9.0)) - 0.5);
            if (hot > 25.0) bend += 0.22 * (vec2(vnoise(vec2(g.x * 4.0, g.y * 0.7) + 11.0), vnoise(g * 3.3 + 17.0)) - 0.5);
            if (crinkle > 0.0) {
                float fold = abs(vnoise(vec2(g.x * 0.35 + g.y * 0.2, g.y * 0.12) + 31.0) - 0.5);
                bend += crinkle * (vec2(vnoise(g * 1.1 + 21.0), vnoise(g * 1.4 + 27.0)) - 0.5) + crinkle * 0.6 * smoothstep(0.06, 0.0, fold) * (vec2(vnoise(g * 0.5), vnoise(g * 0.6 + 7.0)) - 0.5);
            }
            vec3 nn = normalize(n + wob * (bend.x * normalize(glass[i].u.xyz) + bend.y * normalize(glass[i].v.xyz)));
            vec3 rr = reflect(gd, nn);
            if (mv) rr = rx(rr, glass[i].move.w * time);
            float scr = step(0.985, vnoise(vec2(g.x * 7.0 + g.y * 2.0, g.y * 0.4))) * 0.12;
            float haze = min(glass[i].m.x * (0.5 + vnoise(g * 0.7)) + scr * step(0.02, glass[i].m.x), 0.9);
            vec3 refl = env(rr, 2.0), lamp = min(lightHit(ro + rd * t, rr, INF), vec3(hot * amb));
            if (hot > 25.0 && lamp.g > 0.0 && trace(ro + rd * t + rr * 0.3, rr, time, 160.0, -1).t < 159.0) lamp = vec3(0);      // somebody stands before the lamp
            refl += lamp;
            if (rr.z < 0.0) refl = floorCol.rgb * amb;
            col += thr * (refl * f + haze * amb * envTint * vec3(0.8, 0.82, 0.85));
            thr *= (1.0 - f) * (1.0 - haze) * vec3(0.95, 0.965, 0.97);
        }
        if (h.ball >= 0 && clear_ && count >= 0) atomicAdd(seen[(count + h.ball) * 3 + 2], 1u);
        if (mode == 2 && !fly) continue;
        if (clear_) mask.w += 1.0;
        if (h.rib > 0) {
            if (h.rib <= 4) mask.x += 1.0; else if (h.rib <= 8) mask.y += 1.0;
            ribId = uint(h.rib);
        }
        if (h.t < INF * 0.5) col += thr * shade(ro + rd * h.t, rd, h, time);
        else {
            vec3 l = lightHit(ro, rd, INF);
            col += thr * (l.r + l.g > 0.0 ? min(l, vec3(max(12.0, hot * 0.5) * amb)) : textureLod(envBg, envUv(rd), 0.0).rgb * bgGain * envTint);
        }
        if (fly) { mask.z += 1.0; nb++; }
        acc += min(col, vec3(max(20.0, hot * 0.5) * amb));
    }
    float k = 1.0 / float(spp);
    if (mode == 2) acc += bg * float(spp - nb);
    imageStore(outColor, at, vec4(acc * k, 1));
    imageStore(outMask, at, mask * k);
    if (mode == 0) imageStore(outRib, at, uvec4(ribId));
}
