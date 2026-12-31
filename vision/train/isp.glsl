#version 430
#define PASS 0
layout(local_size_x = 8, local_size_y = 8) in;
struct View { vec4 org; vec4 size; vec4 time; vec4 pos; vec4 X; vec4 Y; vec4 Z; vec4 turn; };
layout(std430, binding = 6) readonly buffer V { View views[]; };
layout(std430, binding = 8) readonly buffer R { vec4 rows[]; };
uniform int view, rowStep;
uniform ivec2 base;
ivec2 at0, sz;
ivec2 cl(ivec2 p) { return clamp(p, ivec2(0), sz - 1) + at0; }
ivec2 mir(ivec2 p) { p = abs(p); p = (sz - 1) - abs((sz - 1) - p); return p + at0; }   // keeps the Bayer colour

uint rs;
float rnd() {
    rs = rs * 747796405u + 2891336453u;
    uint w = ((rs >> ((rs >> 28u) + 4u)) ^ rs) * 277803737u;
    return max(float((w >> 22u) ^ w) * 2.3283064e-10, 1e-7);
}
float gauss() { return sqrt(-2.0 * log(rnd())) * cos(6.2831853 * rnd()); }
const vec3 LUMA = vec3(0.2126, 0.7152, 0.0722);

#if PASS == 0
// light -> electrons -> Bayer raw
layout(rgba16f, binding = 0) readonly uniform image2D src;
layout(r32f, binding = 1) writeonly uniform image2D dst;
uniform mat3 lightMat;
uniform vec3 swb, veil;
uniform float electrons, vign, cross_, readE, rowE, well, gain, top;
uniform vec2 frame;
uniform vec4 flare[8];          // x, y, radius (px of the frame), strength: a lamp's haze over the lens; radius < 0 = a ghost spot
uniform vec3 flareCol;
void run(ivec2 p) {
    vec3 c = imageLoad(src, p + at0).rgb;
    c = lightMat * c + veil;
    for (int i = 0; i < 8; i++) if (flare[i].w > 0.0) {
        float r = length(vec2(p) + views[view].org.xy - flare[i].xy) / abs(flare[i].z);
        c += flareCol * flare[i].w * (flare[i].z > 0.0 ? 1.0 / (1.0 + r * r * 4.0) : smoothstep(1.0, 0.75, r) * (0.6 + 0.4 * r));
    }
    c *= rows[view * rowStep + p.y].rgb;
    vec2 d = (vec2(p) + views[view].org.xy) / frame * 2.0 - 1.0;
    d.y *= frame.y / frame.x;
    c *= 1.0 - vign * dot(d, d) / (1.0 + frame.y * frame.y / frame.x / frame.x);
    float m = c.r + c.g + c.b;
    c = (c * (1.0 - 1.5 * cross_) + m * 0.5 * cross_) * swb;
    float x = (p.y & 1) == 0 ? ((p.x & 1) == 0 ? c.r : c.g) : ((p.x & 1) == 0 ? c.g : c.b);
    float e = max(x * electrons, 0.0);
    float n;
    if (e < 25.0) {
        float L = exp(-e), q = 1.0;
        n = -1.0;
        for (int i = 0; i < 90; i++) { n += 1.0; q *= rnd(); if (q <= L) break; }
    } else n = e + sqrt(e) * gauss();
    n += gauss() * readE;
    uint keep = rs;
    rs = uint(p.y + int(views[view].org.y)) * 19349663u ^ uint(views[view].size.w) * 83492791u;
    rnd();
    n += gauss() * rowE;
    n = min(n, well);
    float ped = top * 0.0625;
    float v = clamp(round(n * gain * (top - ped) + ped), 0.0, top);
    imageStore(dst, p + at0, vec4((v - ped) / (top - ped)));
}
#elif PASS == 1
// demosaic (Malvar), white balance, colour matrix, tone
layout(r32f, binding = 0) readonly uniform image2D src;
layout(rgba16f, binding = 1) writeonly uniform image2D dst;
uniform mat3 ccm;
uniform vec3 wb;
uniform float contrast;
float r(ivec2 p) { return imageLoad(src, mir(p)).r; }
void run(ivec2 p) {
    float c = r(p), n = r(p + ivec2(0, -1)), s = r(p + ivec2(0, 1)), w = r(p + ivec2(-1, 0)), e = r(p + ivec2(1, 0));
    float n2 = r(p + ivec2(0, -2)), s2 = r(p + ivec2(0, 2)), w2 = r(p + ivec2(-2, 0)), e2 = r(p + ivec2(2, 0));
    float dg = r(p + ivec2(-1, -1)) + r(p + ivec2(1, -1)) + r(p + ivec2(-1, 1)) + r(p + ivec2(1, 1));
    float g = (4.0 * c + 2.0 * (n + s + w + e) - (n2 + s2 + w2 + e2)) / 8.0;
    float opp = (6.0 * c + 2.0 * dg - 1.5 * (n2 + s2 + w2 + e2)) / 8.0;
    float h = (5.0 * c + 4.0 * (w + e) - dg - (w2 + e2) + 0.5 * (n2 + s2)) / 8.0;
    float v = (5.0 * c + 4.0 * (n + s) - dg - (n2 + s2) + 0.5 * (w2 + e2)) / 8.0;
    vec3 o;
    if ((p.y & 1) == 0) o = (p.x & 1) == 0 ? vec3(c, g, opp) : vec3(h, c, v);
    else o = (p.x & 1) == 0 ? vec3(v, c, h) : vec3(opp, g, c);
    o = clamp(ccm * min(o * wb, vec3(1.0)), 0.0, 1.0);
    vec3 y = mix(12.92 * o, 1.055 * pow(max(o, vec3(1e-9)), vec3(1.0 / 2.4)) - 0.055, step(0.0031308, o));
    imageStore(dst, p + at0, vec4(mix(y, 3.0 * y * y - 2.0 * y * y * y, contrast), 1));
}
#elif PASS == 2
// noise reduction in space and over time; stores luma and chroma for the next frame
layout(rgba16f, binding = 0) readonly uniform image2D src;
layout(rgba16f, binding = 1) uniform image2D dst;
uniform float sdY, sdC, temporal;
uniform int prevView;
float Y(vec3 c) { return dot(c, LUMA); }
void run(ivec2 p) {
    vec3 c = imageLoad(src, p + at0).rgb;
    float y0 = Y(c), y = 0.0, ws = 0.0, cs = 0.0;
    vec3 ch = vec3(0);
    int R = sdC > 1.4 ? 5 : 3;
    for (int j = -R; j <= R; j++) for (int i = -R; i <= R; i++) {
        vec3 q = imageLoad(src, cl(p + ivec2(i, j))).rgb;
        float l = Y(q), d2 = float(i * i + j * j);
        if (abs(i) <= 2 && abs(j) <= 2) {
            float w = exp(-d2 / 4.5 - (l - y0) * (l - y0) / (2.0 * sdY * sdY));
            y += l * w;
            ws += w;
        }
        float w = exp(-d2 / (2.0 * sdC * sdC));
        ch += (q - l) * w;
        cs += w;
    }
    y /= ws;
    ch /= cs;
    if (prevView >= 0 && temporal > 0.0) {
        ivec2 a = ivec2(views[prevView].org.zw), s = ivec2(views[prevView].size.xy);
        float d = 0.0, n = 0.0;
        for (int j = -2; j <= 2; j++) for (int i = -2; i <= 2; i++) {
            float w = exp(-float(i * i + j * j) / 4.5);
            d += w * abs(Y(imageLoad(src, cl(p + ivec2(i, j))).rgb) - imageLoad(dst, clamp(p + ivec2(i, j), ivec2(0), s - 1) + a).a);
            n += w;
        }
        vec4 l = imageLoad(dst, p + a);
        float k = temporal * clamp(1.5 - d / n / (0.03 + 1.2 * sdY), 0.0, 1.0);
        y = mix(y, l.a, k);
        ch = mix(ch, l.rgb, k);
    }
    imageStore(dst, p + at0, vec4(ch, y));
}
#else
layout(rgba16f, binding = 0) readonly uniform image2D src;
layout(rgba8, binding = 1) writeonly uniform image2D dst;
uniform float sharpen, sharpenPx, sat, black, washOut;
void run(ivec2 p) {
    vec4 c = imageLoad(src, p + at0);
    float b = 0.0, ws = 0.0;
    for (int j = -3; j <= 3; j++) for (int i = -3; i <= 3; i++) {
        float w = exp(-float(i * i + j * j) / (2.0 * sharpenPx * sharpenPx));
        b += w * imageLoad(src, cl(p + ivec2(i, j))).a;
        ws += w;
    }
    float y = c.a + sharpen * clamp(c.a - b / ws, -0.12, 0.12);
    vec3 o = black + (1.0 - black) * (vec3(y) + sat * c.rgb);
    o = mix(o, vec3(0.86) + 0.14 * o, washOut);
    imageStore(dst, p + at0, vec4(clamp(o, 0.0, 1.0), 1));
}
#endif

void main() {
    ivec2 p = ivec2(gl_GlobalInvocationID.xy) + base;
    at0 = ivec2(views[view].org.zw);
    sz = ivec2(views[view].size.xy);
    if (p.x >= sz.x || p.y >= sz.y) return;
    uvec3 v = uvec3(ivec2(p + ivec2(views[view].org.xy)), uint(views[view].size.w)) * 1664525u + 1013904223u;
    v.x += v.y * v.z; v.y += v.z * v.x; v.z += v.x * v.y;
    v ^= v >> 16u;
    v.x += v.y * v.z;
    rs = v.x;
    run(p);
}
