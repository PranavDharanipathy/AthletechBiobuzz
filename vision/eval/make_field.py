"""data/field/hive.json (FIRST's CAD) -> shotcam/field.json, the small tracked copy the program uses."""
import json
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parents[1]
src = json.loads((HERE / 'data/field/hive.json').read_text())


def hive(p, color, tilt):
    t = np.radians(tilt)
    y, z = p[1] - 72.0, p[2] - 43.95
    return [p[0] - src['hive']['centers_x'][color], y * np.cos(t) + z * np.sin(t), -y * np.sin(t) + z * np.cos(t)]


def sharp(c):
    return [[round(v, 3) for v in (lambda q: (q[0], q[2]))(hive(c[k], 'red', 30))] for k in
            ('bottom_left', 'bottom_right', 'shoulder_right', 'peak', 'shoulder_left')]


up = src['states']['red']['scoring_up']['scoring']
ribs = src['hive']['cell']['scoring']['ribs']
names = {'opening': 'opening_rib', 'back': next(k for k in ribs if k != 'opening_rib')}
outer = sharp(up['opening_outer_sharp_corners'])
assert np.allclose(outer, sharp(up['back_outer_sharp_corners']), atol=.01)
inner = sharp(up['opening_sharp_corners'])
rims = {k: {'a': ribs[n]['face_a'], 'inner': inner, 'outer': outer, 'band': ribs[n]['band_depth_in'],
            'inner_line': [[p[0], p[2]] for p in ribs[n]['inner_outline']], 'outer_line': [[p[0], p[2]] for p in ribs[n]['outer_outline']],
            'far_a': ribs[n]['outer_outline_far_side_of_band'][0][1]} for k, n in names.items()}
bars = src['frame']['foot_bars']
feet = [[b['center_line'][i][0], b['center_line'][i][1], 0.0] for b in bars for i in (0, 1)]
cell = src['hive']['cell']['scoring']
out = {
    'about': 'inches; hive frame u across, a along the arm (+ scoring), h square; from FIRST field CAD STEP v26-27.2 by eval/make_field.py',
    'centers_x': src['hive']['centers_x'], 'pivot': src['hive']['pivot'], 'rest_tilt': src['hive']['rest_tilt_deg'], 'aim_h': 7.61, 'depth': 12.0,
    'rims': rims, 'skins': cell['skins'], 'rods': cell['churro_rods'], 'rod_d': cell['churro_diameter_in'], 'tube': cell['base_tube'], 'sticker': cell['tag_sticker'],
    'legs': [{'line': l['center_line'], 'size': l['section_in']} for l in src['frame']['legs']],
    'foot_bars': [{'line': b['center_line'], 'size': b['section_in']} for b in bars], 'feet': feet,
    'top_bar': {'line': src['frame']['top_bar']['center_line'], 'size': src['frame']['top_bar']['section_in']},
    'panels': [p['outline'] for p in src['frame']['panels']],
    'flowers': [{'name': f['name'], 'xy': f['center_xy'], 'top_z': f['top_z']} for f in src['flowers']],
    'walls': src['field']['inner_wall_faces_xy'],
    'ball': {'diameter': 2.8, 'mass_g': 24.9, 'cd': 0.45, 'holes': src['balls']['pollen']['hole_directions'], 'hole_d': 0.44},
    'nectar': {'diameter': 3.62, 'mass_g': 41.3},
    'tips_on': 8,
}
(HERE / 'shotcam/field.json').write_text(json.dumps(out, separators=(',', ':')) + '\n', newline='\n')
print('field.json', (HERE / 'shotcam/field.json').stat().st_size, 'bytes; back rib:', names['back'], rims['back']['a'])
