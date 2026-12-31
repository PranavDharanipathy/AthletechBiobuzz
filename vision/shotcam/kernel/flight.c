#include <math.h>
#include <string.h>
#ifdef _WIN32
#define API __declspec(dllexport)
#else
#define API
#endif
#ifndef FLIGHT_STAMP
#define FLIGHT_STAMP ""
#endif
#define G 386.09
#define DT 0.025
#define MAXS 64
#define BR 1.4
#define NP 9

/* ball b[9]: x y z v elev az cd cl t0 (in, in/s, rad, s). params p[9]: ln v, elev, az, t0, ln cd, cl, ex, ey, ez, all as changes of b
   cam[15]: R, t, f, k1, row_s. plane[6]: point on the opening, normal into the CELL */
API const char *flight_stamp(void) { return FLIGHT_STAMP; }

static double K1 = 0;

typedef struct { int n; double P[MAXS + 1][3], V[MAXS + 1][3]; } Fly;

API void set_air(double k) { K1 = k; }

static void acc(const double *v, double cd, double cl, double sx, double sy, double *a) {
    double s = sqrt(v[0] * v[0] + v[1] * v[1] + v[2] * v[2]) + 1e-9, d = K1 * cd * s, l = K1 * cl * s;
    a[0] = -d * v[0] + l * (sy * v[2]);
    a[1] = -d * v[1] - l * (sx * v[2]);
    a[2] = -d * v[2] + l * (sx * v[1] - sy * v[0]) - G;
}

static void apply(const double *b, const double *p, double *q) {
    q[0] = b[0] + p[6]; q[1] = b[1] + p[7]; q[2] = b[2] + p[8];
    q[3] = b[3] * exp(p[0]); q[4] = b[4] + p[1]; q[5] = b[5] + p[2];
    q[6] = b[6] * exp(p[4]); q[7] = b[7] + p[5]; q[8] = b[8] + p[3];
}

static void fly(const double *b, double tend, Fly *F) {
    double ce = cos(b[4]), sx = sin(b[5]), sy = -cos(b[5]);
    double p[3] = {b[0], b[1], b[2]}, v[3] = {b[3] * ce * cos(b[5]), b[3] * ce * sin(b[5]), b[3] * sin(b[4])};
    int n = (int) ceil(tend / DT);
    if (n > MAXS) n = MAXS;
    if (n < 1) n = 1;
    F->n = n;
    for (int k = 0; k <= n; k++) {
        memcpy(F->P[k], p, 24); memcpy(F->V[k], v, 24);
        double a1[3], a2[3], a3[3], a4[3], v2[3], v3[3], v4[3];
        acc(v, b[6], b[7], sx, sy, a1);
        for (int i = 0; i < 3; i++) v2[i] = v[i] + .5 * DT * a1[i];
        acc(v2, b[6], b[7], sx, sy, a2);
        for (int i = 0; i < 3; i++) v3[i] = v[i] + .5 * DT * a2[i];
        acc(v3, b[6], b[7], sx, sy, a3);
        for (int i = 0; i < 3; i++) v4[i] = v[i] + DT * a3[i];
        acc(v4, b[6], b[7], sx, sy, a4);
        for (int i = 0; i < 3; i++) {
            p[i] += DT / 6 * (v[i] + 2 * v2[i] + 2 * v3[i] + v4[i]);
            v[i] += DT / 6 * (a1[i] + 2 * a2[i] + 2 * a3[i] + a4[i]);
        }
    }
}

/* before the launch and after the end: straight on */
static void at(const Fly *F, double t, double *X) {
    if (t <= 0) { for (int i = 0; i < 3; i++) X[i] = F->P[0][i] + t * F->V[0][i]; return; }
    double x = t / DT;
    int k = (int) x;
    if (k >= F->n) { double d = t - F->n * DT; for (int i = 0; i < 3; i++) X[i] = F->P[F->n][i] + d * F->V[F->n][i]; return; }
    double u = x - k, u2 = u * u, u3 = u2 * u, a = 2 * u3 - 3 * u2 + 1, c = (u3 - 2 * u2 + u) * DT, b = 3 * u2 - 2 * u3, d = (u3 - u2) * DT;
    for (int i = 0; i < 3; i++) X[i] = a * F->P[k][i] + c * F->V[k][i] + b * F->P[k + 1][i] + d * F->V[k + 1][i];
}

static double proj(const double *cam, const double *X, double *px) {
    double c[3];
    for (int i = 0; i < 3; i++) c[i] = cam[3 * i] * X[0] + cam[3 * i + 1] * X[1] + cam[3 * i + 2] * X[2] + cam[9 + i];
    if (c[2] < 1) c[2] = 1;
    double a = c[0] / c[2], b = c[1] / c[2], d = cam[12] * (1 + cam[13] * (a * a + b * b));
    px[0] = a * d + 960; px[1] = b * d + 540;
    return c[2];
}

/* where the ball of flight F is in the frame stamped s: its row decides when */
static double seen_at(const Fly *F, const double *cam, double s, double *px, double *depth) {
    double X[3], tau = s + .5 * cam[14];
    for (int i = 0; i < 4; i++) {
        at(F, tau, X);
        *depth = proj(cam, X, px);
        double y = px[1] < -200 ? -200 : px[1] > 1300 ? 1300 : px[1];
        tau = s + y / 1080 * cam[14];
    }
    return tau;
}

static int cross(const Fly *F, const double *pl, double *o) {
    double a = 0, b;
    for (int k = 0; k <= F->n; k++) {
        b = (F->P[k][0] - pl[0]) * pl[3] + (F->P[k][1] - pl[1]) * pl[4] + (F->P[k][2] - pl[2]) * pl[5];
        if (k && a < 0 && b >= 0) {
            double lo = (k - 1) * DT, hi = k * DT, X[3];
            for (int i = 0; i < 22; i++) {
                double m = (lo + hi) / 2;
                at(F, m, X);
                if ((X[0] - pl[0]) * pl[3] + (X[1] - pl[1]) * pl[4] + (X[2] - pl[2]) * pl[5] < 0) lo = m; else hi = m;
            }
            at(F, hi, o + 1);
            double Y[3];
            at(F, hi - .001, Y);
            for (int i = 0; i < 3; i++) o[4 + i] = (o[1 + i] - Y[i]) / .001;
            o[0] = hi;
            return 1;
        }
        a = b;
    }
    return 0;
}

/* out n x 7: t, X, V at the plane (t -1 = never) */
API void crossings(int n, const double *b, const double *plane, double *out) {
    Fly F;
    for (int i = 0; i < n; i++) {
        fly(b + 9 * i, 1.5, &F);
        memset(out + 7 * i, 0, 56);
        if (!cross(&F, plane, out + 7 * i)) out[7 * i] = -1;
    }
}

/* out n x m x 4: x, y, radius px, time since launch. stamps on the clock of t0 */
API void paths(int n, const double *b, const double *cam, int m, const double *stamps, double *out) {
    Fly F;
    for (int i = 0; i < n; i++) {
        fly(b + 9 * i, 1.55, &F);
        for (int k = 0; k < m; k++) {
            double *o = out + 4 * ((long long) i * m + k), z;
            o[3] = seen_at(&F, cam, stamps[k] - b[9 * i + 8], o, &z);
            o[2] = cam[12] * BR / z;
        }
    }
}

API void points(const double *b, int m, const double *t, double *out) {
    Fly F;
    fly(b, 1.55, &F);
    for (int k = 0; k < m; k++) at(&F, t[k], out + 3 * k);
}

/* sum of pooled evidence for nb templates x ng launch times.
   path nb x ns x 2 (map cells) every ds from s0, len nb (samples), pool k0..: which of np maps a sample uses, maps np x n x h x w, 20 = nothing */
API void slide(int nb, int ns, const float *path, const int *from, const int *len, const unsigned char *pick, double s0, double ds, int ng, double g0, double dg,
               int n, int h, int w, const double *stamps, const unsigned char *maps, int *score, int *hits, int good) {
    long long nhw = (long long) n * h * w;
    for (int g = 0; g < ng; g++) {
        double t = g0 + g * dg;
        for (int k = 0; k < n; k++) {
            int s = (int) floor((stamps[k] - t - s0) / ds + .5);
            if (s < 0) continue;
            if (s >= ns) break;
            const unsigned char *M = maps + pick[s] * nhw + (long long) k * h * w;
            const float *P = path + 2 * s;
            for (int b = 0; b < nb; b++, P += 2 * ns) {
                if (s < from[b] || s >= len[b]) continue;
                int x = (int) P[0], y = (int) P[1];
                if (P[0] < 0 || P[1] < 0 || x >= w || y >= h) continue;
                int v = M[y * w + x] - 20;
                score[b * ng + g] += v;
                hits[b * ng + g] += v > good;
            }
        }
    }
}

typedef struct { int n, h, w; double x0, y0, st; const float *L, *dx, *dy; const double *t; const unsigned char *seen; } Ev;

/* best evidence near (x, y) in frame k. u: direction the ball moves, sa, sc: sd along and across it, px. o: x, y, L; returns L less what the distance costs */
static double peak(const Ev *e, int k, double x, double y, double r, const double *u, double sa, double sc, double *o) {
    double cx = (x - e->x0) / e->st, cy = (y - e->y0) / e->st, c = r / e->st, best = -9;
    int i0 = (int) floor(cx - c), i1 = (int) ceil(cx + c), j0 = (int) floor(cy - c), j1 = (int) ceil(cy + c);
    if (i0 < 0) i0 = 0;
    if (j0 < 0) j0 = 0;
    if (i1 >= e->w) i1 = e->w - 1;
    if (j1 >= e->h) j1 = e->h - 1;
    o[2] = -9;
    long long base = (long long) k * e->h * e->w;
    for (int j = j0; j <= j1; j++) for (int i = i0; i <= i1; i++) {
        long long q = base + (long long) j * e->w + i;
        if (e->L[q] <= best) continue;
        double X = e->x0 + (i + .5) * e->st + e->dx[q], Y = e->y0 + (j + .5) * e->st + e->dy[q], a = X - x, b = Y - y;
        if (a * a + b * b > r * r) continue;
        double f = (a * u[0] + b * u[1]) / sa, g = (a * u[1] - b * u[0]) / sc, v = e->L[q] - .5 * (f * f + g * g);
        if (v > best) { best = v; o[0] = X; o[1] = Y; o[2] = e->L[q]; }
    }
    return best;
}

/* marks along a ball's flight until tau1. px 0: a loose look, r is 2 sd. o m x 6: x, y, L, tau, model x, y; returns the summed evidence; frames outside: L -9 */
static double follow(const Fly *F, const double *b, const double *cam, const Ev *e, double tau0, double tau1, double r, double grow, double px, double jit, double *o, int *hits, int *poss) {
    double sum = 0;
    *hits = *poss = 0;
    for (int k = 0; k < e->n; k++) {
        double *q = o + 6 * k, z;
        q[2] = -9; q[3] = -1;
        double s = e->t[k] - b[8];
        if (s < -.05 || s > tau1 + .01) continue;
        q[3] = seen_at(F, cam, s, q + 4, &z);
        if (q[3] < tau0 || q[3] > tau1 || !e->seen[k]) continue;
        if (q[4] < e->x0 || q[5] < e->y0 || q[4] >= e->x0 + e->w * e->st || q[5] >= e->y0 + e->h * e->st) continue;
        (*poss)++;
        double g = r + grow * q[3], u[2] = {1, 0}, sa = g / 2, sc = g / 2;
        if (px > 0) {
            double X[3], a[2];
            at(F, q[3] + .002, X); proj(cam, X, a);
            u[0] = (a[0] - q[4]) / .002; u[1] = (a[1] - q[5]) / .002;
            double v = sqrt(u[0] * u[0] + u[1] * u[1]) + 1e-9;
            u[0] /= v; u[1] /= v;
            sc = px; sa = sqrt(px * px + jit * jit * v * v);
        }
        double v = peak(e, k, q[4], q[5], g, u, sa, sc, q);
        if (v > -.7) sum += v; else { sum -= .7; q[2] = -9; }
        if (v > 0) (*hits)++; else if (px > 0) q[2] = q[2] > 0 ? -9 : q[2];
    }
    return sum;
}

API double walk(const double *b, const double *cam, const Ev *e, double tau0, double tau1, double r, double grow, double px, double jit, double *o, int *cnt) {
    Fly F;
    fly(b, tau1 + .05, &F);
    return follow(&F, b, cam, e, tau0, tau1, r, grow, px, jit, o, cnt, cnt + 1);
}

static int solve(int n, double *A, double *b, double *inv) {   /* Cholesky; A n x n is spoiled, b becomes x */
    for (int i = 0; i < n; i++) for (int j = 0; j <= i; j++) {
        double s = A[i * n + j];
        for (int k = 0; k < j; k++) s -= A[i * n + k] * A[j * n + k];
        if (i == j) { if (s <= 0) return 0; A[i * n + i] = sqrt(s); }
        else A[i * n + j] = s / A[j * n + j];
    }
    for (int c = inv ? -1 : -1; c < (inv ? n : 0); c++) {
        double e[NP], *x = c < 0 ? b : e;
        if (c >= 0) for (int i = 0; i < n; i++) e[i] = i == c;
        for (int i = 0; i < n; i++) { for (int k = 0; k < i; k++) x[i] -= A[i * n + k] * x[k]; x[i] /= A[i * n + i]; }
        for (int i = n - 1; i >= 0; i--) { for (int k = i + 1; k < n; k++) x[i] -= A[k * n + i] * x[k]; x[i] /= A[i * n + i]; }
        if (c >= 0) for (int i = 0; i < n; i++) inv[i * n + c] = e[i];
    }
    return 1;
}

/* whitened residuals of marks (m x 4: stamp, x, y, px sd): r m x 2, along and across the picture speed */
static void residuals(const double *b, const double *cam, int m, const double *mk, double jit, double *r) {
    Fly F;
    double tmax = .1;
    for (int k = 0; k < m; k++) { double t = mk[4 * k] + mk[4 * k + 2] / 1080 * cam[14] - b[8]; if (t > tmax) tmax = t; }
    fly(b, tmax + .03, &F);
    for (int k = 0; k < m; k++) {
        const double *q = mk + 4 * k;
        double t = q[0] + q[2] / 1080 * cam[14] - b[8], X[3], a[2], c[2];
        at(&F, t, X); proj(cam, X, a);
        at(&F, t + .002, X); proj(cam, X, c);
        double vx = (c[0] - a[0]) / .002, vy = (c[1] - a[1]) / .002, v = sqrt(vx * vx + vy * vy) + 1e-9;
        /* a wrong stamp moves the ball along; the mark's own row error moves its time too */
        double ex = a[0] - q[1], ey = a[1] - q[2];
        r[2 * k] = (ex * vx + ey * vy) / v / sqrt(q[3] * q[3] + jit * jit * v * v);
        r[2 * k + 1] = (-ex * vy + ey * vx) / v / q[3];
    }
}

/* Gauss-Newton from p (in/out). sd 9 prior sds of p round 0 (0 = fixed). w m weights out, res m x 2 out, cov 9x9 out, J m x 2 x 9 out (may be 0) */
API double fitball(const double *b, const double *sd, double *p, const double *cam, int m, const double *mk, double jit, double cauchy, int rounds, double *w, double *res, double *cov, double *Jout) {
    static const double step[NP] = {1e-4, 1e-4, 1e-4, 1e-5, 1e-3, 1e-3, 1e-3, 1e-3, 1e-3};
    double r1[2 * 256], J[2 * 256][NP], q[NP], c[NP];
    int id[NP], nf = 0;
    if (m > 256) m = 256;
    for (int i = 0; i < NP; i++) if (sd[i] > 0) id[nf++] = i;
    double chi = 0;
    for (int it = 0; it <= rounds; it++) {
        apply(b, p, q);
        residuals(q, cam, m, mk, jit, res);
        for (int a = 0; a < nf; a++) {
            double old = p[id[a]];
            p[id[a]] = old + step[id[a]];
            apply(b, p, q);
            p[id[a]] = old;
            residuals(q, cam, m, mk, jit, r1);
            for (int k = 0; k < 2 * m; k++) J[k][a] = (r1[k] - res[k]) / step[id[a]];
        }
        double A[NP * NP] = {0}, inv[NP * NP], g[NP] = {0}, cc = cauchy * cauchy * (it < 4 ? pow(4, 3 - it) : 1);
        chi = 0;
        for (int k = 0; k < m; k++) {
            double d2 = res[2 * k] * res[2 * k] + res[2 * k + 1] * res[2 * k + 1];
            w[k] = 1 / (1 + d2 / cc);
            chi += cc * log(1 + d2 / cc);
            for (int e = 2 * k; e < 2 * k + 2; e++) for (int i = 0; i < nf; i++) {
                g[i] += w[k] * J[e][i] * res[e];
                for (int j = 0; j <= i; j++) A[i * nf + j] += w[k] * J[e][i] * J[e][j];
            }
        }
        for (int i = 0; i < nf; i++) {
            double l = 1 / (sd[id[i]] * sd[id[i]]);
            g[i] += l * p[id[i]];
            A[i * nf + i] += l;
            chi += l * p[id[i]] * p[id[i]];
            for (int j = 0; j < i; j++) A[j * nf + i] = A[i * nf + j];
        }
        memcpy(c, g, sizeof c);
        if (!solve(nf, A, c, inv)) return 1e9;
        if (it == rounds) {
            memset(cov, 0, NP * NP * 8);
            for (int i = 0; i < nf; i++) for (int j = 0; j < nf; j++) cov[id[i] * NP + id[j]] = inv[i * nf + j];
            if (Jout) {
                memset(Jout, 0, 2 * m * NP * 8);
                for (int k = 0; k < 2 * m; k++) for (int i = 0; i < nf; i++) Jout[k * NP + id[i]] = J[k][i];
            }
            break;
        }
        double len = 0;
        for (int i = 0; i < nf; i++) len += c[i] * c[i] / (sd[id[i]] * sd[id[i]]);
        double cut = len > 9 ? 3 / sqrt(len) : 1;
        for (int i = 0; i < nf; i++) p[id[i]] -= cut * c[i];
    }
    return chi;
}

API void whiten(const double *b, const double *p, const double *cam, int m, const double *mk, double jit, double *r) {
    double q[NP];
    apply(b, p, q);
    residuals(q, cam, m, mk, jit, r);
}

API void applied(int n, const double *b, const double *p, double *q) {
    for (int i = 0; i < n; i++) apply(b, p + 9 * i, q + 9 * i);
}

/* seeds climbed on the maps: marks inside a shrinking gate, fit, again. seeds n x 9 are p; out p, info n x 4: sum of evidence, hits, possible, tc */
API void climb(int n, const double *b, const double *sd, double *seeds, const double *cam, const double *plane, const Ev *e, double px, double jit, int rounds, const double *gates, double fall, double past, double *info) {
    double o[6 * 512], mk[4 * 256], w[256], res[512], cov[81], q[NP], cr[7];
    int hits, poss;
    Fly F;
    if (e->n > 512) return;
    for (int i = 0; i < n; i++) {
        double *p = seeds + NP * i, tc = 0, sum = 0;
        hits = poss = 0;
        for (int it = 0; it <= rounds; it++) {
            apply(b, p, q);
            fly(q, 1.3, &F);
            tc = cross(&F, plane, cr) ? cr[0] + past : fall;
            if (it == rounds) { sum = follow(&F, q, cam, e, 0, tc, gates[rounds], 0, px, jit, o, &hits, &poss); break; }
            follow(&F, q, cam, e, 0, tc, gates[it], it ? 0 : 60, 0, 0, o, &hits, &poss);
            int m = 0;
            for (int k = 0; k < e->n && m < 256; k++) if (o[6 * k + 2] > 0) {
                double *z = mk + 4 * m++;
                z[0] = e->t[k]; z[1] = o[6 * k]; z[2] = o[6 * k + 1]; z[3] = px * (o[6 * k + 2] < 2.5 ? 2 : 1);
            }
            if (m < 2) { sum = -99; break; }
            if (fitball(b, sd, p, cam, m, mk, jit, 3, 5, w, res, cov, 0) >= 1e9) { sum = -99; break; }
        }
        double *f = info + 4 * i;
        f[0] = sum; f[1] = hits; f[2] = poss; f[3] = tc < fall ? tc - past : tc;
    }
}
