"""Physics checks for isp.py. Run: python vision/py/test_isp.py (or pytest)."""
import os
import sys

import cv2
import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import isp  # noqa: E402

PLAIN = isp.Camera(640, 360, readout=0.0, psf=0, chromatic=0, vignette=0, crosstalk=0, denoise=0, sharpen=0, saturation=1, contrast=0,
                   read_e=0, row_e=0, sensor_wb=(1, 1, 1))


def disc(n=65, rgb=(1.0, 0.8, 0.05)):
    g = (np.arange(n * 4) + 0.5) / (n * 4) * 2 - 1
    a = ((g[None] ** 2 + g[:, None] ** 2) < 1).astype(np.float32)
    a = cv2.resize(a, (n, n), interpolation=cv2.INTER_AREA)
    return np.dstack([a * c for c in rgb] + [a]).astype(np.float32)


def fly(x0, y0, vx, vy, r):
    return isp.Mover(lambda t: (x0 + vx * t, y0 + vy * t, r), disc())


def width(line):
    on = np.flatnonzero(line > line.max() * 0.5)
    return on[-1] - on[0] + 1


def test_streak_length_is_speed_times_exposure():
    bg = np.zeros((360, 640, 3), np.float32)
    for exposure in (1 / 30, 1 / 64, 1 / 128, 1 / 512):
        v, r = 3000.0, 8.0
        got = isp.expose(bg, [fly(150, 180, v, 0, r)], PLAIN, isp.Light(), exposure)[..., 0]
        ends = np.flatnonzero(got.max(0) > 1e-3)
        assert abs((ends[-1] - ends[0] + 1) - (v * exposure + 2 * r)) <= 2.5, exposure


def test_blur_keeps_the_light():
    bg = np.zeros((360, 640, 3), np.float32)
    want = np.pi * 8**2
    for exposure in (1 / 30, 1 / 128, 1 / 1000):
        got = isp.expose(bg, [fly(150, 180, 3000, 900, 8)], PLAIN, isp.Light(), exposure)[..., 0].sum()
        assert abs(got / want - 1) < 0.02, (exposure, got, want)


def test_still_ball_hides_the_background_exactly():
    bg = np.full((360, 640, 3), 0.5, np.float32)
    got = isp.expose(bg, [fly(150, 180, 0, 0, 20)], PLAIN, isp.Light(), 1 / 100)
    assert np.allclose(got[180, 150], (1.0, 0.8, 0.05), atol=0.01) and np.allclose(got[20, 20], 0.5, atol=1e-4)


def test_rolling_shutter_places_a_falling_ball_by_its_row():
    cam = isp.replace(PLAIN, readout=0.024)
    bg = np.zeros((360, 640, 3), np.float32)
    v = 1500.0
    got = isp.expose(bg, [fly(300, 100, 0, v, 8)], cam, isp.Light(), 1e-3)[..., 0]
    y = (got.sum(1) * (np.arange(360) + 0.0)).sum() / got.sum()
    line = 0.024 / 360
    want = 100 + v * (y * line + 0.5e-3)  # where it is when that row is open
    assert abs(y - want) < 0.7, (y, want)
    assert y > 100 + 8  # far from where a global shutter would show it


def test_flicker_bands_have_the_right_pitch_and_depth():
    cam = isp.replace(PLAIN, readout=0.030)
    light = isp.Light(300, [isp.Lamp(hz=120, depth=0.4)])
    for exposure in (1 / 128, 1 / 512, 1 / 1000):
        rows = isp.expose(np.ones((360, 640, 3), np.float32), [], cam, light, exposure)[:, 0, 0]
        depth = (rows.max() - rows.min()) / (rows.max() + rows.min())
        x = np.pi * 120 * exposure
        assert abs(depth - 0.4 * abs(np.sin(x) / x)) < 0.01, (exposure, depth)
        spec = np.abs(np.fft.rfft((rows - rows.mean()) * np.hanning(360), 8192))
        assert abs(8192 / spec.argmax() - 360 / (0.030 * 120)) < 3
    flat = isp.expose(np.ones((360, 640, 3), np.float32), [], cam, light, 1 / 120)[:, 0, 0]
    assert np.ptp(flat) < 1e-3  # a whole period: no bands


def test_noise_follows_the_photons():
    cam = isp.Camera(640, 360, vignette=0, psf=0, chromatic=0, row_e=0, read_e=2.0, crosstalk=0, sensor_wb=(1, 1, 1))
    rng = np.random.default_rng(1)
    for lux, exposure in ((20, 1 / 128), (100, 1 / 128), (800, 1 / 64)):
        want = cam.electrons(lux, exposure)
        raw = isp.sensor(np.ones((360, 640, 3), np.float32), cam, lux, exposure, rng)
        assert abs(raw.mean() / want - 1) < 0.02
        assert abs(raw.var() / (want + 4) - 1) < 0.03, (lux, raw.var(), want + 4)


def test_grey_stays_grey_and_colours_keep_their_order():
    cam = isp.Camera(640, 360, vignette=0)
    bg = np.full((360, 640, 3), 0.3, np.float32)
    bg[100:200, 100:200] = (0.8, 0.6, 0.03)
    bg[100:200, 300:400] = (0.03, 0.05, 0.5)
    for k in (2700, 5000, 8000):
        out = isp.Webcam(cam, wb=None).shoot(bg, light=isp.Light(2000, [isp.Lamp(isp.kelvin(k))])).astype(int)
        grey = out[250:340, 420:620].reshape(-1, 3).mean(0)
        assert np.ptp(grey) < 14, (k, grey)
        b, g, r = out[120:180, 120:180].reshape(-1, 3).mean(0)
        assert r > g > b + 60, (k, r, g, b)
        b, g, r = out[120:180, 320:380].reshape(-1, 3).mean(0)
        assert b > g + 40 and b > r + 40, (k, r, g, b)


def test_nv12_matches_opencv():
    rng = np.random.default_rng(0)
    im = np.repeat(np.repeat(rng.random((8, 12, 3)).astype(np.float32), 8, 0), 8, 1)  # flat 8 px blocks: OpenCV doesn't smooth chroma, we do
    y, uv = isp.to_nv12(im)
    ours = isp.from_nv12(y, uv).astype(int)[4::8, 4::8]
    theirs = cv2.cvtColorTwoPlane(y, uv, cv2.COLOR_YUV2BGR_NV12).astype(int)[4::8, 4::8]
    assert np.abs(ours - theirs).max() <= 2
    assert np.abs(ours[..., ::-1] / 255 - im[4::8, 4::8]).max() < 0.02


def test_tone_inverts():
    img = np.random.default_rng(0).integers(1, 255, (32, 32, 3), np.uint8)
    lin = isp.untone(img, 0.35)
    back = np.rint(isp.tone(lin, 0.35) * 255)[..., ::-1]
    assert np.abs(back - img).max() <= 1


def test_auto_exposure_hunts_back_and_a_locked_one_does_not_move():
    bg = np.full((360, 640, 3), 0.4, np.float32)
    cam = isp.Camera(640, 360)
    auto, fixed = isp.Webcam(cam), isp.Webcam(cam, exposure=1 / 128)
    lum = {"auto": [], "fixed": []}
    for i in range(30):
        light = isp.Light(200 if i < 5 else 800)
        lum["auto"].append(auto.shoot(bg, light=light).mean())
        lum["fixed"].append(fixed.shoot(bg, light=light).mean())
    a, f = lum["auto"], lum["fixed"]
    assert a[5] > a[4] + 30 and abs(a[-1] - a[4]) < 8
    assert abs(f[-1] - f[5]) < 2


if __name__ == "__main__":
    bad = 0
    for name, fn in list(globals().items()):
        if name.startswith("test_"):
            try:
                fn()
                print("ok  ", name)
            except AssertionError as e:
                bad += 1
                print("FAIL", name, e)
    sys.exit(bad)
