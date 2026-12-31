"""The webcam's settings beside the program that streams from it, and how to choose them. ctypes, numpy, cv2.
DirectShow for exposure, gain, white balance, lamps; Media Foundation for Windows' own picture effects (framing, blur, eye contact, light).
Property numbers and vtables: Windows SDK 10.0.26100 strmif.h, ksmedia.h, mfidl.h. Never met the real camera yet."""
import ctypes as C
import math
import os
import uuid
from pathlib import Path

import cv2
import numpy as np

AUTO, MANUAL = 1, 2
CAMERA = dict(pan=0, tilt=1, roll=2, zoom=3, exposure=4, iris=5, focus=6)
PROCAMP = dict(brightness=0, contrast=1, hue=2, saturation=3, sharpness=4, gamma=5, colour=6, white_balance=7, backlight=8, gain=9)
KS = dict(powerline=('amp', 13), priority=('cam', 19))
NAMES = [*CAMERA, *PROCAMP, *KS]
# Windows' effects: (property set, number), the value that means off
EFFECTS = dict(framing=('ext', 43), blur=('ext', 41), eye_contact=('ext', 40), portrait_light=('studio', 1), filter=('studio', 2))
OFF_FILE = Path(__file__).resolve().parents[1] / 'CAMERA_OFF'


class CameraOff(RuntimeError):
    pass


def allowed():
    """nobody opens the camera while the user has said no"""
    if os.environ.get('SHOTCAM_CAMERA_OFF') or OFF_FILE.exists():
        raise CameraOff(f'the camera is not allowed: {OFF_FILE} is there or SHOTCAM_CAMERA_OFF is set')


# --- COM by hand

def guid(s):
    return (C.c_ubyte * 16).from_buffer_copy(uuid.UUID(s).bytes_le)


SYSENUM, ICREATE = guid('62BE5D10-60EB-11D0-BD3B-00A0C911CE86'), guid('29840822-5B84-11D0-BD3B-00A0C911CE86')
VIDEO, AUDIO = guid('860BB310-5D01-11D0-BD3B-00A0C911CE86'), guid('33D9A762-90C8-11D0-BD43-00A0C911CE86')
IBAG, IFILTER = guid('55272A00-42CB-11CE-8135-00AA004BB851'), guid('56A86895-0AD4-11CE-B03A-0020AF0BA770')
ICAMERA, IPROCAMP = guid('C6E13370-30AC-11D0-A18C-00A0C9118956'), guid('C6E13360-30AC-11D0-A18C-00A0C9118956')
IKS, IKSCONTROL = guid('31EFAC30-515C-11D0-A9AA-00AA0061BE93'), guid('28F54685-06FD-11D2-B27A-00A0C9223196')
ISOURCE, IGETSERVICE = guid('279A808D-AEC7-40C8-9C6B-A6B492C78A66'), guid('FA993888-4383-415A-A930-DD472A8CF6F7')
IEXT = guid('B91EBFEE-CA03-4AF4-8A82-A31752F4A0FC')
SETS = dict(ext=guid('1CB79112-C0D2-4213-9CA6-CD4FDB927972'), studio=guid('1666D655-21A6-4982-9728-52C39E869F90'))
SOURCE_TYPE, VIDCAP = guid('C60AC5FE-252A-478F-A0EF-BC8FA5F7CAD3'), guid('8AC3587A-4AE7-42D8-99E0-0A6013EEF90F')
FRIENDLY = guid('60D0E559-52F8-4FA2-BBCE-ACDB34A8EC01')
NO_GUID = guid('00000000-0000-0000-0000-000000000000')


def ole():
    o = C.WinDLL('ole32')
    o.CoInitializeEx(None, 0)
    return o


def call(p, i, *args, restype=C.c_long):
    """slot i of the object's vtable"""
    f = C.cast(C.cast(p, C.POINTER(C.c_void_p))[0], C.POINTER(C.c_void_p))[i]
    plain = [isinstance(a, C._SimpleCData) for a in args]
    kinds = [type(a) if s else C.c_void_p for a, s in zip(args, plain)]
    return C.WINFUNCTYPE(restype, C.c_void_p, *kinds)(f)(p, *[a if s else C.cast(a, C.c_void_p) for a, s in zip(args, plain)])


def ask(p, iid):
    """QueryInterface or None"""
    q = C.c_void_p()
    return q if p and call(p, 0, C.byref(iid), C.byref(q)) == 0 and q.value else None


def drop(p):
    if p is not None and p.value:
        call(p, 2, restype=C.c_ulong)


class Variant(C.Structure):
    _fields_ = [('vt', C.c_ushort), ('r', C.c_ushort * 3), ('bstr', C.c_wchar_p), ('pad', C.c_void_p)]


def devices(kind=VIDEO):
    """[(name, moniker)]: reads the registry, opens nothing"""
    o = ole()
    de, en, out = C.c_void_p(), C.c_void_p(), []
    if o.CoCreateInstance(C.byref(SYSENUM), None, 1, C.byref(ICREATE), C.byref(de)) != 0:
        return out
    if call(de, 3, C.byref(kind), C.byref(en), C.c_ulong(0)) == 0 and en.value:
        while True:
            m, n = C.c_void_p(), C.c_ulong()
            if call(en, 3, C.c_ulong(1), C.byref(m), C.byref(n)) != 0:
                break
            bag, v = C.c_void_p(), Variant()
            if call(m, 9, C.c_void_p(), C.c_void_p(), C.byref(IBAG), C.byref(bag)) == 0:
                call(bag, 3, C.c_wchar_p('FriendlyName'), C.byref(v), C.c_void_p())
                drop(bag)
            out.append((v.bstr or '', m))
            C.WinDLL('oleaut32').VariantClear(C.byref(v))
        drop(en)
    drop(de)
    return out


def pick(names, want=None):
    """the room camera among several: never the infrared one, a made-up one only if there's nothing else"""
    if want:
        hit = [n for n in names if n == want] or [n for n in names if want.lower() in n.lower()]
        return hit[0] if hit else None

    def rank(n):
        w = n.lower().replace('-', ' ').split()
        fake = any(k in n.lower() for k in ('virtual', 'obs', 'snap', 'droidcam', 'studio effects', 'ndi'))
        return fake, not any(k in w for k in ('webcam', 'camera', 'cam', 'fhd', 'hd'))

    good = [n for n in names if n and not {'ir', 'infrared', 'hello', 'depth'} & set(n.lower().replace('-', ' ').split())]
    return min(good, key=rank) if good else None


class Prop(C.Structure):  # KSPROPERTY
    _fields_ = [('set', C.c_ubyte * 16), ('id', C.c_ulong), ('kind', C.c_ulong)]


class KsValue(C.Structure):  # KSPROPERTY_VIDEOPROCAMP_S / CAMERACONTROL_S
    _fields_ = [('p', Prop), ('value', C.c_long), ('flags', C.c_ulong), ('caps', C.c_ulong)]


class Extended(C.Structure):  # KSCAMERA_EXTENDEDPROP_HEADER + VALUE
    _fields_ = [('version', C.c_ulong), ('pin', C.c_ulong), ('size', C.c_ulong), ('result', C.c_ulong), ('flags', C.c_ulonglong), ('caps', C.c_ulonglong), ('value', C.c_ulonglong)]


class Dshow:
    """one camera's settings. Opens a second door to the device, the picture stream isn't touched"""

    def __init__(self, name, filter_=None):
        self.filter, self.i = filter_, {}
        if filter_ is None:
            allowed()
            found = [(n, m) for n, m in devices() if n == name] or [(n, m) for n, m in devices() if name.lower() in n.lower()]
            if not found:
                raise RuntimeError(f'no camera called {name}')
            self.filter = C.c_void_p()
            hr = call(found[0][1], 8, C.c_void_p(), C.c_void_p(), C.byref(IFILTER), C.byref(self.filter))
            if hr or not self.filter.value:
                raise RuntimeError('the camera gave no settings: %08x' % (hr & 0xFFFFFFFF))
        self.i = {k: ask(self.filter, g) for k, g in (('cam', ICAMERA), ('amp', IPROCAMP), ('ks', IKS))}

    def close(self):
        for p in [*self.i.values(), self.filter]:
            drop(p)
        self.i, self.filter = {}, None

    @staticmethod
    def _where(what):
        return ('cam', CAMERA[what]) if what in CAMERA else ('amp', PROCAMP[what])

    def read(self, what):
        """dict(value, auto, min, max, step, default, can_auto), or None: the camera hasn't got it"""
        if what in KS:
            v = self._ks(what)
            return None if v is None else dict(value=v, auto=False, min=0, max=3, step=1, default=None, can_auto=False)
        k, prop = self._where(what)
        p, r = self.i.get(k), [C.c_long() for _ in range(5)]
        v, f = C.c_long(), C.c_long()
        if p is None or call(p, 3, C.c_long(prop), *[C.byref(x) for x in r]) != 0 or call(p, 5, C.c_long(prop), C.byref(v), C.byref(f)) != 0:
            return None
        return dict(value=v.value, auto=bool(f.value & AUTO), min=r[0].value, max=r[1].value, step=max(1, r[2].value), default=r[3].value, can_auto=bool(r[4].value & AUTO))

    def write(self, what, value, auto=False):
        """True when the camera said yes; believe read() and the pixels, not this"""
        if what in KS:
            return self._ks(what, int(value)) is not None
        r = self.read(what)
        if r is None:
            return False
        k, prop = self._where(what)
        v = r['value'] if value is None else snap(value, r)
        return call(self.i[k], 4, C.c_long(prop), C.c_long(v), C.c_long(AUTO if auto else MANUAL)) == 0

    def _ks(self, what, value=None):
        k, prop = KS[what]
        p, g, sup = self.i.get('ks'), {'cam': ICAMERA, 'amp': IPROCAMP}[k], C.c_ulong()
        if p is None or call(p, 5, C.byref(g), C.c_ulong(prop), C.byref(sup)) != 0:
            return None
        d = KsValue(Prop(g, prop, 1 if value is None else 2), value or 0, MANUAL, 0)
        n, got = C.c_ulong(C.sizeof(d)), C.c_ulong()
        if value is None:
            ok = sup.value & 1 and call(p, 4, C.byref(g), C.c_ulong(prop), C.byref(d), n, C.byref(d), n, C.byref(got)) == 0
        else:
            ok = sup.value & 2 and call(p, 3, C.byref(g), C.c_ulong(prop), C.byref(d), n, C.byref(d), n) == 0
        return d.value if ok else None

    def effect(self, what, off=False):
        """an effect through the stream's own filter: number now, or None when it isn't reachable here"""
        s, prop = EFFECTS[what]
        p, g, sup = self.i.get('ks'), SETS[s], C.c_ulong()
        if p is None or call(p, 5, C.byref(g), C.c_ulong(prop), C.byref(sup)) != 0 or not sup.value & 1:
            return None
        x, got = Extended(1, 0xFFFFFFFF, C.sizeof(Extended)), C.c_ulong()
        n = C.c_ulong(C.sizeof(x))
        if off and sup.value & 2:
            call(p, 3, C.byref(g), C.c_ulong(prop), C.c_void_p(), C.c_ulong(0), C.byref(x), n)
        x = Extended(1, 0xFFFFFFFF, C.sizeof(Extended))
        return x.flags if call(p, 4, C.byref(g), C.c_ulong(prop), C.c_void_p(), C.c_ulong(0), C.byref(x), n, C.byref(got)) == 0 else None


class Effects:
    """Windows' effects through Media Foundation. Used BEFORE the stream opens: Windows then keeps our value instead of the user's default
    (learn.microsoft.com, Studio Effects, 'App integration'), and two programs that both want control would shut each other out."""

    def __init__(self, name=None, source=None):
        self.source, self.mf = source, None
        if source is None:
            allowed()
            ole()
            self.mf = C.WinDLL('mfplat')
            if self.mf.MFStartup(0x00020070, 1) != 0:
                raise RuntimeError('Media Foundation is missing')
            self.source = self._open(name)
        service = ask(self.source, IGETSERVICE)
        self.ext, self.ks = C.c_void_p(), ask(self.source, IKSCONTROL)
        if service is None or call(service, 3, C.byref(NO_GUID), C.byref(IEXT), C.byref(self.ext)) != 0:
            self.ext = None
        drop(service)

    def _open(self, name):
        at, n, arr = C.c_void_p(), C.c_uint(), C.POINTER(C.c_void_p)()
        self.mf.MFCreateAttributes(C.byref(at), 1)
        call(at, 24, C.byref(SOURCE_TYPE), C.byref(VIDCAP))  # SetGUID
        C.WinDLL('mf').MFEnumDeviceSources(at, C.byref(arr), C.byref(n))
        drop(at)
        out = C.c_void_p()
        for i in range(n.value):
            a = C.c_void_p(arr[i])
            if not out.value and mf_string(a, FRIENDLY) == name:
                call(a, 33, C.byref(ISOURCE), C.byref(out))  # ActivateObject
            drop(a)
        C.WinDLL('ole32').CoTaskMemFree(arr)
        if not out.value:
            raise RuntimeError(f'Windows gave no effects for {name}')
        return out

    def _extended(self, prop, off):
        for stream in (0xFFFFFFFF, 0, 1, 0xFFFFFFFC):
            c = C.c_void_p()
            if self.ext and call(self.ext, 3, C.c_ulong(stream), C.c_ulong(prop), C.byref(c)) == 0 and c.value:
                try:
                    if off and call(c, 5, restype=C.c_ulonglong):
                        call(c, 4, C.c_ulonglong(0))
                        call(c, 8)
                    return call(c, 5, restype=C.c_ulonglong)
                finally:
                    drop(c)
        return None

    def _studio(self, prop, off):
        def go(kind, x):
            p, got = Prop(SETS['studio'], prop, kind), C.c_ulong()
            return self.ks and call(self.ks, 3, C.byref(p), C.c_ulong(C.sizeof(p)), C.byref(x), C.c_ulong(C.sizeof(x)), C.byref(got)) == 0

        x = Extended(1, 0xFFFFFFFF, C.sizeof(Extended))
        if not go(1, x):
            return None
        if off and x.flags:
            go(2, Extended(1, 0xFFFFFFFF, C.sizeof(Extended)))
            x = Extended(1, 0xFFFFFFFF, C.sizeof(Extended))
            go(1, x)
        return x.flags

    def effect(self, what, off=False):
        """number now (0 = off) or None: this PC hasn't got it"""
        s, prop = EFFECTS[what]
        return self._extended(prop, off) if s == 'ext' else self._studio(prop, off)

    def close(self):
        drop(self.ext)
        drop(self.ks)
        if self.source is not None and self.mf is not None:
            call(self.source, 12)  # Shutdown
        drop(self.source)
        if self.mf is not None:
            self.mf.MFShutdown()
        self.source = self.ext = self.ks = self.mf = None


def mf_string(attributes, key):
    p, n = C.c_void_p(), C.c_uint()
    if call(attributes, 13, C.byref(key), C.byref(p), C.byref(n)) != 0:  # GetAllocatedString
        return ''
    s = C.wstring_at(p.value, n.value)
    C.WinDLL('ole32').CoTaskMemFree(p)
    return s


def effects_off(name, make=Effects):
    """-> {effect: 0 off | number still on | None not there}, or {'error': ...}. For a closed stream"""
    try:
        e = make(name)
    except CameraOff:
        raise
    except Exception as x:
        return {'error': str(x)}
    try:
        return {k: e.effect(k, off=True) for k in EFFECTS}
    finally:
        e.close()


def open_settings():
    os.startfile('ms-settings:camera')


# --- what to ask for

LOCK = dict(priority=0, powerline=2, backlight=0)  # while still on auto
SLOWEST, USUAL, FASTEST = -6, -7, -12  # log2 s: 1/64, 1/128, 1/4096 (full sun)
DARK, LOW, GOAL, HIGH = 60, 170, 185, 200  # p95 of the HIVE's box, 0..255


def snap(value, r):
    v = min(r['max'], max(r['min'], value))
    return int(r['min'] + round((v - r['min']) / r['step']) * r['step'])


def apply(ctl, want):
    """want: name -> number, 'auto', 'lock' (keep what auto found). Writes, reads back. -> name -> dict(want, ok, value, auto) ; value None: not there"""
    out = {}
    for k, v in want.items():
        try:
            if v == 'auto':
                ctl.write(k, None, auto=True)
            elif v == 'lock':
                ctl.write(k, None)
            elif v is not None:
                ctl.write(k, v)
            r = ctl.read(k)
        except OSError:  # the camera went away in between
            r = None
        out[k] = r = dict(want=v, **(r or dict(value=None, auto=None)))
        if r['value'] is None:
            r['ok'] = False
        elif v == 'auto':
            r['ok'] = r['auto']
        elif v in ('lock', None):
            r['ok'] = not r['auto'] or v is None
        else:
            r['ok'] = not r['auto'] and r['value'] == (int(v) if k in KS else snap(v, r))
    return out


def linear(y):
    """picture value 0..255 -> light, 1 = white"""
    y = np.asarray(y, float) / 255
    return np.where(y <= 0.04045, y / 12.92, ((y + 0.055) / 1.055) ** 2.4)


def display(light):
    x = np.clip(np.asarray(light, float), 0, 1)
    return 255 * np.where(x <= 0.0031308, x * 12.92, 1.055 * x ** (1 / 2.4) - 0.055)


def cut(a, box):
    """box (x0, y0, w, h in 1920x1080 px) out of a picture of any size"""
    if box is None:
        return a
    k = a.shape[1] / 1920
    x, y, w, h = (int(round(v * k)) for v in box)
    return a[max(0, y):max(1, y + h), max(0, x):max(1, x + w)]


def level(luma, box=None, lamps=None):
    """-> p95, share of clipped px, inside box of a luma picture; lamps: a mask of the same size that doesn't count"""
    v = cut(luma, box)
    if lamps is not None:
        rest = v[~cut(lamps, box)]
        v = rest if rest.size > 0.2 * v.size else v
    return float(np.percentile(v, 95)), float((v >= 250).mean())


BURNT = 250  # any colour channel: a ball in front of it can't be told from it
LAMP = 4.0  # times the light of the room's white things: a lamp, a window, its mirror image. No setting of the camera saves those


SAVED = 4.8  # times white: what the darkest step of Settler.SAVE surely brings back (p95 up to 124 = 0.2 of white)


def lamps_in(light, box=None, times=LAMP):
    """light: relative, one number a cell, inf = beyond everything. -> mask of what shines by itself"""
    v = cut(light, box)
    ref = 6 * float(np.median(v))  # a window may cover a third of the picture
    for _ in range(4):
        rest = v[v <= LAMP * ref]
        ref = float(np.quantile(rest, 0.95)) if rest.size else ref
    return light > times * max(ref, 1e-6)


def zone_mask(shape, box=None, zone=None):
    """[mask, ...] at this picture size: the convex pieces of zone (px of 1920x1080, e.g. flights, up CELL), else the box, else the middle"""
    h, w = shape[:2]
    out = []
    for poly in zone or ():
        q = np.asarray(poly, float)
        q = q[np.isfinite(q).all(1)] * (w / 1920)
        if len(q) < 3:
            continue
        m = np.zeros((h, w), 'u1')
        cv2.fillConvexPoly(m, cv2.convexHull(np.clip(q, -4 * w, 4 * w).astype('f4')).round().astype('i4'), 1)
        if m.sum() > 50:
            out.append(m > 0)
    if not out:
        m = np.zeros((h, w), bool)
        cut(m, box or (288, 108, 1344, 864))[:] = True
        out = [m]
    return out


def burnt(bgr, zones, lamps=None):
    """largest share of burnt out px over the zones"""
    hot = bgr.max(2) >= BURNT
    if lamps is not None:
        hot &= ~lamps
    return max(float(hot[z].mean()) for z in zones)


def cast(bgr, use=None):
    """what the white balance is off by: ln(red / green), ln(blue / green) of the things that are nearly grey. 0, 0 = right; nan: nothing to tell from
    First wide, then narrow: a wrong start mustn't take a coloured wall for grey"""
    x = linear(bgr.reshape(-1, 3))
    top = bgr.reshape(-1, 3).max(1)
    ok = (top < 240) & (bgr.reshape(-1, 3).min(1) > 14)
    if use is not None:
        ok &= use.ravel()
    x = x[ok]
    if len(x) < 400:
        return float('nan'), float('nan')
    c = np.stack([np.log(x[:, 2] / x[:, 1]), np.log(x[:, 0] / x[:, 1])], 1)
    w0 = np.sqrt(x[:, 1])  # white things are bright
    g = np.zeros(2)
    for sd in (.45, .35, .28, .22, .18, .15, .15, .15):
        w = w0 * np.exp(-((c - g) ** 2).sum(1) / (2 * sd * sd))
        g = (c * w[:, None]).sum(0) / (w.sum() + 1e-9) if w.sum() > 5 else g
    return float(g[0]), float(g[1])


WHERE = (('top left', 'top', 'top right'), ('left', 'middle', 'right'), ('bottom left', 'bottom', 'bottom right'))


def where(x, y):
    """of a point of the 1920x1080 picture, in words"""
    return WHERE[min(2, int(y / 360))][min(2, int(x / 640))]


def glare(imgs, box=None):
    """light that takes the balls away. imgs: 1-8 BGR pictures 1920x1080 of a still camera, box (x0, y0, w, h): where balls fly and land, None = all
    -> dict(spots=[[x0, y0, x1, y1, how]...] px, biggest first, how 0..1 (1 = nothing can be seen there), share 0..1 of the box, say, cure, kind lens | mirror | behind | '', where).
    Only pixels, no state: the same pictures give the same answer"""
    small = [cv2.resize(i, (480, 270), interpolation=cv2.INTER_AREA) for i in imgs]
    a = small[0] if len(small) == 1 else np.median(np.stack(small), 0).astype('u1')
    top, low = a.max(2), a.min(2)
    hot = (top >= BURNT - 2).astype('u1')
    # nearly white all over and nothing stands out: haze. An ordinary white plate (about 190) isn't
    y = cv2.cvtColor(a, cv2.COLOR_BGR2GRAY)
    dark, bright = cv2.erode(y, np.ones((15, 15), 'u1')), cv2.dilate(y, np.ones((15, 15), 'u1'))
    pale = ((dark > 222) & (bright.astype('i2') - dark < 30)).astype('u1')
    lost = cv2.dilate(hot, np.ones((3, 3), 'u1')) | pale
    n, lab, st, mid = cv2.connectedComponentsWithStats(lost, connectivity=8)
    x0, y0, w, h = box or (0, 0, 1920, 1080)
    inside = np.zeros((270, 480), 'u1')
    cut(inside, (x0, y0, w, h))[:] = 1
    area = max(int(inside.sum()), 1)
    spots, best, share = [], None, 0
    count = np.bincount(lab.ravel(), minlength=n)
    core, within = np.bincount(lab.ravel(), hot.ravel(), n), np.bincount(lab.ravel(), inside.ravel(), n)
    for i in sorted(range(1, n), key=lambda i: (-within[i], -count[i], i)):
        if count[i] < 14 or core[i] < 4 and count[i] < 150:
            continue
        X, Y, bw, bh = (int(v) for v in st[i, :4])
        spots.append([4 * X, 4 * Y, 4 * (X + bw), 4 * (Y + bh), round(float(0.5 + 0.5 * core[i] / count[i]), 3)])
        share += int(within[i])
        if best is None and within[i] >= 20:
            best = i
    out = dict(spots=spots[:12], share=round(share / area, 5), say='', cure='', kind='', where='')
    # stray light in the lens lifts the black of a whole side of the picture
    black = cv2.resize(cv2.erode(low, np.ones((9, 9), 'u1')), (3, 3), interpolation=cv2.INTER_AREA)
    floor, side = float(np.quantile(low, 0.02)), np.unravel_index(int(black.argmax()), (3, 3))
    if floor > 62 or floor > 40 and black[side] > 120 and black[side] - float(black.min()) > 60:
        big = max(range(1, n), key=lambda i: core[i], default=0) if n > 1 else 0
        at = where(*(mid[big] * 4)) if big and core[big] > 60 else WHERE[side[0]][side[1]]
        out.update(kind='lens', where=at, say=f"Light shines into the camera from the {at}" if at != 'middle' else 'Light shines straight into the camera',
                   cure='Turn the laptop a little away from it, or shade the lens')
    elif best is not None and out['share'] >= 0.01:  # a small spot hides a ball for one picture: not worth a word
        at, part = where(*(mid[best] * 4)), within[best] / area
        big = part > 0.03 or count[best] > 2600
        if big:
            out.update(kind='behind', where=at, say=f'A bright window or lamp is behind the place where the balls fly ({at})', cure='Close the curtain or switch it off, or move the laptop until it is out of the picture')
        else:
            out.update(kind='mirror', where=at, say=f'A lamp mirrors where the balls fly ({at} of the picture)', cure='Move the laptop one step to the side')
    return out


class Meter:
    """exposure and gain from what the picture does. next(p95) -> settings to try, None when done; then .best, .why
    The gain's scale is the maker's secret, so it's searched: brighter with more gain is all that's assumed."""

    def __init__(self, gain=None, exposure=None, usual=USUAL, tries=14, band=(LOW, GOAL, HIGH), at=None):
        self.g, self.e, self.left, self.why = gain and dict(gain), exposure, tries, ''
        self.low, self.goal, self.high = band
        lo, hi = (exposure['min'], exposure['max']) if exposure else (0, 0)
        self.fast, self.slow = max(FASTEST, lo), min(SLOWEST, hi)
        self.at = dict(exposure=min(self.slow, max(self.fast, usual)) if exposure else None, gain=self._middle() if gain else None)
        if at:  # go on from here
            self.at = {k: at[k] for k in ('exposure', 'gain')}
        self.seen, self.been, self.best, self.score = {}, set(), None, 1e9

    def really(self, gain):
        """the camera took another gain than asked: its true end of the range"""
        if gain is not None and self.g and gain != self.at['gain']:
            self.g['max' if gain < self.at['gain'] else 'min'] = gain
            self.at['gain'] = gain

    def _middle(self):
        """a quarter up: most cameras are fine near the bottom, and noise grows with it"""
        return snap(self.g['min'] + (self.g['max'] - self.g['min']) / 4, self.g)

    def _rate(self, p95):
        """0 = perfect. Clipped is worse than dark: the plates' white is what the colours are measured from"""
        return max(0, p95 - self.high) * 3 + max(0, self.low - p95) + abs(p95 - self.goal) / 100

    def _stop(self, why):
        self.why, self.left = why, 0
        return None

    def next(self, p95):
        if self.left <= 0:
            return None
        self.left -= 1
        self.seen[(self.at['exposure'], self.at['gain'])] = p95
        s = self._rate(p95)
        if s < self.score:
            self.best, self.score = dict(self.at, p95=p95), s
        if self.low <= p95 <= self.high:
            return self._stop('good')
        if self.g:
            g = self._gain(p95)
            if g is not None:
                self.at['gain'] = g
                return dict(self.at)
        if self.e:
            e = self._exposure(p95)
            if e is not None:
                self.been.add(self.at['exposure'])
                self.at = dict(exposure=e, gain=self._start_gain(e, p95))
                return dict(self.at)
        p = self.best['p95']
        return self._stop('dark' if p < DARK else 'dim' if p < self.low - 10 else 'clipped' if p > self.high + 15 else 'good')  # a coarse gain lands beside the goal

    def _here(self):
        return {g: p for (e, g), p in self.seen.items() if e == self.at['exposure']}

    def _gain(self, p95):
        """next gain at this exposure, None when there's nothing between that could be better"""
        here, r = self._here(), self.g
        low = max((g for g, p in here.items() if p < self.low), default=None)
        high = min((g for g, p in here.items() if p > self.high), default=None)
        if low is None:
            return r['min'] if r['min'] not in here else None
        if high is None:
            if r['max'] in here:
                return None
            if len(here) >= 2:  # follow the slope in stops, but at least a third of what's left
                a, b = sorted(here)[-2:]
                slope = (math.log2(linear(here[b]) + 1e-4) - math.log2(linear(here[a]) + 1e-4)) / max(1, b - a)
                if slope > 0:
                    jump = (math.log2(linear(self.goal)) - math.log2(linear(here[b]) + 1e-4)) / slope
                    return self._new(b + max(jump, (r['max'] - b) / 3), here)
            return self._new((low + r['max']) / 2, here)
        if high <= low:  # not rising: a camera whose gain does nothing, or the light changed
            return None
        a, b = (math.log2(linear(here[g]) + 1e-4) for g in (low, high))
        k = (math.log2(linear(self.goal)) - a) / (b - a)
        return self._new(low + min(0.85, max(0.15, k)) * (high - low), here, low, high)

    def _new(self, g, here, low=None, high=None):
        g = snap(g, self.g)
        if g not in here:
            return g
        for d in (1, -1):
            n = g + d * self.g['step']
            if self.g['min'] <= n <= self.g['max'] and n not in here and (low is None or low < n < high):
                return n
        return None

    def _exposure(self, p95):
        e = self.at['exposure']
        if p95 > self.high:
            e -= 1
        elif p95 < DARK:
            e += 1
        else:
            return None  # dim but usable: noise is better than a longer streak
        return e if self.fast <= e <= self.slow and e not in self.been else None

    def _start_gain(self, e, p95):
        if not self.g:
            return None
        return self.g['min'] if p95 > self.high else self.g['max']


def step_ratio(a, b):
    """how much more light b has than a: median over the px that are neither black nor clipped in both. nan: nothing to compare"""
    a, b = np.asarray(a, float), np.asarray(b, float)
    ok = (a > 25) & (a < 235) & (b > 25) & (b < 235)
    return float(np.median(linear(b[ok]) / linear(a[ok]))) if ok.sum() > 200 else float('nan')


def drift(pictures, block=8):
    """largest change of light over the pictures in the part that moves least: 0.02 = 2 %. A frozen camera stays under it"""
    p = np.stack([linear(x) for x in pictures])
    n, h, w = p.shape
    p = p[:, :h // block * block, :w // block * block].reshape(n, h // block, block, w // block, block).mean((2, 4)).reshape(n, -1)
    m = p.mean(0)
    ok = (m > linear(40)) & (m < linear(225))
    if ok.sum() < 20:
        return float('nan')
    p = p[:, ok] / m[ok]
    quiet = p.std(0) <= np.quantile(p.std(0), 0.5)
    s = p[:, quiet].mean(1)
    return float(s.max() - s.min())


def usable(r, kind):
    """a range that can be meant, else None. Drivers send zeros, swapped ends, or exposure in some unit of their own (log2 s is negative)"""
    if not r or r['max'] <= r['min']:
        return None
    if kind == 'exposure' and (r['min'] >= 0 or r['max'] < FASTEST or r['min'] > SLOWEST):
        return None
    return r


class Settler:
    """the whole order of DESIGN 4 on a running camera. light() -> newest small luma picture or None, colour() -> the newest at 480x270 in BGR, wait(s) lets frames pass
    zone: convex pieces in px where balls fly and land. In ordinary light it ends where the plain meter ends; it only goes darker when that place is really burnt"""
    SAVE = (165, 140, 115)  # p95 to try when highlights burn: half a stop each, about 1.5 in all

    def __init__(self, ctl, light, wait, box=None, colour=None, zone=None, plates=None):
        self.ctl, self.light, self.wait, self.box, self.colour, self.zone, self.log = ctl, light, wait, box, colour or (lambda: None), zone, []
        self.lamps, self.lost, self.plates = None, None, plates  # lamps: mask at the small luma's size, lost: those no step can save; plates: white things of the HIVE, pieces in px

    def put(self, **want):
        got = apply(self.ctl, {k: v for k, v in want.items() if v is not None})
        self.log.append(got)
        return got

    def fresh(self, s=0.25):
        """a picture from after the change has gone through the camera and the queue"""
        self.wait(s)
        return self.light()

    def awake(self, most=4.0):
        """many cameras start black or run up slowly: wait until the picture stands"""
        last, t = None, 0.0
        while t < most:
            p, t = self.fresh(0.3), t + 0.3
            now = None if p is None else float(np.percentile(p, 90))
            if now is not None and now > 24 and last is not None and abs(now - last) < 5:
                return True
            last = now
        return False

    def run(self, first_s=1.4):
        out = self.put(**LOCK)
        z = self.ctl.read('zoom')
        if z and z['max'] > z['min'] and z['value'] != z['min']:
            out |= self.put(zoom=z['min'])
        out |= self.put(exposure='auto', white_balance='auto')
        self.wait(first_s)
        self.awake()
        out |= self.put(white_balance='lock', focus='lock')
        out |= self.meter()
        if out['metered']['why'] != 'no picture':
            out['white'] = self.white()
            if out['white'].get('from') != out['white'].get('value') and out['metered']['why'] != 'refused':
                out |= self.spare(out['metered'])
        return out

    def _level(self, luma):
        return level(luma, self.box, self.lamps)[0]

    def _loop(self, m, got):
        """lets a Meter have its way -> what was read back; m.best has the answer"""
        got |= self.put(**m.at)
        while True:
            m.really((got.get('gain') or {}).get('value'))
            luma = self.fresh()
            if luma is None:
                return None
            want = m.next(self._level(luma))
            if want is None:
                break
            got |= self.put(**want)
        got |= self.put(**{k: v for k, v in m.best.items() if k != 'p95'})
        return got

    def meter(self):
        """also between bursts, when the light has changed"""
        g, e = usable(self.ctl.read('gain'), 'gain'), usable(self.ctl.read('exposure'), 'exposure')
        m = Meter(g, e)
        got = self.put(**m.at)
        refused = [k for k, r in got.items() if not r['ok']]
        if e is None or 'exposure' in refused:
            self.put(exposure='auto')
            luma = self.fresh(1.0)
            return got | {'metered': dict(why='refused', refused=refused or ['exposure'], p95=level(luma, self.box)[0] if luma is not None else float('nan'))}
        if refused and got['gain']['value'] is None:
            m = Meter(None, e)
        if self._loop(m, got) is None:
            return got | {'metered': dict(why='no picture')}
        tries = len(m.seen)
        share = 0.0
        for _ in range(3):
            now = self._find_lamps(m.best)
            if abs(now - share) < 0.02:
                break
            share = now  # they had a say in what's bright: again without them, and another look, a room that was black shows more now
            m = Meter(g if m.g else None, e)
            if self._loop(m, got) is None:
                return got | {'metered': dict(why='no picture')}
            tries += len(m.seen)
        dead = [p for (x, _), p in m.seen.items() if x == m.best['exposure']]
        found = dict(why=m.why, tries=tries, **m.best)
        if m.g and len(dead) > 2 and max(dead) - min(dead) < 3 and max(dead) < 240:
            found['gain_dead'] = True
        return got | self.spare(found)

    def _find_lamps(self, best):
        """one look 3 stops darker tells a lamp from a white plate -> share of the box they take"""
        self.lamps = self.lost = None
        e, r = best['exposure'], usable(self.ctl.read('exposure'), 'exposure')
        if e is None or not r or r['max'] - r['min'] < 3:
            return 0.0
        dark = max(r['min'], e - 3)
        self.put(exposure=dark + 3)
        a = self.fresh()
        self.put(exposure=dark)
        b = self.fresh()
        self.put(exposure=e)
        self.fresh()
        if a is None or b is None or not 5 < step_ratio(b, a) < 13 and float(np.median(b)) > 0.7 * float(np.median(a)) > 14:
            return 0.0  # exposure does nothing here
        light = np.where(a < 235, linear(a), np.maximum(linear(a), 8 * linear(b)))
        self.lamps, hard = lamps_in(light, self.box), lamps_in(light, self.box, SAVED)
        soft = self.lamps & ~hard  # a broad mirror image, not quite a lamp: worth a dark picture only if it covers a real part of the balls' place
        self.lost = hard if max(float(soft[z].mean()) for z in zone_mask(soft.shape, self.box, self.zone)) > 0.05 else self.lamps
        return float(cut(self.lamps, self.box).mean())

    def _burnt(self):
        c = self.colour()
        if c is None:
            return 0.0
        k = None if self.lost is None else cv2.dilate(self.lost.astype('u1'), np.ones((3, 3), 'u1'))
        return burnt(c, zone_mask(c.shape, self.box, self.zone), None if k is None else cv2.resize(k, (c.shape[1], c.shape[0]), interpolation=cv2.INTER_NEAREST) > 0)

    def spare(self, found):
        """highlights first: while more than 1 % of the balls' place is burnt and less light helps, half a stop less. A dark picture is a smaller harm than a burnt one"""
        was = now = self._burnt()
        found, start = dict(found), dict(found)
        if now > 0.01 and found.get('exposure') is not None and found['p95'] > self.SAVE[-1]:
            g, e = usable(self.ctl.read('gain'), 'gain'), usable(self.ctl.read('exposure'), 'exposure')
            at = found
            for goal in self.SAVE:
                if goal > found['p95'] - 8:
                    continue
                m = Meter(g if found.get('gain') is not None else None, e, band=(goal - 9, goal, goal + 9), at=at, tries=7)
                if self._loop(m, {}) is None:
                    break
                self.fresh(0.1)
                then = self._burnt()
                if then > 0.8 * now and goal != self.SAVE[-1]:  # a strong mirror image goes at the last step only; what no step saves isn't counted
                    at = m.best
                    continue
                if then > 0.8 * now:  # it doesn't help: that light is far too strong
                    self.put(exposure=found['exposure'], gain=found.get('gain'))
                    self.fresh()
                    break
                now, found = then, found | m.best
                at = found
                if now <= 0.01:
                    break
        if found['p95'] != start['p95']:
            found.setdefault('spared', start['p95'])
        return {'metered': found | dict(burnt=round(now, 4), burnt_before=max(round(was, 4), found.get('burnt_before', 0.0)))}

    def off_white(self):
        """ln(red / blue) of what should be white, and whether that came from the HIVE's own plates"""
        c = self.colour()
        if c is None:
            return float('nan'), False
        if self.plates:
            m = np.any(zone_mask(c.shape, None, self.plates), 0) & (c.max(2) < 240) & (c.min(2) > 14)
            if 60 <= m.sum() < 0.2 * m.size:
                x = linear(c[m].astype(float))
                return float(np.median(np.log(x[:, 2] / x[:, 0]))), True
        a, b = cast(c, zone_mask(c.shape, self.box)[0] if self.box else None)
        return a - b, False

    def white(self, tries=5):
        """the white balance that makes the HIVE's white plates white, starting from what the camera chose by itself. Without a pose the room's grey things
        stand in; those are only good to 0.23 (rendered rooms, against the plates), so then only a clear mistake is put right"""
        r, off = usable(self.ctl.read('white_balance'), 'white_balance'), self.off_white
        now, sure = off()
        out = dict(plates=sure, off=round(now, 3) if now == now else None, value=r and r['value'], ok=False)
        out['from'] = out['value']
        if not r or r['auto'] or now != now:
            return out | dict(why='not there' if not r else 'refused' if r['auto'] else 'nothing grey to see')
        if abs(now) < (0.12 if sure else 0.35):
            return out | dict(ok=True, why='right already')
        seen = {r['value']: now}
        for _ in range(tries):
            k = min(seen, key=lambda k: abs(seen[k]))
            hi, lo = [q for q in seen if seen[q] < 0], [q for q in seen if seen[q] > 0]  # too blue: ask for more kelvin; too red: for less
            if hi and lo:
                a, b = max(hi), min(lo)
                want = a + (b - a) * seen[a] / (seen[a] - seen[b]) if a != b else k
            else:
                want = 1e6 / min(1e6 / r['min'], max(1e6 / r['max'], 1e6 / k + 250 * seen[k]))  # about 250 mired per ln unit of red against blue
            if not sure:  # never far from the camera's own choice on the word of a coloured room
                want = 1e6 / min(1e6 / out['from'] + 120, max(1e6 / out['from'] - 120, 1e6 / want))
            want = snap(want, r)
            if want in seen:
                break
            if not self.put(white_balance=want)['white_balance']['ok']:
                break
            self.fresh(0.35)
            v = off()[0]
            if v != v:
                break
            if abs(v - now) < 0.02 and abs(want / out['from'] - 1) > 0.1 and len(seen) == 1:
                self.put(white_balance=out['from'])
                return out | dict(why='does nothing')
            seen[want] = v
            if abs(v) < 0.05:
                break
        k = min(seen, key=lambda k: abs(seen[k]))
        got = self.put(white_balance=k)['white_balance']
        self.fresh(0.35)
        return out | dict(value=got['value'], ok=bool(got['ok']), why='set', off_after=round(seen[k], 3))

    def step(self):
        """does exposure do what it says? One step must change the light 1.6-2.5x. nan: can't be seen here"""
        r = usable(self.ctl.read('exposure'), 'exposure')
        if not r or r['auto'] or r['value'] - 1 < r['min']:
            return float('nan')
        a, by = self.fresh(), -1
        if a is not None and np.percentile(a, 95) < 110 and r['value'] + 2 <= r['max']:
            by = 2  # in the dark the noise hides a step down: go up, where there is something to see
        self.put(exposure=r['value'] + by)
        b = self.fresh()
        self.put(exposure=r['value'])
        self.fresh()
        if a is None or b is None:
            return float('nan')
        if by < 0:
            return step_ratio(b, a)
        k = step_ratio(cv2.blur(a, (5, 5)), cv2.blur(b, (5, 5)))
        return float('nan') if 1.25 < k < 3 else math.sqrt(k)  # between dead (1) and right (4) it's the noise that speaks

    def prove(self, still_s=10.0):
        """step, and a still patch must hold within 2 %"""
        out = dict(step=self.step(), drift=float('nan'))
        pics = [p for p in (self.fresh(still_s / 10) for _ in range(10)) if p is not None]
        if len(pics) > 3:
            out['drift'] = drift(pics)
        out['step_ok'], out['drift_ok'] = 1.6 <= out['step'] <= 2.5, out['drift'] < 0.02
        return out

