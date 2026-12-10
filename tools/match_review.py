"""Match livestream review (MATCH_REVIEW.md). Videos, overlay OCR, match split, our robot from our own logs, timelines.

python -I tools/match_review.py new NAME VIDEO [VIDEO...] [--team N]       start a review (one folder per event)
python -I tools/match_review.py sheet NAME T0 T1 [--every S] [--video K] [--roi x,y,w,h]   contact sheet to look at
python -I tools/match_review.py audio NAME [--video K]                     loudness + horn/buzzer candidates (match edges)
python -I tools/match_review.py overlay NAME --timer R --red R --blue R    overlay boxes (fractions x,y,w,h of the frame)
python -I tools/match_review.py glyphs NAME T                              show the overlay crops' digit pieces at T
python -I tools/match_review.py teach NAME T timer=230 red=12 blue=4       label those pieces (digits only, no colon)
python -I tools/match_review.py read NAME [--fps F] [--video K]            OCR the overlay -> overlay-K.csv
python -I tools/match_review.py matches NAME [--auto 30] [--teleop 120]    split into matches (timer 2:30->2:00 AUTO, 2:00->0 TELEOP)
python -I tools/match_review.py match NAME K [--auto-start T] [--teleop-start T] [--auto-run RUN] [--teleop-run RUN] [--auto-lag S] [--teleop-lag S] [--alliance red|blue]
python -I tools/match_review.py field NAME K --corners "x,y;x,y;x,y;x,y"   pixel corners of field (0,0) (144,0) (144,144) (0,144)
python -I tools/match_review.py track NAME K [--every S]                   our logged pose drawn on the video (is it us? synced?)
python -I tools/match_review.py follow NAME K T --box x,y,w,h [--to T] [--label L]      track any robot (no log) -> field path
python -I tools/match_review.py timeline NAME K                            score changes + our log events -> timeline.md
python -I tools/match_review.py scout NAME EVENT [--season 2026]           FTCScout: every match (start times, scores, teams) + team stats
"""
import argparse
import csv
import json
import os
import subprocess
import sys
import urllib.request

import cv2
import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import robot_log  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REVIEWS = os.path.join(ROOT, 'tuning-data', 'match-reviews')
FIELD = 144.0
GLYPH = (16, 24)


def folder(name):
    return os.path.join(REVIEWS, name)


def load(name):
    path = os.path.join(folder(name), 'review.json')
    if not os.path.isfile(path):
        sys.exit('no review %r: run new first' % name)
    with open(path, encoding='utf-8') as f:
        return json.load(f)


def save(name, r):
    os.makedirs(folder(name), exist_ok=True)
    tmp = os.path.join(folder(name), 'review.json.tmp')
    with open(tmp, 'w', encoding='utf-8') as f:
        json.dump(r, f, indent=2)
    os.replace(tmp, os.path.join(folder(name), 'review.json'))


def box(text):
    v = [float(x) for x in text.split(',')]
    if len(v) != 4:
        sys.exit('box needs x,y,w,h')
    return v


def video(r, k):
    if not 0 <= k < len(r['videos']):
        sys.exit('no video %d' % k)
    return r['videos'][k]


def match(r, k):
    m = r['matches'].get(str(k))
    if m is None:
        sys.exit('no match %s (matches / match)' % k)
    return m


def probe(path):
    out = subprocess.run(['ffprobe', '-v', 'error', '-print_format', 'json', '-show_format', '-show_streams', path], capture_output=True, text=True)
    if out.returncode != 0:
        sys.exit('ffprobe: ' + out.stderr.strip())
    info = json.loads(out.stdout)
    v = next(s for s in info['streams'] if s.get('codec_type') == 'video')
    rate = v.get('avg_frame_rate', '30/1').split('/')
    return {'path': os.path.abspath(path), 'width': int(v['width']), 'height': int(v['height']),
            'fps': float(rate[0]) / max(1.0, float(rate[1])), 'duration': float(info['format'].get('duration', 0)),
            'audio': any(s.get('codec_type') == 'audio' for s in info['streams'])}


def frame_at(cap, t):
    cap.set(cv2.CAP_PROP_POS_MSEC, t * 1000.0)
    ok, im = cap.read()
    return im if ok else None


def crop(im, b):
    h, w = im.shape[:2]
    x, y, bw, bh = int(b[0] * w), int(b[1] * h), max(1, int(b[2] * w)), max(1, int(b[3] * h))
    return im[y:y + bh, x:x + bw]


def tile(images, labels, cols, path, width=480):
    cells = []
    for im, text in zip(images, labels):
        if im is None:
            im = np.zeros((270, 480, 3), np.uint8)
        s = width / im.shape[1]
        im = cv2.resize(im, (width, max(1, int(im.shape[0] * s))))
        cv2.rectangle(im, (0, 0), (width, 22), (0, 0, 0), -1)
        cv2.putText(im, text, (4, 16), cv2.FONT_HERSHEY_SIMPLEX, 0.5, (255, 255, 255), 1)
        cells.append(im)
    h = max(c.shape[0] for c in cells)
    cells = [np.pad(c, ((0, h - c.shape[0]), (0, 0), (0, 0))) for c in cells]
    while len(cells) % cols:
        cells.append(np.zeros_like(cells[0]))
    grid = [np.hstack(cells[i:i + cols]) for i in range(0, len(cells), cols)]
    cv2.imwrite(path, np.vstack(grid))
    return path


def rows(path):
    with open(path, newline='') as f:
        return list(csv.DictReader(f))


# ---------- looking ----------

def cmd_new(a):
    r = {'team': a.team, 'videos': [probe(p) for p in a.videos], 'overlay': {}, 'matches': {}}
    save(a.name, r)
    for k, v in enumerate(r['videos']):
        print('video %d: %dx%d %.1f fps %.0f s audio=%s' % (k, v['width'], v['height'], v['fps'], v['duration'], v['audio']))


def cmd_sheet(a):
    r = load(a.name)
    v = video(r, a.video)
    cap = cv2.VideoCapture(v['path'])
    times = list(np.arange(a.t0, a.t1 + 1e-6, a.every))[:48]
    ims = [frame_at(cap, t) for t in times]
    if a.roi:
        ims = [crop(im, box(a.roi)) if im is not None else None for im in ims]
    print(tile(ims, ['v%d %.1fs' % (a.video, t) for t in times], 4, os.path.join(folder(a.name), 'sheet-%d-%.0f.png' % (a.video, a.t0))))


def cmd_audio(a):
    r = load(a.name)
    v = video(r, a.video)
    rate = 8000
    raw = subprocess.run(['ffmpeg', '-v', 'error', '-i', v['path'], '-vn', '-ac', '1', '-ar', str(rate), '-f', 's16le', '-'], capture_output=True).stdout
    x = np.frombuffer(raw, np.int16).astype(np.float32) / 32768.0
    hop = rate // 10
    n = len(x) // hop
    if n == 0:
        sys.exit('no audio')
    rms = np.sqrt((x[:n * hop].reshape(n, hop) ** 2).mean(axis=1) + 1e-12)
    db = 20 * np.log10(rms)
    base = np.array([np.median(db[max(0, i - 100):i + 1]) for i in range(n)])
    loud = db - base > 12
    out = []
    i = 0
    while i < n:
        if loud[i]:
            j = i
            while j < n and loud[j]:
                j += 1
            if j - i >= 5:
                out.append((i / 10.0, (j - i) / 10.0, float(db[i:j].max() - base[i])))
            i = j
        else:
            i += 1
    path = os.path.join(folder(a.name), 'audio-%d.csv' % a.video)
    with open(path, 'w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['t', 'seconds', 'db_over'])
        w.writerows(['%.1f' % t, '%.1f' % s, '%.1f' % d] for t, s, d in out)
    print('%d loud sustained sounds (horn/buzzer candidates) -> %s' % (len(out), path))
    for t, s, d in out[:40]:
        print('  %8.1f s  %.1f s long  +%.0f dB' % (t, s, d))


# ---------- overlay OCR ----------

def pieces(im):
    g = cv2.cvtColor(im, cv2.COLOR_BGR2GRAY) if im.ndim == 3 else im
    g = cv2.resize(g, (max(1, g.shape[1] * 3), max(1, g.shape[0] * 3)), interpolation=cv2.INTER_CUBIC)
    _, b = cv2.threshold(g, 0, 255, cv2.THRESH_BINARY + cv2.THRESH_OTSU)
    if b.mean() > 127:
        b = 255 - b
    _, _, stats, _ = cv2.connectedComponentsWithStats(b)
    h = b.shape[0]
    comps = sorted((s for s in stats[1:] if 0.4 * h <= s[3] <= 0.98 * h and s[2] <= 1.2 * s[3]), key=lambda s: s[0])
    out = []
    for x, y, w, hh, _ in comps:
        p = cv2.resize(b[y:y + hh, x:x + w], GLYPH, interpolation=cv2.INTER_AREA).astype(np.float32)
        out.append((p - p.mean()) / (p.std() + 1e-6))
    return out


def templates_path(name):
    return os.path.join(folder(name), 'glyphs.npz')


def load_templates(name):
    p = templates_path(name)
    if not os.path.isfile(p):
        return {}
    d = np.load(p)
    return {k: d[k] for k in d.files}


def read_box(im, tmpl):
    text, conf = '', 1.0
    for p in pieces(im):
        best, score = '?', -1.0
        for ch, stack in tmpl.items():
            s = float((stack * p).mean(axis=(1, 2)).max())
            if s > score:
                best, score = ch, s
        text += best
        conf = min(conf, score)
    return text, conf if text else 0.0


def cmd_overlay(a):
    r = load(a.name)
    r['overlay'] = {'timer': box(a.timer), 'red': box(a.red), 'blue': box(a.blue)}
    save(a.name, r)
    print('overlay boxes saved; next: glyphs %s T, then teach' % a.name)


def cmd_glyphs(a):
    r = load(a.name)
    im = frame_at(cv2.VideoCapture(video(r, a.video)['path']), a.t)
    if im is None:
        sys.exit('no frame at %.1f' % a.t)
    crops, labels = [], []
    for key, b in r['overlay'].items():
        c = crop(im, b)
        crops.append(c)
        labels.append('%s: %d pieces' % (key, len(pieces(c))))
    print(tile(crops, labels, 1, os.path.join(folder(a.name), 'glyphs-%.0f.png' % a.t), width=360))
    print('\n'.join(labels))


def cmd_teach(a):
    r = load(a.name)
    im = frame_at(cv2.VideoCapture(video(r, a.video)['path']), a.t)
    tmpl = {k: list(v) for k, v in load_templates(a.name).items()}
    for item in a.labels:
        key, value = item.split('=')
        ps = pieces(crop(im, r['overlay'][key]))
        if len(ps) != len(value):
            sys.exit('%s has %d pieces, label %r has %d: adjust the box or pick another frame' % (key, len(ps), value, len(value)))
        for ch, p in zip(value, ps):
            tmpl.setdefault(ch, []).append(p)
    np.savez(templates_path(a.name), **{k: np.stack(v) for k, v in tmpl.items()})
    print('glyphs known: ' + ' '.join('%s x%d' % (k, len(v)) for k, v in sorted(tmpl.items())))


def timer_seconds(text):
    if not text or '?' in text:
        return None
    if len(text) <= 2:
        return int(text)
    return int(text[:-2]) * 60 + int(text[-2:])


def cmd_read(a):
    r = load(a.name)
    tmpl = load_templates(a.name)
    if not tmpl:
        sys.exit('teach some glyphs first')
    v = video(r, a.video)
    cap = cv2.VideoCapture(v['path'])
    path = os.path.join(folder(a.name), 'overlay-%d.csv' % a.video)
    t = 0.0
    with open(path, 'w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['t', 'timer_s', 'red', 'blue', 'conf'])
        while t < v['duration']:
            im = frame_at(cap, t)
            if im is not None:
                tt, c1 = read_box(crop(im, r['overlay']['timer']), tmpl)
                rs, c2 = read_box(crop(im, r['overlay']['red']), tmpl)
                bs, c3 = read_box(crop(im, r['overlay']['blue']), tmpl)
                sec = timer_seconds(tt)
                good = lambda s: s and '?' not in s
                w.writerow(['%.2f' % t, '' if sec is None else sec, rs if good(rs) else '', bs if good(bs) else '', '%.2f' % min(c1, c2, c3)])
            t += 1.0 / a.fps
    print('-> ' + path + '  (low conf rows: teach more glyphs from those times)')


# ---------- matches ----------

def clusters(points, gap):
    out, cur = [], []
    for t, v in points:
        if cur and t - cur[-1][0] > gap:
            out.append(cur)
            cur = []
        cur.append((t, v))
    return out + ([cur] if cur else [])


def plausible(data):
    return [data[k] for k in range(len(data)) if any(abs(data[k][1] - data[n][1]) <= 2 and abs(data[k][0] - data[n][0]) <= 4
                                                     for n in (k - 1, k + 1) if 0 <= n < len(data))]


def cmd_matches(a):
    r = load(a.name)
    data = plausible([(float(x['t']), int(x['timer_s'])) for x in rows(os.path.join(folder(a.name), 'overlay-%d.csv' % a.video))
                      if x['timer_s'] and float(x['conf']) > a.min_conf])
    auto_top, tele_top = a.teleop + a.auto, a.teleop
    autos = clusters([(t, v) for t, v in data if tele_top < v < auto_top], 60)
    found = 0
    for c in autos:
        if len(c) < 3:
            continue
        auto_start = float(np.median([t - (auto_top - v) for t, v in c])) - 0.5
        window = [(t, v) for t, v in data if auto_start + a.auto <= t <= auto_start + a.auto + 30 + a.teleop and 0 < v < tele_top]
        m = {'video': a.video, 'auto_start': round(auto_start, 2)}
        if len(window) >= 3:
            m['teleop_start'] = round(float(np.median([t - (tele_top - v) for t, v in window])) - 0.5, 2)
            m['end'] = round(m['teleop_start'] + a.teleop, 2)
        old = next((k for k, x in r['matches'].items() if abs(x.get('auto_start', -999) - m['auto_start']) < 20 and x.get('video') == a.video), None)
        key = old or str(len(r['matches']) + 1)
        r['matches'].setdefault(key, {}).update(m)
        found += 1
        print('match %s: AUTO from video %.1f s%s' % (key, m['auto_start'], ', TELEOP from %.1f s' % m['teleop_start'] if 'teleop_start' in m else ', no TELEOP found'))
    save(a.name, r)
    print('%d matches (timer %d:%02d -> %d:%02d AUTO, TELEOP %d s). Check each with sheet; tag ours with match --alliance/--label.'
          % (found, auto_top // 60, auto_top % 60, tele_top // 60, tele_top % 60, a.teleop))


def cmd_match(a):
    r = load(a.name)
    m = r['matches'].setdefault(str(a.k), {})
    for key in ('video', 'auto_start', 'teleop_start', 'end', 'auto_run', 'teleop_run', 'auto_lag', 'teleop_lag', 'alliance', 'label'):
        value = getattr(a, key)
        if value is not None:
            m[key] = value
    save(a.name, r)
    print('match %s: %s' % (a.k, m))


# ---------- field and robots ----------

def homography(m):
    if 'corners' not in m:
        sys.exit('set the field corners first (field NAME K --corners ...)')
    src = np.float32([[0, 0], [FIELD, 0], [FIELD, FIELD], [0, FIELD]])
    return cv2.getPerspectiveTransform(src, np.float32(m['corners']))


def to_pixels(H, x, y):
    p = H @ np.array([x, y, 1.0])
    return p[0] / p[2], p[1] / p[2]


def cmd_field(a):
    r = load(a.name)
    pts = [[float(v) for v in c.split(',')] for c in a.corners.split(';')]
    if len(pts) != 4:
        sys.exit('4 corners: field (0,0) (144,0) (144,144) (0,144), FieldConstants frame')
    match(r, a.k)['corners'] = pts
    save(a.name, r)
    print('field set for match %s; check the grid with track or follow' % a.k)


def draw_grid(im, H):
    for i in range(0, 145, 24):
        for p, q in (((i, 0), (i, 144)), ((0, i), (144, i))):
            cv2.line(im, tuple(int(v) for v in to_pixels(H, *p)), tuple(int(v) for v in to_pixels(H, *q)), (0, 255, 255), 1)


def auto_zero(run):
    return next((e[0] for e in run.events() if e[1] == 'auto' and e[2].startswith('START')), 0.0)


def log_poses(run_name, is_auto):
    run = robot_log.Run(robot_log.find(run_name))
    t = np.array(run.col('time.t'))
    zero = auto_zero(run) if is_auto else 0.0
    return t - zero, np.array(run.col('pose.x')), np.array(run.col('pose.y')), np.array(run.col('pose.heading')), run.meta().get('alliance', '')


def cmd_track(a):
    r = load(a.name)
    m = match(r, a.k)
    H = homography(m)
    cap = cv2.VideoCapture(video(r, m['video'])['path'])
    parts = []
    if m.get('auto_run'):
        parts.append(('auto', m['auto_start'] + m.get('auto_lag', 0.0), log_poses(m['auto_run'], True)))
    if m.get('teleop_run'):
        if 'teleop_start' not in m:
            sys.exit('match has no teleop_start')
        parts.append(('teleop', m['teleop_start'] + m.get('teleop_lag', 0.0), log_poses(m['teleop_run'], False)))
    if not parts:
        sys.exit('set --auto-run / --teleop-run on the match (robot_log.py list)')
    ims, labels, out = [], [], []
    for period, v0, (t, x, y, hdg, alliance) in parts:
        for ts in np.arange(0, t[-1], a.every):
            i = int(np.searchsorted(t, ts))
            if i >= len(t) or x[i] != x[i]:
                continue
            vt = v0 + ts
            im = frame_at(cap, vt)
            if im is None:
                continue
            px, py = to_pixels(H, x[i], y[i])
            hx, hy = to_pixels(H, x[i] + 9 * np.cos(np.radians(hdg[i])), y[i] + 9 * np.sin(np.radians(hdg[i])))
            draw_grid(im, H)
            cv2.circle(im, (int(px), int(py)), 18, (0, 0, 255), 3)
            cv2.line(im, (int(px), int(py)), (int(hx), int(hy)), (0, 0, 255), 3)
            ims.append(im)
            labels.append('%s %.0fs (v %.1f) log (%.0f,%.0f) %s' % (period, ts, vt, x[i], y[i], alliance))
            out.append([period, '%.2f' % ts, '%.2f' % vt, '%.1f' % x[i], '%.1f' % y[i], '%.0f' % px, '%.0f' % py])
    base = os.path.join(folder(a.name), 'match%s-track' % a.k)
    with open(base + '.csv', 'w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['period', 't_match', 't_video', 'x', 'y', 'px', 'py'])
        w.writerows(out)
    for p in range(0, len(ims), 12):
        print(tile(ims[p:p + 12], labels[p:p + 12], 3, '%s-%02d.png' % (base, p // 12)))
    print('red circle = where our log says we are. On our robot = synced and ours; off = sync, field corners, or odometry drift')


def cmd_follow(a):
    r = load(a.name)
    m = match(r, a.k)
    Hinv = np.linalg.inv(homography(m))
    cap = cv2.VideoCapture(video(r, m['video'])['path'])
    im = frame_at(cap, a.t)
    if im is None:
        sys.exit('no frame at %.1f' % a.t)
    tracker = cv2.TrackerMIL_create()
    tracker.init(im, tuple(int(v) for v in box(a.box)))
    end = a.to if a.to is not None else m.get('end', a.t + 30)
    path = os.path.join(folder(a.name), 'match%s-follow-%s.csv' % (a.k, a.label))
    ims, labels = [], []
    t, n = a.t, 0
    with open(path, 'w', newline='') as f:
        w = csv.writer(f)
        w.writerow(['t_video', 'x', 'y', 'ok'])
        while t <= end:
            im = frame_at(cap, t)
            if im is None:
                break
            ok, bb = tracker.update(im)
            if ok:
                p = Hinv @ np.array([bb[0] + bb[2] / 2.0, bb[1] + bb[3], 1.0])
                w.writerow(['%.2f' % t, '%.1f' % (p[0] / p[2]), '%.1f' % (p[1] / p[2]), 1])
                cv2.rectangle(im, (int(bb[0]), int(bb[1])), (int(bb[0] + bb[2]), int(bb[1] + bb[3])), (255, 0, 255), 3)
            else:
                w.writerow(['%.2f' % t, '', '', 0])
            if len(ims) < 24 and n % max(1, int(5 * a.fps)) == 0:
                ims.append(im)
                labels.append('%s %.1f %s' % (a.label, t, 'ok' if ok else 'LOST'))
            t += 1.0 / a.fps
            n += 1
    print(path)
    if ims:
        print(tile(ims, labels, 4, path.replace('.csv', '.png')))
    print('box bottom-center -> field inches; a tall robot leans away from the camera, so trust it to ~half a robot')


def cmd_timeline(a):
    r = load(a.name)
    m = match(r, a.k)
    v0, end = m['auto_start'], m.get('end', m['auto_start'] + 160)
    lines = ['# Match %s timeline' % a.k, '', 'Match time from AUTO start. Score changes from the overlay; our events from the logs.', '']
    p = os.path.join(folder(a.name), 'overlay-%d.csv' % m['video'])
    if os.path.isfile(p):
        last, seen = {'red': None, 'blue': None}, {'red': None, 'blue': None}
        for x in rows(p):
            t = float(x['t'])
            if not v0 - 2 <= t <= end + 10 or float(x['conf']) < 0.5:
                continue
            for side in ('red', 'blue'):
                if not x[side]:
                    continue
                s = int(x[side])
                if seen[side] is None or seen[side][0] != s:
                    seen[side] = [s, t, 0]
                seen[side][2] += 1
                if seen[side][2] == 3 and s != last[side]:
                    if last[side] is not None:
                        lines.append('- %6.1f s  %s %+d -> %d' % (seen[side][1] - v0, side.upper(), s - last[side], s))
                    last[side] = s
        lines.append('- end (overlay, before penalties are posted): red %s, blue %s' % (last['red'], last['blue']))
    for key, label in (('auto_run', 'auto'), ('teleop_run', 'teleop')):
        if m.get(key):
            run = robot_log.Run(robot_log.find(m[key]))
            zero = auto_zero(run) if label == 'auto' else 0.0
            offset = m.get('auto_lag', 0.0) if label == 'auto' else m.get('teleop_start', v0) - v0 + m.get('teleop_lag', 0.0)
            lines += ['', '## Our %s log (%s)' % (label, m[key])]
            for t, src, what, val in run.events():
                if src != 'blaze':
                    lines.append('- %6.1f s  %s %s%s' % (t - zero + offset, src, what, '' if val in ('', 'NaN') else ' ' + val))
    path = os.path.join(folder(a.name), 'match%s-timeline.md' % a.k)
    with open(path, 'w', encoding='utf-8') as f:
        f.write('\n'.join(lines) + '\n')
    print(path)


def fetch(url):
    req = urllib.request.Request(url, headers={'User-Agent': 'ftc-match-review'})
    with urllib.request.urlopen(req, timeout=30) as f:
        return json.loads(f.read().decode('utf-8'))


def cmd_scout(a):
    r = load(a.name)
    base = 'https://api.ftcscout.org/rest/v1/events/%d/%s' % (a.season, a.event)
    matches, teams = fetch(base + '/matches'), fetch(base + '/teams')
    with open(os.path.join(folder(a.name), 'scout-matches.json'), 'w', encoding='utf-8') as f:
        json.dump(matches, f, indent=1)
    with open(os.path.join(folder(a.name), 'scout-teams.json'), 'w', encoding='utf-8') as f:
        json.dump(teams, f, indent=1)
    r['event'] = {'season': a.season, 'code': a.event}
    save(a.name, r)
    ours = [m for m in matches if any(t.get('teamNumber') == r.get('team') for t in m.get('teams', []))]
    print('%d matches, %d teams saved; ours (team %s): %d' % (len(matches), len(teams), r.get('team'), len(ours)))
    for m in ours:
        side = next((t.get('alliance') for t in m['teams'] if t.get('teamNumber') == r.get('team')), '?')
        print('  %s %s  %s  start %s' % (m.get('tournamentLevel'), m.get('matchNum'), side, m.get('actualStartTime')))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    s = p.add_subparsers(dest='cmd', required=True)
    c = s.add_parser('new'); c.add_argument('name'); c.add_argument('videos', nargs='+'); c.add_argument('--team', type=int)
    c = s.add_parser('sheet'); c.add_argument('name'); c.add_argument('t0', type=float); c.add_argument('t1', type=float)
    c.add_argument('--every', type=float, default=5); c.add_argument('--video', type=int, default=0); c.add_argument('--roi')
    c = s.add_parser('audio'); c.add_argument('name'); c.add_argument('--video', type=int, default=0)
    c = s.add_parser('overlay'); c.add_argument('name'); c.add_argument('--timer', required=True); c.add_argument('--red', required=True); c.add_argument('--blue', required=True)
    c = s.add_parser('glyphs'); c.add_argument('name'); c.add_argument('t', type=float); c.add_argument('--video', type=int, default=0)
    c = s.add_parser('teach'); c.add_argument('name'); c.add_argument('t', type=float); c.add_argument('labels', nargs='+'); c.add_argument('--video', type=int, default=0)
    c = s.add_parser('read'); c.add_argument('name'); c.add_argument('--fps', type=float, default=1); c.add_argument('--video', type=int, default=0)
    c = s.add_parser('matches'); c.add_argument('name'); c.add_argument('--video', type=int, default=0)
    c.add_argument('--auto', type=int, default=30); c.add_argument('--teleop', type=int, default=120); c.add_argument('--min-conf', type=float, default=0.5)
    c = s.add_parser('match'); c.add_argument('name'); c.add_argument('k', type=int); c.add_argument('--video', type=int)
    c.add_argument('--auto-start', type=float); c.add_argument('--teleop-start', type=float); c.add_argument('--end', type=float)
    c.add_argument('--auto-run'); c.add_argument('--teleop-run'); c.add_argument('--alliance'); c.add_argument('--label')
    c.add_argument('--auto-lag', type=float); c.add_argument('--teleop-lag', type=float)
    c = s.add_parser('field'); c.add_argument('name'); c.add_argument('k', type=int); c.add_argument('--corners', required=True)
    c = s.add_parser('track'); c.add_argument('name'); c.add_argument('k', type=int); c.add_argument('--every', type=float, default=3)
    c = s.add_parser('follow'); c.add_argument('name'); c.add_argument('k', type=int); c.add_argument('t', type=float); c.add_argument('--box', required=True)
    c.add_argument('--to', type=float); c.add_argument('--fps', type=float, default=5); c.add_argument('--label', default='robot')
    c = s.add_parser('timeline'); c.add_argument('name'); c.add_argument('k', type=int)
    c = s.add_parser('scout'); c.add_argument('name'); c.add_argument('event'); c.add_argument('--season', type=int, default=2026)
    a = p.parse_args()
    globals()['cmd_' + a.cmd](a)


if __name__ == '__main__':
    main()
