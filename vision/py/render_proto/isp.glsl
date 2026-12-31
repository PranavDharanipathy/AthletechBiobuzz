#version 430
layout(local_size_x = 8, local_size_y = 8) in;
layout(rgba16f, binding = 0) readonly uniform image2D src;
layout(rgba8, binding = 2) writeonly uniform image2D dst;
layout(rgba8, binding = 3) readonly uniform image2D prev;
uniform ivec2 res;
uniform float gain, shot, read, gammaP, shoulder, sat, vign, sharp, nr, ghost;
uniform vec3 wb;
uniform int seed;
uint rs;
float rnd() {
    rs = rs * 747796405u + 2891336453u;
    uint w = ((rs >> ((rs >> 28u) + 4u)) ^ rs) * 277803737u;
    return max(float((w >> 22u) ^ w) * 2.3283064e-10, 1e-7);
}
vec3 gauss3() {
    vec3 a = sqrt(-2.0 * log(vec3(rnd(), rnd(), rnd())));
    return a * cos(6.2831853 * vec3(rnd(), rnd(), rnd()));
}
// linear light -> noisy sensor value -> tone curve, one pixel
vec3 px(ivec2 p) {
    p = clamp(p, ivec2(0), res - 1);
    vec3 c = imageLoad(src, p).rgb * gain * wb;
    vec2 d = (vec2(p) - vec2(res) * 0.5) / float(res.x);
    c *= 1.0 - vign * dot(d, d) * 4.0;
    rs = uint(p.x) * 73856093u ^ uint(p.y) * 19349663u ^ uint(seed) * 83492791u;
    rnd();
    c = max(c + gauss3() * sqrt(max(c, 0.0) * shot * shot + read * read), 0.0);
    c = c * (1.0 + c * shoulder) / (1.0 + c * (shoulder + (1.0 - shoulder) * 0.55));
    c = pow(clamp(c, 0.0, 1.0), vec3(gammaP));
    float y = dot(c, vec3(0.299, 0.587, 0.114));
    return clamp(mix(vec3(y), c, sat), 0.0, 1.0);
}
void main() {
    ivec2 p = ivec2(gl_GlobalInvocationID.xy);
    if (p.x >= res.x || p.y >= res.y) return;
    vec3 c = px(p), m = vec3(0);
    float ws = 0.0;
    for (int y = -2; y <= 2; y++) for (int x = -2; x <= 2; x++) {
        vec3 q = px(p + ivec2(x, y));
        vec3 e = q - c;
        float w = exp(-float(x * x + y * y) * 0.35 - dot(e, e) / (0.003 + 0.05 * nr));
        m += q * w;
        ws += w;
    }
    m /= ws;
    vec3 b = (px(p + ivec2(1, 0)) + px(p - ivec2(1, 0)) + px(p + ivec2(0, 1)) + px(p - ivec2(0, 1))) * 0.25;
    vec3 o = mix(c, m, nr) + sharp * (m - b);
    if (ghost > 0.0) o = mix(o, imageLoad(prev, p).rgb, ghost);
    imageStore(dst, p, vec4(clamp(o, 0.0, 1.0), 1));
}
