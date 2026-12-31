#include <math.h>
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#define API __declspec(dllexport)
#else
#define API
#endif
#ifndef RIM_STAMP
#define RIM_STAMP ""
#endif
API const char *rim_stamp(void) { return RIM_STAMP; }   /* kernel/README.md */
API int rim_abi(void) { return 9; }   /* +1 with every change of an argument list, here and in hive.py */
/* the HIVE's painted ribs in the picture. Points are px with the picture's edge at 0, so pixel i's middle is i + .5.
   pose[16]: R (row major), t, ln f, k1, tilt red - rest, tilt blue - rest (rad) */
enum { NP = 10, MAXM = 900, MAXC = 420 };
/* how far below neutral still counts: a blue rib in warm light is only less yellow than what is behind it */
static const float LOW = -.25f;
typedef struct { double R[9], t[3], lf, k1, d[2]; } Pose;
typedef struct { const unsigned char *im; int w, h; float g[3]; } Pic;   /* BGR, gains */

static void turn(const Pose *p, const double *X, int c, double py, double pz, double *Q) {
    double a = p->d[c], s = sin(a), k = cos(a), y = X[1] - py, z = X[2] - pz;
    Q[0] = X[0]; Q[1] = py + y * k - z * s; Q[2] = pz + y * s + z * k;
}

static int proj(const Pose *p, double f, double cx, double cy, const double *X, double *uv, double *Y) {
    for (int i = 0; i < 3; i++) Y[i] = p->R[3 * i] * X[0] + p->R[3 * i + 1] * X[1] + p->R[3 * i + 2] * X[2] + p->t[i];
    if (Y[2] < 5) return 0;
    double z = 1 / Y[2], a = Y[0] * z, b = Y[1] * z, d = 1 + p->k1 * (a * a + b * b);
    uv[0] = f * a * d + cx;
    uv[1] = f * b * d + cy;
    return 1;
}

static inline float chroma(const Pic *P, double x, double y, int col) {
    x -= .5; y -= .5;
    if (!(x >= 0 && y >= 0 && x < P->w - 1 && y < P->h - 1)) return LOW;
    int xi = (int) x, yi = (int) y;
    float fx = (float) (x - xi), fy = (float) (y - yi), c[3];
    const unsigned char *q = P->im + 3 * ((size_t) yi * P->w + xi), *r = q + 3 * (size_t) P->w;
    float a = (1 - fx) * (1 - fy), b = fx * (1 - fy), d = (1 - fx) * fy, e = fx * fy;
    for (int k = 0; k < 3; k++) c[k] = (a * q[k] + b * q[k + 3] + d * r[k] + e * r[k + 3]) * P->g[k];
    float m = fmaxf(c[0], fmaxf(c[1], c[2])) + 25, s = col ? c[0] - fmaxf(c[1], c[2]) : c[2] - fmaxf(c[0], c[1]);
    s /= m;
    return s > LOW ? s : LOW;
}

static void expm(const double *w, double *R) {
    double th = sqrt(w[0] * w[0] + w[1] * w[1] + w[2] * w[2]) + 1e-15, a = sin(th) / th, b = (1 - cos(th)) / (th * th);
    double K[9] = {0, -w[2], w[1], w[2], 0, -w[0], -w[1], w[0], 0};
    for (int i = 0; i < 3; i++) for (int j = 0; j < 3; j++) {
        double k2 = 0;
        for (int k = 0; k < 3; k++) k2 += K[3 * i + k] * K[3 * k + j];
        R[3 * i + j] = (i == j) + a * K[3 * i + j] + b * k2;
    }
}

static int solve(const double *H, const double *g, double *x) {
    double L[NP * NP] = {0};
    for (int a = 0; a < NP; a++) for (int b = 0; b <= a; b++) {
        double s = H[NP * b + a] * (a == b ? 1.0001 : 1);
        for (int k = 0; k < b; k++) s -= L[NP * a + k] * L[NP * b + k];
        L[NP * a + b] = a == b ? sqrt(s > 1e-12 ? s : 1e-12) : s / L[(NP + 1) * b];
    }
    for (int a = 0; a < NP; a++) { double s = -g[a]; for (int k = 0; k < a; k++) s -= L[NP * a + k] * x[k]; x[a] = s / L[(NP + 1) * a]; }
    double S = 0;
    for (int a = NP - 1; a >= 0; a--) { double s = x[a]; for (int k = a + 1; k < NP; k++) s -= L[NP * k + a] * x[k]; x[a] = s / L[(NP + 1) * a]; S += fabs(x[a]); }
    return S < 1e6;
}

/* where each sample's coloured band lies: middle, normal, half width; lohi = the box corners that bound it */
static void bands(const Pose *p, int w, int h, int n, const double *X, const double *D, const int *col, double py, double pz, double *c, int *lohi) {
    double f = exp(p->lf), cx = w / 2., cy = h / 2.;
    for (int i = 0; i < n; i++) {
        double uv[4][2], Q[3], Y[3], A[3] = {0}, a2[2], b2[2], *q = c + 5 * i;
        int ok = 1;
        for (int k = 0; k < 4; k++) {
            turn(p, X + 12 * i + 3 * k, col[i], py, pz, Q);
            ok &= proj(p, f, cx, cy, Q, uv[k], Y);
            for (int j = 0; j < 3; j++) A[j] += X[12 * i + 3 * k + j] / 4;
        }
        double B[3] = {A[0] + .02 * D[3 * i], A[1] + .02 * D[3 * i + 1], A[2] + .02 * D[3 * i + 2]};
        turn(p, A, col[i], py, pz, Q);
        ok &= proj(p, f, cx, cy, Q, a2, Y);
        turn(p, B, col[i], py, pz, Q);
        ok &= proj(p, f, cx, cy, Q, b2, Y);
        if (!ok) { q[0] = q[1] = -1e6; q[2] = 1; q[3] = 0; q[4] = 1; lohi[2 * i] = lohi[2 * i + 1] = 0; continue; }
        double dx = b2[0] - a2[0], dy = b2[1] - a2[1], L = sqrt(dx * dx + dy * dy) + 1e-9, nx = -dy / L, ny = dx / L, lo = 1e9, hi = -1e9;
        for (int k = 0; k < 4; k++) {
            double o = (uv[k][0] - a2[0]) * nx + (uv[k][1] - a2[1]) * ny;
            if (o < lo) { lo = o; lohi[2 * i] = k; }
            if (o > hi) { hi = o; lohi[2 * i + 1] = k; }
        }
        q[0] = a2[0] + nx * (lo + hi) / 2; q[1] = a2[1] + ny * (lo + hi) / 2; q[2] = nx; q[3] = ny; q[4] = (hi - lo) / 2;
    }
}

/* another rib of the same colour so close beside or behind that nobody could tell the two bands apart: such samples are neither used nor asked for */
static void crowded(int n, const int *col, const int *rib, const double *c, char *no) {
    memset(no, 0, n);
    for (int i = 0; i < n; i++) for (int j = 0; j < i; j++) {
        if (col[i] != col[j] || rib[i] == rib[j]) continue;
        const double *a = c + 5 * i, *b = c + 5 * j;
        double dx = a[0] - b[0], dy = a[1] - b[1], ha = a[4] > 1 ? a[4] : 1, hb = b[4] > 1 ? b[4] : 1, m = ha + hb + 2;
        if (dx * dx + dy * dy > 6 * m * m || fabs(a[2] * b[2] + a[3] * b[3]) < .85) continue;
        if (fabs(dx * b[2] + dy * b[3]) < m) no[i] = 1;
        if (fabs(dx * a[2] + dy * a[3]) < m) no[j] = 1;
    }
}

/* the painted band nearest to the forecast: offset along the normal, how clear (0 = none) */
static double look(const Pic *P, const double *q, int col, double R, double *off) {
    double hh = q[4] > 1 ? q[4] : 1, fl = hh > 2 ? hh : 2, ext = R + hh + fl + 1, cs[MAXM + 1];
    int m = (int) (4 * ext) + 1;
    if (m > MAXM) m = MAXM;
    cs[0] = 0;
    for (int k = 0; k < m; k++) {
        double t = -ext + .5 * k, x = q[0] + q[2] * t, y = q[1] + q[3] * t;
        cs[k + 1] = cs[k] + (chroma(P, x - .8 * q[3], y + .8 * q[2], col) + chroma(P, x + .8 * q[3], y - .8 * q[2], col)) / 2;
    }
    double noise = 0, clear = .025;      /* a washed-out rib is faint but clean, a dark room is not */
    for (int k = 4; k < m - 4; k++) noise += fabs((cs[k + 1] - cs[k]) - .5 * (cs[k - 3] - cs[k - 4] + cs[k + 5] - cs[k + 4]));
    noise *= 2. / (m - 8);
    if (noise > clear) clear = noise;
    double sc[MAXC], best = -1e9;
    int nc = (int) (4 * R) + 1, bk = -1;
    if (nc > MAXC) nc = MAXC;
    for (int k = 0; k < nc; k++) {
        double C = -R + .5 * k, e[4] = {C - hh - fl, C - hh, C + hh, C + hh + fl}, v[4];
        for (int j = 0; j < 4; j++) {
            double s = (e[j] + ext) * 2 + .5;
            s = s < 0 ? 0 : s > m - 1e-3 ? m - 1e-3 : s;
            int i = (int) s;
            v[j] = cs[i] + (s - i) * (cs[i + 1] - cs[i]);
        }
        double in = (v[2] - v[1]) / (4 * hh), l = (v[1] - v[0]) / (2 * fl), r = (v[3] - v[2]) / (2 * fl);
        sc[k] = in - .5 * (l > r ? l : r) - .25 * (l + r) - .02 * fabs(C) / R;
        if (sc[k] > best) { best = sc[k]; bk = k; }
    }
    if (bk <= 0 || bk >= nc - 1 || best < clear) return 0;
    double a = sc[bk - 1], b = sc[bk], d = sc[bk + 1], den = a - 2 * b + d;
    *off = -R + .5 * (bk + (den < -1e-9 ? .5 * (a - d) / den : 0));
    return best;
}

/* pins[np*9]: field points known in the picture (clicks, legs): x, y, z at rest tilt, px u, v, weight, colour (-1 = does not tip), normal nx, ny (0, 0 = both ways). use[n]: 0 = sample left out. prior[8]: ln f, its sd, k1, its sd, sd of the tilts (rad), weight of the priors, pivot y, z.
   radii[nr]: the search widths, one round each; the last look is 5 px wide. rec[nim*n*3]: the last look's offset (NaN = not looked at), clearness (-1 = crowded), half width of the band
   Hout: the normal matrix of the last look, ribs alone. out: rms of the good, good, seen, looked at */
/* all three: 0 = done, 1 = the fit ran away, 2 = no memory */
API int rim_refine(int nim, const unsigned char **ims, const double *gains, int w, int h, int n, const double *X, const double *D, const int *col, const int *rib, const double *use, int np, const double *pins, double *pose, int nr, const double *radii,
                   const double *prior, double *rec, double *Hout, double *out) {
    Pose p;
    memcpy(&p, pose, sizeof p);
    int M = n * nim;
    double *mem = malloc((5 * n + 2 * M) * sizeof(double)), *c = mem, *off = mem + 5 * n, *wt = off + M;
    int *lohi = malloc(2 * n * sizeof(int));
    char *no = malloc(n);
    if (!mem || !lohi || !no) { free(mem); free(lohi); free(no); return 2; }
    double lf0 = prior[0], pf = prior[5] / (prior[1] * prior[1]), k0 = prior[2], pk = prior[5] / (prior[3] * prior[3]), pt = prior[5] / (prior[4] * prior[4]), py = prior[6], pz = prior[7];
    for (int it = 0; it <= nr; it++) {
        double R = it < nr ? radii[it] : 5, f, ss = 0;
        int seen = 0, good = 0, asked = 0;
        bands(&p, w, h, n, X, D, col, py, pz, c, lohi);
        crowded(n, col, rib, c, no);
        for (int g = 0; g < nim; g++) {
            Pic P = {ims[g], w, h, {gains[3 * g], gains[3 * g + 1], gains[3 * g + 2]}};
            for (int i = 0; i < n; i++) {
                int id = g * n + i;
                double *q = c + 5 * i;
                wt[id] = 0; off[id] = 0;
                if (it == nr) { rec[3 * id] = NAN; rec[3 * id + 1] = 0; rec[3 * id + 2] = q[4]; }
                if (use[i] <= 0 || !(q[0] >= 5 && q[1] >= 5 && q[0] <= w - 5 && q[1] <= h - 5)) continue;
                if (no[i]) { if (it == nr) rec[3 * id + 1] = -1; continue; }
                asked++;
                double b = look(&P, q, col[i], R, off + id);
                if (it == nr) { rec[3 * id] = b > 0 ? off[id] : 99; rec[3 * id + 1] = b; }
                if (b <= 0) continue;
                b /= .25;
                wt[id] = use[i] * (b > 1 ? 1 : b < .1 ? .1 : b);
                seen++;
                if (fabs(off[id]) < 2) { good++; ss += off[id] * off[id]; }
            }
        }
        if (it == nr) { out[0] = sqrt(ss / (good + 1e-9)); out[1] = good; out[2] = seen; out[3] = asked; }
        double fs = R / 5 > 1 ? R / 5 : 1;
        for (int gn = 0; gn < (it == nr ? 1 : 6); gn++) {
            double H[NP * NP] = {0}, gr[NP] = {0}, x[NP];
            f = exp(p.lf);
            for (int i = 0; i < n; i++) {
                double *q = c + 5 * i, J[NP] = {0}, e0 = 0, sw = 0, sg = 0;
                int any = 0;
                for (int g = 0; g < nim; g++) any |= wt[g * n + i] > 0;
                if (!any) continue;
                for (int k = 0; k < 2; k++) {
                    double Y[3], uv[2], Q[3];
                    turn(&p, X + 12 * i + 3 * lohi[2 * i + k], col[i], py, pz, Q);
                    if (!proj(&p, f, w / 2., h / 2., Q, uv, Y)) continue;
                    e0 += .5 * ((uv[0] - q[0]) * q[2] + (uv[1] - q[1]) * q[3]);
                    double z = 1 / Y[2], a = Y[0] * z, b = Y[1] * z, r2 = a * a + b * b, d = 1 + p.k1 * r2;
                    double ga = f * (q[2] * (d + 2 * p.k1 * a * a) + q[3] * 2 * p.k1 * a * b), gb = f * (q[3] * (d + 2 * p.k1 * b * b) + q[2] * 2 * p.k1 * a * b);
                    double G[3] = {ga * z, gb * z, -(ga * a + gb * b) * z}, U[3] = {Y[0] - p.t[0], Y[1] - p.t[1], Y[2] - p.t[2]};
                    J[0] += .5 * (U[1] * G[2] - U[2] * G[1]);
                    J[1] += .5 * (U[2] * G[0] - U[0] * G[2]);
                    J[2] += .5 * (U[0] * G[1] - U[1] * G[0]);
                    for (int j = 0; j < 3; j++) J[3 + j] += .5 * G[j];
                    J[6] += .5 * f * d * (a * q[2] + b * q[3]);
                    J[7] += .5 * f * r2 * (a * q[2] + b * q[3]);
                    double ty = -(Q[2] - pz), tz = Q[1] - py;
                    for (int j = 0; j < 3; j++) J[8 + col[i]] += .5 * G[j] * (p.R[3 * j + 1] * ty + p.R[3 * j + 2] * tz);
                }
                for (int g = 0; g < nim; g++) if (wt[g * n + i] > 0) {
                    double e = e0 - off[g * n + i], u = e * sqrt(wt[g * n + i]) / fs, ww = wt[g * n + i] / (1 + u * u);
                    sw += ww; sg += ww * e;
                }
                for (int a = 0; a < NP; a++) { gr[a] += J[a] * sg; for (int b = a; b < NP; b++) H[NP * a + b] += sw * J[a] * J[b]; }
            }
            if (it == nr) { for (int a = 0; a < NP; a++) for (int b = a; b < NP; b++) Hout[NP * a + b] = Hout[NP * b + a] = H[NP * a + b]; break; }
            for (int i = 0; i < np; i++) {
                const double *q = pins + 9 * i;
                double Y[3], uv[2], Q[3];
                int c = (int) q[6];
                if (c >= 0) turn(&p, q, c, py, pz, Q);
                else memcpy(Q, q, sizeof Q);
                if (!proj(&p, f, w / 2., h / 2., Q, uv, Y)) continue;
                double z = 1 / Y[2], a = Y[0] * z, b = Y[1] * z, r2 = a * a + b * b, d = 1 + p.k1 * r2, U[3] = {Y[0] - p.t[0], Y[1] - p.t[1], Y[2] - p.t[2]}, ty = -(Q[2] - pz), tz = Q[1] - py;
                int line = q[7] != 0 || q[8] != 0;
                for (int k = 0; k < 2 - line; k++) {
                    double nx = line ? q[7] : k == 0, ny = line ? q[8] : k, J[NP] = {0}, e = (uv[0] - q[3]) * nx + (uv[1] - q[4]) * ny;
                    double ga = f * (nx * (d + 2 * p.k1 * a * a) + ny * 2 * p.k1 * a * b), gb = f * (ny * (d + 2 * p.k1 * b * b) + nx * 2 * p.k1 * a * b);
                    double G[3] = {ga * z, gb * z, -(ga * a + gb * b) * z};
                    J[0] = U[1] * G[2] - U[2] * G[1]; J[1] = U[2] * G[0] - U[0] * G[2]; J[2] = U[0] * G[1] - U[1] * G[0];
                    J[3] = G[0]; J[4] = G[1]; J[5] = G[2];
                    J[6] = f * d * (a * nx + b * ny); J[7] = f * r2 * (a * nx + b * ny);
                    if (c >= 0) for (int j = 0; j < 3; j++) J[8 + c] += G[j] * (p.R[3 * j + 1] * ty + p.R[3 * j + 2] * tz);
                    for (int i2 = 0; i2 < NP; i2++) { gr[i2] += q[5] * J[i2] * e; for (int j = i2; j < NP; j++) H[NP * i2 + j] += q[5] * J[i2] * J[j]; }
                }
            }
            H[66] += pf; gr[6] += pf * (p.lf - lf0);
            H[77] += pk; gr[7] += pk * (p.k1 - k0);
            for (int j = 0; j < 2; j++) { H[88 + 11 * j] += pt; gr[8 + j] += pt * p.d[j]; }
            if (!solve(H, gr, x)) break;
            double E[9], Rn[9], s = 0;
            expm(x, E);
            for (int i = 0; i < 3; i++) for (int j = 0; j < 3; j++) Rn[3 * i + j] = E[3 * i] * p.R[j] + E[3 * i + 1] * p.R[3 + j] + E[3 * i + 2] * p.R[6 + j];
            memcpy(p.R, Rn, sizeof Rn);
            for (int j = 0; j < 3; j++) p.t[j] += x[3 + j];
            p.lf += x[6]; p.k1 += x[7]; p.d[0] += x[8]; p.d[1] += x[9];
            for (int a = 0; a < NP; a++) s += fabs(x[a]);
            if (s < 1e-5) break;
        }
        if (!(fabs(p.lf) < 12) || !(fabs(p.t[2]) < 1e5)) { free(mem); free(lohi); free(no); return 1; }
    }
    memcpy(pose, &p, sizeof p);
    free(mem); free(lohi); free(no);
    return 0;
}

/* one look with a fixed pose, one picture: rec[n*3] as above, geo[n*5] = band middle x, y, normal x, y, half width */
API int rim_look(const unsigned char *im, const double *gains, int w, int h, int n, const double *X, const double *D, const int *col, const int *rib, const double *pose, double py, double pz, double R, double *rec, double *geo) {
    Pose p;
    Pic P = {im, w, h, {gains[0], gains[1], gains[2]}};
    int *lohi = malloc(2 * n * sizeof(int));
    char *no = malloc(n);
    if (!lohi || !no) { free(lohi); free(no); return 2; }
    memcpy(&p, pose, sizeof p);
    bands(&p, w, h, n, X, D, col, py, pz, geo, lohi);
    crowded(n, col, rib, geo, no);
    for (int i = 0; i < n; i++) {
        double *q = geo + 5 * i;
        rec[3 * i] = NAN; rec[3 * i + 1] = 0; rec[3 * i + 2] = q[4];
        if (!(q[0] >= 5 && q[1] >= 5 && q[0] <= w - 5 && q[1] <= h - 5)) continue;
        if (no[i]) { rec[3 * i + 1] = -1; continue; }
        rec[3 * i] = 99;
        rec[3 * i + 1] = look(&P, q, col[i], R, rec + 3 * i);
    }
    free(lohi); free(no);
    return 0;
}

/* slides nT templates of nP points (px round their middle, map number) over the maps [.., h, w] of 0-100. near: only +-3 px round these places. out[nT*3]: score, x, y */
API int rim_search(const unsigned char *maps, int w, int h, int nT, int nP, const short *pts, const unsigned char *ch, const float *near, double tau, float *out) {
    unsigned short *acc = malloc(w * h * sizeof(short));
    if (!acc) return 2;
    for (int k = 0; k < nT; k++) {
        const short *p = pts + 2 * (size_t) nP * k;
        const unsigned char *c = ch + (size_t) nP * k;
        double best = -1;
        int bx = 0, by = 0, x0 = 0, x1 = w, y0 = 0, y1 = h;
        if (near) {
            x0 = (int) near[2 * k] - 3; x1 = x0 + 7; y0 = (int) near[2 * k + 1] - 3; y1 = y0 + 7;
            if (x0 < 0) x0 = 0;
            if (y0 < 0) y0 = 0;
            if (x1 > w) x1 = w;
            if (y1 > h) y1 = h;
        }
        for (int y = y0; y < y1; y++) memset(acc + y * w + x0, 0, (x1 > x0 ? x1 - x0 : 0) * sizeof(short));
        for (int i = 0; i < nP; i++) {
            const unsigned char *m = maps + (size_t) c[i] * w * h;
            int dx = p[2 * i], dy = p[2 * i + 1], a = x0 > -dx ? x0 : -dx, b = x1 < w - dx ? x1 : w - dx, ya = y0 > -dy ? y0 : -dy, yb = y1 < h - dy ? y1 : h - dy;
            for (int y = ya; y < yb; y++) {
                unsigned short *restrict d = acc + y * w;
                const unsigned char *restrict s = m + (y + dy) * w + dx;
                for (int x = a; x < b; x++) d[x] += s[x];
            }
        }
        for (int y = y0; y < y1; y++) for (int x = x0; x < x1; x++) if (acc[y * w + x] > best) { best = acc[y * w + x]; bx = x; by = y; }
        out[3 * k] = (float) (best / nP - tau); out[3 * k + 1] = (float) bx; out[3 * k + 2] = (float) by;
    }
    free(acc);
    return 0;
}
