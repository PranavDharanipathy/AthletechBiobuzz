#version 430
layout(local_size_x = 8, local_size_y = 8) in;
layout(rgba16f, binding = 0) writeonly uniform image2D outColor;
layout(rgba16f, binding = 1) writeonly uniform image2D outInfo;

struct Prim { vec4 c; vec4 ax; vec4 ay; vec4 az; vec4 col; vec4 mat; };
struct Ball { vec4 p; vec4 v; vec4 q; vec4 w; vec4 col; };
struct Group { vec4 bound; ivec4 range; };
struct Glass { vec4 o; vec4 u; vec4 v; vec4 m; };
struct Light { vec4 c; vec4 u; vec4 v; vec4 e; };
layout(std430, binding = 0) readonly buffer P { Prim prims[]; };
layout(std430, binding = 1) readonly buffer B { Ball balls[]; };
layout(std430, binding = 2) readonly buffer G { Group groups[]; };
layout(std430, binding = 3) readonly buffer L { Glass glass[]; };
layout(std430, binding = 4) readonly buffer T { Light lights[]; };
layout(std430, binding = 5) buffer C { uint seen[]; };

uniform int nGroups, nGlass, nLights, nBalls, nFly, spp, seed;
uniform ivec2 res;
uniform vec3 camPos, camX, camY, camZ;
uniform vec4 lens;      // fx, fy, cx, cy
uniform vec2 dist;      // k1, k2
uniform vec2 aperture;  // radius, focus distance
uniform vec3 timing;    // exposure, readout, frame start
uniform float envYaw, envGain, bgGain, envPitch;
uniform float psf, inner;   // lens softness in px, how bright the inside of a ball looks
uniform int bgMode;     // 0 = panorama, 1 = flat photo
uniform vec4 floorCol, outCol;
uniform float field;
uniform vec3 grav;
uniform sampler2D envHdr, envBg;
uniform sampler2DArray tex;
uniform vec3 holes[26];

uint rs;
float rnd() {
    rs = rs * 747796405u + 2891336453u;
    uint w = ((rs >> ((rs >> 28u) + 4u)) ^ rs) * 277803737u;
    return float((w >> 22u) ^ w) * 2.3283064e-10;
}

const float PI = 3.14159265;
const float INF = 1e9;

vec3 qrot(vec4 q, vec3 v) { return v + 2.0 * cross(q.xyz, cross(q.xyz, v) + q.w * v); }
vec3 spin(vec3 v, vec3 w, float t) {
    float a = length(w) * t;
    if (abs(a) < 1e-6) return v;
    vec3 k = normalize(w);
    return v * cos(a) + cross(k, v) * sin(a) + k * dot(k, v) * (1.0 - cos(a));
}

vec2 envUv(vec3 d) {
    float cp = cos(envPitch), sp = sin(envPitch);
    d = vec3(d.x, d.y * cp - d.z * sp, d.y * sp + d.z * cp);
    return vec2(fract(atan(d.y, d.x) / (2.0 * PI) + envYaw), acos(clamp(d.z, -1.0, 1.0)) / PI);
}
vec3 env(vec3 d, float lod) { return min(textureLod(envHdr, envUv(d), lod).rgb * envGain, vec3(30.0)); }

float iBox(Prim p, vec3 ro, vec3 rd, out vec3 n) {
    vec3 o = ro - p.c.xyz;
    vec3 lo = vec3(dot(o, p.ax.xyz), dot(o, p.ay.xyz), dot(o, p.az.xyz));
    vec3 ld = vec3(dot(rd, p.ax.xyz), dot(rd, p.ay.xyz), dot(rd, p.az.xyz));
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
vec3 ballPos(int i, float t) {
    vec3 p = balls[i].p.xyz;
    if (i < nFly) p += balls[i].v.xyz * t + 0.5 * grav * t * t;
    return p;
}
bool inHole(vec3 d, float c) {
    for (int k = 0; k < 26; k++) if (dot(d, holes[k]) > c) return true;
    return false;
}

struct Hit { float t; vec3 n; vec3 col; float spec; float metal; int ball; };

// ball shell with see-through holes; returns the first solid point
void iBall(int i, vec3 ro, vec3 rd, float time, inout Hit h, bool count) {
    float r = balls[i].p.w;
    vec3 oc = ro - ballPos(i, time);
    float b = dot(oc, rd), c = dot(oc, oc) - r * r, d = b * b - c;
    if (d < 0.0) return;
    float s = sqrt(d), t = -b - s;
    if (-b + s < 1e-3) return;
    if (count) atomicAdd(seen[i * 2 + 1], 1u);
    if (t >= h.t) return;
    float ch = balls[i].v.w;
    vec4 qi = vec4(-balls[i].q.xyz, balls[i].q.w);
    vec3 n = (oc + rd * t) / r;
    if (t > 1e-3 && !inHole(qrot(qi, spin(n, -balls[i].w.xyz, time)), ch)) {
        h = Hit(t, n, balls[i].col.rgb, 0.05, 0.0, i);
        return;
    }
    t = -b + s;
    n = (oc + rd * t) / r;
    if (t < h.t && t > 1e-3 && !inHole(qrot(qi, spin(n, -balls[i].w.xyz, time)), ch))
        h = Hit(t, -n, balls[i].col.rgb * mix(balls[i].col.rgb, vec3(1), 0.3) * inner, 0.0, 0.0, i);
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

Hit trace(vec3 ro, vec3 rd, float time, float tmax, bool count) {
    Hit h = Hit(tmax, vec3(0), vec3(0), 0.0, 0.0, -1);
    for (int g = 0; g < nGroups; g++) {
        if (!sphereHit(groups[g].bound, ro, rd, count ? INF : h.t)) continue;
        ivec4 r = groups[g].range;
        for (int i = r.x; i < r.x + r.y; i++) {
            vec3 n;
            float t = prims[i].c.w < 0.5 ? iBox(prims[i], ro, rd, n) : iCaps(prims[i], ro, rd, n);
            if (t < h.t) {
                vec3 col = prims[i].col.rgb;
                if (prims[i].mat.z >= 0.0) {
                    vec3 q = ro + rd * t - prims[i].c.xyz;
                    vec3 an = abs(vec3(dot(n, prims[i].ax.xyz), dot(n, prims[i].ay.xyz), dot(n, prims[i].az.xyz)));
                    vec3 l = vec3(dot(q, prims[i].ax.xyz), dot(q, prims[i].ay.xyz), dot(q, prims[i].az.xyz));
                    vec2 uv = an.x > 0.5 ? l.yz : an.y > 0.5 ? l.xz : l.xy;
                    vec3 tx = textureLod(tex, vec3(uv * prims[i].mat.w, prims[i].mat.z), 0.0).rgb;
                    col = mix(col, tx, prims[i].col.w);
                }
                h = Hit(t, n, col, prims[i].mat.x, prims[i].mat.y, -1);
            }
        }
        for (int i = r.z; i < r.z + r.w; i++) iBall(i, ro, rd, time, h, count);
    }
    if (rd.z < 0.0) {
        float t = -ro.z / rd.z;
        if (t < h.t && t > 1e-3) {
            vec2 p = (ro + rd * t).xy;
            vec2 q = p - 72.0;
            if (max(abs(q.x), abs(q.y)) < field) {
                float n = vnoise(p * 0.15) * 0.10 + vnoise(p * 3.0) * 0.06 + vnoise(p * 9.0) * 0.05;
                vec2 s = abs(fract(p / 23.53 + 0.5) - 0.5) * 23.53;
                float seam = smoothstep(0.03, 0.12, min(s.x + 0.06 * sin(p.y * 6.0), s.y + 0.06 * sin(p.x * 6.0)));
                h = Hit(t, vec3(0, 0, 1), floorCol.rgb * (0.9 + n) * mix(0.6, 1.0, seam), 0.02, 0.0, -1);
            } else if (max(abs(q.x), abs(q.y)) < outCol.w) {
                h = Hit(t, vec3(0, 0, 1), outCol.rgb * (0.85 + 0.3 * vnoise(p * 0.3)), 0.04, 0.0, -1);
            }
        }
    }
    return h;
}

vec3 basis(vec3 n) {
    float u = rnd() * 2.0 - 1.0, a = rnd() * 2.0 * PI, s = sqrt(1.0 - u * u);
    return normalize(n + 0.999 * vec3(s * cos(a), s * sin(a), u));
}

float glassPass(vec3 ro, vec3 rd, float tmax) {
    float tr = 1.0;
    for (int i = 0; i < nGlass; i++) {
        vec3 n = cross(glass[i].u.xyz, glass[i].v.xyz);
        float dn = dot(rd, n), t = dot(glass[i].o.xyz - ro, n) / dn;
        if (t < 1e-3 || t > tmax) continue;
        vec3 q = ro + rd * t - glass[i].o.xyz;
        float a = dot(q, glass[i].u.xyz) / dot(glass[i].u.xyz, glass[i].u.xyz), b = dot(q, glass[i].v.xyz) / dot(glass[i].v.xyz, glass[i].v.xyz);
        if (abs(a) < 1.0 && abs(b) < 1.0) tr *= 0.86;
    }
    return tr;
}

vec3 lightHit(vec3 ro, vec3 rd, float tmax) {
    vec3 s = vec3(0);
    for (int i = 0; i < nLights; i++) {
        vec3 n = cross(lights[i].u.xyz, lights[i].v.xyz);
        float t = dot(lights[i].c.xyz - ro, n) / dot(rd, n);
        if (t < 1e-3 || t > tmax) continue;
        vec3 q = ro + rd * t - lights[i].c.xyz;
        if (abs(dot(q, lights[i].u.xyz)) < dot(lights[i].u.xyz, lights[i].u.xyz) && abs(dot(q, lights[i].v.xyz)) < dot(lights[i].v.xyz, lights[i].v.xyz)) s += lights[i].e.rgb;
    }
    return s;
}

vec4 ld;   // low-discrepancy pair for the light and the bounce of this sample
int sampleNo;
vec3 shade(vec3 p, vec3 rd, Hit h, float time) {
    vec3 n = h.n, o = p + n * 0.01, c = vec3(0);
    if (nLights > 0) {
        int i = sampleNo % nLights;
        vec3 lp = lights[i].c.xyz + lights[i].u.xyz * (ld.x * 2.0 - 1.0) + lights[i].v.xyz * (ld.y * 2.0 - 1.0);
        vec3 d = lp - o;
        float r2 = dot(d, d), r = sqrt(r2);
        d /= r;
        vec3 ln = cross(lights[i].u.xyz, lights[i].v.xyz);
        float area = 4.0 * length(ln), cs = dot(n, d), cl = abs(dot(normalize(ln), d));
        if (cs > 0.0 && trace(o, d, time, r - 0.1, false).t > r - 0.2)
            c += lights[i].e.rgb * cs * cl * area / r2 / PI * float(nLights) * glassPass(o, d, r);
    }
    float bz = ld.z * 2.0 - 1.0, ba = ld.w * 2.0 * PI, br = sqrt(1.0 - bz * bz);
    vec3 d = normalize(n + 0.999 * vec3(br * cos(ba), br * sin(ba), bz));
    Hit b = trace(o, d, time, INF, false);
    c += b.t < INF * 0.5 ? b.col * lights[0].v.w * 0.6 : min(env(d, 5.5), vec3(8.0 * lights[0].v.w));
    vec3 col = c * h.col * (1.0 - h.metal);
    float f = h.metal > 0.0 ? h.metal : h.spec + (1.0 - h.spec) * pow(1.0 - max(dot(-rd, n), 0.0), 5.0) * step(0.001, h.spec);
    if (f > 0.0) {
        vec3 rr = normalize(reflect(rd, n) + 0.25 * (basis(n) - n) * 0.5);
        vec3 s = env(rr, 3.0) + min(lightHit(o, rr, INF), vec3(12.0));
        col += s * f * (h.metal > 0.0 ? h.col : vec3(1));
    }
    return col;
}

void main() {
    ivec2 px = ivec2(gl_GlobalInvocationID.xy);
    if (px.x >= res.x || px.y >= res.y) return;
    vec3 acc = vec3(0);
    rs = uint(px.x) * 73856093u ^ uint(px.y) * 19349663u ^ uint(seed) * 83492791u;
    rnd();
    vec4 off = vec4(rnd(), rnd(), rnd(), rnd());
    float cover = 0.0, dep = 0.0, id = -1.0, cellGlass = 0.0;
    for (int s = 0; s < spp; s++) {
        uvec3 v = uvec3(px, uint(s) + uint(seed) * 4096u) * 1664525u + 1013904223u;
        v.x += v.y * v.z; v.y += v.z * v.x; v.z += v.x * v.y;
        v ^= v >> 16u;
        v.x += v.y * v.z; v.y += v.z * v.x; v.z += v.x * v.y;
        rs = v.x;
        sampleNo = s;
        ld = fract(off + float(s / max(nLights, 1)) * vec4(0.7548777, 0.5698403, 0.0, 0.0) + float(s) * vec4(0.0, 0.0, 0.7548777, 0.5698403));
        float ga = 6.2831853 * rnd(), gr = psf * sqrt(-2.0 * log(rnd() + 1e-6));
        vec2 uv = vec2(px) + vec2(rnd(), rnd()) + gr * vec2(cos(ga), sin(ga));
        float time = timing.z + timing.y * uv.y / float(res.y) + timing.x * (float(s) + rnd()) / float(spp);
        vec2 q = (uv - lens.zw) / lens.xy, m = q;
        for (int k = 0; k < 10; k++) {
            float r2 = dot(m, m);
            m = q / (1.0 + dist.x * r2 + dist.y * r2 * r2);
        }
        vec3 rd = normalize(camX * m.x + camY * m.y + camZ), ro = camPos;
        if (aperture.x > 0.0) {
            float a = rnd() * 2.0 * PI, r = sqrt(rnd()) * aperture.x;
            vec3 f = ro + rd * (aperture.y / dot(rd, camZ));
            ro += (camX * cos(a) + camY * sin(a)) * r;
            rd = normalize(f - ro);
        }
        vec3 thr = vec3(1), col = vec3(0);
        Hit h = trace(ro, rd, time, INF, true);
        if (h.ball >= 0) atomicAdd(seen[h.ball * 2], 1u);
        // clear panels in front of the hit: reflect, haze, tint. Order doesn't matter for thin clear sheets
        for (int i = 0; i < nGlass; i++) {
            vec3 n = cross(glass[i].u.xyz, glass[i].v.xyz);
            float t = dot(glass[i].o.xyz - ro, n) / dot(rd, n);
            if (t < 1e-3 || t > h.t) continue;
            vec3 p = ro + rd * t, k = p - glass[i].o.xyz;
            float a = dot(k, glass[i].u.xyz) / dot(glass[i].u.xyz, glass[i].u.xyz), b = dot(k, glass[i].v.xyz) / dot(glass[i].v.xyz, glass[i].v.xyz);
            if (abs(a) > 1.0 || abs(b) > 1.0) continue;
            if (glass[i].m.y > 0.5 && b > 1.0 - 2.0 * abs(a)) continue;
            n = normalize(n);
            if (dot(n, rd) > 0.0) n = -n;
            float c = -dot(n, rd), f = 0.04 + 0.96 * pow(1.0 - c, 5.0);
            f = 2.0 * f / (1.0 + f);
            float wob = glass[i].m.z;
            vec3 nn = normalize(n + wob * (vec3(vnoise(p.xy * 0.25), vnoise(p.yz * 0.25 + 7.0), vnoise(p.zx * 0.25 + 3.0)) - 0.5));
            vec3 rr = reflect(rd, nn);
            float haze = glass[i].m.x * (0.6 + 0.8 * vnoise(p.xz * 0.7 + p.y));
            vec3 refl = env(rr, 2.0);
            refl += min(lightHit(p, rr, INF), vec3(20.0));
            col += thr * (refl * f + haze * lights[0].v.w * vec3(0.95, 0.97, 1.0));
            thr *= (1.0 - f) * (1.0 - haze) * vec3(0.95, 0.965, 0.97);
            if (glass[i].m.w > 0.5) cellGlass += 1.0;
        }
        if (h.t < INF * 0.5) {
            col += thr * shade(ro + rd * h.t, rd, h, time);
            dep += h.t;
        } else {
            vec3 bg = bgMode == 0 ? textureLod(envBg, envUv(rd), 0.0).rgb : textureLod(envBg, uv / vec2(res), 0.0).rgb;
            vec3 l = lightHit(ro, rd, INF);
            col += thr * (l.r + l.g > 0.0 ? min(l, vec3(8.0)) : bg * bgGain);
            dep += 1000.0;
        }
        if (h.ball >= 0 && h.ball < nFly) { cover += 1.0; id = float(h.ball); }
        acc += min(col, vec3(20.0));
    }
    float k = 1.0 / float(spp);
    imageStore(outColor, px, vec4(acc * k, 1));
    imageStore(outInfo, px, vec4(cover * k, id, dep * k, cellGlass * k));
}
