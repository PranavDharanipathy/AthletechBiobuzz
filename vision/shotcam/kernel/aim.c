#include <math.h>
#include <stdlib.h>
/* the planar flight of a ball to the tilted CELL opening, in and s. h: up the face from the bottom lip, u: sideways past the aim */
#ifdef _WIN32
#define API __declspec(dllexport)
#else
#define API
#endif
#ifndef AIM_STAMP
#define AIM_STAMP ""
#endif
API const char *aim_stamp(void) { return AIM_STAMP; } /* kernel/README.md */
#define G 386.09
#define STEPS 150
#define L 8 /* flights side by side, so the compiler can use the wide registers */
#define EACH for (int i = 0; i < L; i++)
static const double DT = 0.02, C30 = 0.86602540378443865, S30 = 0.5, AIMH = 7.61, AIMZ = 53.5 + 7.61 * 0.86602540378443865;
static const double PU[5] = {-10, 10, 10, 0, -10}, PH[5] = {0, 0, 7.61, 14, 7.61};

typedef struct { double r, z, vx, vz; } At;
typedef struct { double k[L], cd[L], cds[L], cl0[L], spin[L], v0[L]; } Air;
typedef struct { double r[L], z[L], vx[L], vz[L]; } Many;

static inline void acc(const double *restrict vx, const double *restrict vz, double decay, const Air *restrict p, double *restrict ax, double *restrict az) {
    EACH {
        double v = sqrt(vx[i] * vx[i] + vz[i] * vz[i]) + 1e-9;
        double cd = p->cd[i] * (1 + p->cds[i] * (v / p->v0[i] - 1)), cl = p->cl0[i] + p->spin[i] * p->v0[i] / v * decay;
        double kd = p->k[i] * cd * v, kl = p->k[i] * cl * v;
        ax[i] = -kd * vx[i] - kl * vz[i];
        az[i] = -G - kd * vz[i] + kl * vx[i];
    }
}

static void step(const Many *restrict s, int k, const Air *restrict p, Many *restrict o) {
    static double decay[2 * STEPS + 1];
    if (decay[0] == 0) for (int j = 2 * STEPS; j >= 0; j--) decay[j] = exp(-j * DT / 6);
    double a1[L], b1[L], a2[L], b2[L], a3[L], b3[L], a4[L], b4[L], x2[L], z2[L], x3[L], z3[L], x4[L], z4[L], h = DT;
    acc(s->vx, s->vz, decay[2 * k], p, a1, b1);
    EACH x2[i] = s->vx[i] + .5 * h * a1[i], z2[i] = s->vz[i] + .5 * h * b1[i];
    acc(x2, z2, decay[2 * k + 1], p, a2, b2);
    EACH x3[i] = s->vx[i] + .5 * h * a2[i], z3[i] = s->vz[i] + .5 * h * b2[i];
    acc(x3, z3, decay[2 * k + 1], p, a3, b3);
    EACH x4[i] = s->vx[i] + h * a3[i], z4[i] = s->vz[i] + h * b3[i];
    acc(x4, z4, decay[2 * k + 2], p, a4, b4);
    EACH {
        o->r[i] = s->r[i] + h / 6 * (s->vx[i] + 2 * x2[i] + 2 * x3[i] + x4[i]), o->z[i] = s->z[i] + h / 6 * (s->vz[i] + 2 * z2[i] + 2 * z3[i] + z4[i]);
        o->vx[i] = s->vx[i] + h / 6 * (a1[i] + 2 * a2[i] + 2 * a3[i] + a4[i]), o->vz[i] = s->vz[i] + h / 6 * (b1[i] + 2 * b2[i] + 2 * b3[i] + b4[i]);
    }
}

static inline At one(const Many *s, int i) {
    At a = {s->r[i], s->z[i], s->vx[i], s->vz[i]};
    return a;
}

/* o: h, u, into, along, t, ok */
static inline void meet(At a, At b, double before, double after, int hit, double t, double d, double cp, double sp, double *o) {
    double f = hit ? before / (before - after) : 1;
    double r = a.r + f * (b.r - a.r), z = a.z + f * (b.z - a.z);
    double vx = a.vx + f * (b.vx - a.vx), vz = a.vz + f * (b.vz - a.vz);
    double Y = (d - r) * cp, vy = -vx * cp;
    o[0] = AIMH - Y * S30 + (z - AIMZ) * C30;
    o[1] = (r - d) * sp;
    o[2] = -(vy * C30 + vz * S30);
    o[3] = -vy * S30 + vz * C30;
    o[4] = t + f * DT;
    o[5] = hit;
}

/* in n x 11: v, theta(rad), z exit, K(1/in), Cd, its slope, CL, CL of spin, S0, distance, phi(rad) */
API void cross_plane(int n, const double *in, double *out) {
    for (int at = 0; at < n; at += L) {
        Air a;
        Many s, b;
        double d[L], cp[L], sp[L], before[L], after[L];
        int left = L, done[L];
        EACH {
            const double *p = in + 11LL * (at + i < n ? at + i : n - 1);
            a.k[i] = p[3], a.cd[i] = p[4], a.cds[i] = p[5], a.cl0[i] = p[6], a.spin[i] = p[7] * p[8], a.v0[i] = p[0];
            s.r[i] = 0, s.z[i] = p[2], s.vx[i] = p[0] * cos(p[1]), s.vz[i] = p[0] * sin(p[1]);
            d[i] = p[9], cp[i] = cos(p[10]), sp[i] = sin(p[10]), before[i] = d[i] * cp[i] * C30 + (s.z[i] - AIMZ) * S30;
            done[i] = at + i >= n;
            left -= done[i];
        }
        for (int k = 0; k < STEPS && left; k++) {
            step(&s, k, &a, &b);
            EACH after[i] = (d[i] - b.r[i]) * cp[i] * C30 + (b.z[i] - AIMZ) * S30;
            EACH {
                int hit = before[i] > 0 && after[i] <= 0;
                if (done[i] || (!hit && k < STEPS - 1)) continue;
                meet(one(&s, i), one(&b, i), before[i], after[i], hit, k * DT, d[i], cp[i], sp[i], out + 6LL * (at + i));
                done[i] = 1;
                left--;
            }
            EACH before[i] = after[i];
            s = b;
        }
    }
}

#define CELLS 6000
static double EX[5], EY[5], PHI[CELLS + 2];

/* the normal distribution from a table over +-6: 1e-7, and erfc is what took the time */
static inline double phi(double x) {
    if (x <= -6) return 0;
    if (x >= 6) return 1;
    double t = (x + 6) * (CELLS / 12.);
    int i = (int) t;
    return PHI[i] + (t - i) * (PHI[i + 1] - PHI[i]);
}

static void edges(void) {
    for (int k = 0; k < 5; k++) {
        int b = (k + 1) % 5;
        double x = PU[b] - PU[k], y = PH[b] - PH[k], l = sqrt(x * x + y * y);
        EX[k] = x / l, EY[k] = y / l;
    }
    if (PHI[CELLS] == 0) for (int k = 0; k <= CELLS + 1; k++) PHI[k] = .5 * erfc((6 - k * (12. / CELLS)) * 0.70710678118654752);
}

static inline double margin(const double *o) {
    double m = 1e9;
    for (int k = 0; k < 5; k++) {
        double e = (o[0] - PH[k]) * EX[k] - (o[1] - PU[k]) * EY[k];
        if (k == 0 && o[3] > 0) e *= o[2] / sqrt(o[2] * o[2] + o[3] * o[3]);
        if (e < m) m = e;
    }
    return m;
}

/* P(through the opening) for na robots, nd distances, nw speeds, mean over 3 angles x 3 distances.
   par na x 7: theta(rad), Cd, CL, ln gain, gain slope, theta's slope (rad per ln wheel speed), gain curve. gp na x nd: rest of ln speed. lw: ln wheel speed. xa(rad), xd(in): the 3 offsets, wt their weights. wide(rad): sideways spread.
   one flight serves every distance; between flights the crossing is interpolated in ln speed */
API int in_grid(int na, const double *par, const double *gp, int nd, const double *ds, const double *side, int nw, const double *lw, double lsurf, double lw0, double K, double zexit,
                const double *xa, const double *xd, const double *wt, double m0, double ms, double wide, double *out) {
    enum { N = 40 };
    const double GAP = .04, high = 14 + 8 * ms;
    int np = 3 * nd;
    double *node = malloc(sizeof(double) * N * np * 6), *before = malloc(sizeof(double) * np * (L + 3));
    char *done = malloc(np * L);
    if (!node || !before || !done) return 1;
    double *cp = before + np * L, *sp = cp + np, *off = sp + np;
    edges();
    for (int q = 0; q < np; q++) cp[q] = cos(side[q / 3]), sp[q] = sin(side[q / 3]), off[q] = (ds[q / 3] + xd[q % 3]) * cp[q] * C30;
    for (int a = 0; a < na; a++) {
        const double *p = par + 7 * a, *gd = gp + (long long) nd * a;
        double g0 = 1e9, g1 = -1e9;
        for (int j = 0; j < nd; j++) g0 = fmin(g0, gd[j]), g1 = fmax(g1, gd[j]);
        double lo = 1e9, hi = -1e9;
        for (int i = 0; i < nw; i++) {
            double x = lw[i] - lw0, lv = lsurf + p[3] + lw[i] + p[4] * x + p[6] * x * x;
            lo = fmin(lo, lv), hi = fmax(hi, lv);
        }
        lo += g0 - GAP, hi += g1 + 2 * GAP;
        int nn = (int) ceil((hi - lo) / GAP) + 1;
        nn = nn > N ? N : nn < 4 ? 4 : nn;
        double gap = (hi - lo) / (nn - 1);
        for (long long q = 0; q < (long long) nd * nw; q++) out[(long long) a * nd * nw + q] = 0;
        for (int b = 0; b < 3; b++) {
            for (int at = 0; at < nn; at += L) {
                Air air;
                Many s, n;
                int left = 0;
                EACH {
                    double lv = lo + (at + i) * gap, v = exp(lv), x = 0;
                    for (int k = 0; k < 4; k++) x = fmax(lw[0] - lw0, fmin(lw[nw - 1] - lw0, (lv - lsurf - p[3] - lw0 - p[6] * x * x) / (1 + p[4]))); /* the wheel speed that gives v */
                    double th = p[0] + xa[b] + p[5] * x;
                    air.k[i] = K, air.cd[i] = p[1], air.cds[i] = 0, air.cl0[i] = p[2], air.spin[i] = 0, air.v0[i] = v;
                    s.r[i] = 0, s.z[i] = zexit, s.vx[i] = v * cos(th), s.vz[i] = v * sin(th);
                    left += at + i < nn ? np : 0;
                }
                for (int q = 0; q < np; q++) EACH done[q * L + i] = at + i >= nn, before[q * L + i] = off[q] + (zexit - AIMZ) * S30;
                for (int k = 0; k < STEPS && left; k++) {
                    double r[L], z[L];
                    step(&s, k, &air, &n);
                    EACH r[i] = n.r[i] * C30, z[i] = (n.z[i] - AIMZ) * S30;
                    for (int q = 0; q < np; q++) {
                        double *was = before + q * L, now[L];
                        char *dn = done + q * L;
                        int any = k == STEPS - 1;
                        EACH now[i] = off[q] - r[i] * cp[q] + z[i];
                        EACH any |= (was[i] > 0) & (now[i] <= 0);
                        if (any) EACH {
                            int hit = was[i] > 0 && now[i] <= 0;
                            if (dn[i] || (!hit && k < STEPS - 1)) continue;
                            meet(one(&s, i), one(&n, i), was[i], now[i], hit, k * DT, ds[q / 3] + xd[q % 3], cp[q], sp[q], node + 6LL * (q * N + at + i));
                            dn[i] = 1;
                            left--;
                        }
                        EACH was[i] = now[i];
                    }
                    s = n;
                }
            }
            for (int q = 0; q < np; q++) {
                int j = q / 3, e = q % 3;
                const double *row = node + 6LL * q * N;
                double w9 = wt[b] * wt[e], *o1 = out + ((long long) a * nd + j) * nw;
                for (int i = 0; i < nw; i++) {
                    double lv = lsurf + p[3] + lw[i] + p[4] * (lw[i] - lw0) + p[6] * (lw[i] - lw0) * (lw[i] - lw0) + gd[j], x = (lv - lo) / gap, o[6];
                    int c = (int) x;
                    c = c < 1 ? 1 : c > nn - 3 ? nn - 3 : c;
                    const double *n0 = row + 6 * (c - 1), *n1 = n0 + 6, *n2 = n1 + 6, *n3 = n2 + 6;
                    if (n0[5] == 0 && n1[5] == 0 && n2[5] == 0 && n3[5] == 0) continue;
                    if (fmax(fmax(n0[0], n1[0]), fmax(n2[0], n3[0])) < -14 || fmin(fmin(n0[0], n1[0]), fmin(n2[0], n3[0])) > high) continue;
                    double f = x - c;
                    if (n0[5] * n1[5] * n2[5] * n3[5] == 0 || fabs(n1[4] - n0[4]) > .08 || fabs(n2[4] - n1[4]) > .08 || fabs(n3[4] - n2[4]) > .08) {
                        double in[11] = {exp(lv), p[0] + xa[b] + p[5] * (lw[i] - lw0), zexit, K, p[1], 0, p[2], 0, 0, ds[j] + xd[e], side[j]};
                        cross_plane(1, in, o);
                    } else {
                        double c0 = -f * (f - 1) * (f - 2) / 6, c1 = (f + 1) * (f - 1) * (f - 2) / 2, c2 = -(f + 1) * f * (f - 2) / 2, c3 = (f + 1) * f * (f - 1) / 6;
                        o[0] = c0 * n0[0] + c1 * n1[0] + c2 * n2[0] + c3 * n3[0];
                        if (o[0] < -14 || o[0] > high) continue; /* a ball that rises steeply meets the lip on the slant: far below can still go in */
                        for (int m = 1; m < 4; m++) o[m] = c0 * n0[m] + c1 * n1[m] + c2 * n2[m] + c3 * n3[m];
                        o[5] = 1;
                    }
                    if (!o[5]) continue;
                    double by = wide * ds[j];
                    o[1] += by;
                    double in = phi((margin(o) - m0) / ms);
                    if (by > 0) {
                        o[1] -= 2 * by;
                        in = .5 * (in + phi((margin(o) - m0) / ms));
                    }
                    o1[i] += w9 * in;
                }
            }
        }
    }
    free(node), free(before), free(done);
    return 0;
}
