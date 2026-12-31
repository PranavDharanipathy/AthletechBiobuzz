"""who may be judged on what, and which net it was. Every number on real footage goes through here."""
import datetime, hashlib, json, shutil, sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
VISION = HERE.parent
HOLD_LOG = HERE / 'hold_log.tsv'
MODELS = VISION / 'shotcam' / 'models'


def _clips():
    p = str(VISION / 'train')
    if p not in sys.path:
        sys.path.insert(0, p)
    import clips
    return clips


def group(clip, src=None):
    """dev | hold | train (seen by the trainer, or a render: no number may come from it)"""
    c = _clips()
    src = src or c.sources()
    if clip not in src:
        raise KeyError('not in SOURCES.tsv: ' + clip)
    s = src[clip]['set']
    if s == 'hold':
        return 'hold'
    return 'dev' if s == 'dev' and clip[:11] in c.DEV else 'train'


def only(clips, which, src=None):
    """raises when one clip isn't of that group: a mixed list is a mistake, not something to filter quietly"""
    if which not in ('dev', 'hold'):
        raise ValueError(which)
    bad = sorted({c for c in clips if group(c, src) != which})
    if bad:
        raise ValueError(f'{len(bad)} clips are not {which}: ' + ' '.join(bad[:5]))


def clean(src=None):
    """what the trainer has cut out on disk against the hold list -> list of hold clips found there (must be empty)"""
    c = _clips()
    src = src or c.sources()
    hold = {k[:11] for k, r in src.items() if r['set'] == 'hold'}
    if hold & set(c.DEV):
        return sorted(hold & set(c.DEV))
    names = [p.name for p in Path(c.T).rglob('*') if p.is_file()]
    return sorted({h for h in hold for n in names if h in n})


def net_name(models=MODELS):
    """the card's name + the first 8 of the file's real hash. A card that doesn't fit its file is an error"""
    card = json.loads((Path(models) / 'card.json').read_text(encoding='utf8'))
    out = []
    for f in card['files'].values():
        h = hashlib.sha256((Path(models) / f).read_bytes()).hexdigest()
        if h != card['sha256'].get(f):
            raise ValueError(f'{f} is not the file its card describes')
        out.append(h[:8])
    return card['name'] + '@' + out[0]


def pin(models=MODELS, tries=5):
    """a copy of the net that nobody can swap during a run: -> folder, name. The trainer replaces the files while gates run"""
    import time
    for i in range(tries):
        try:
            name = net_name(models)
            d = VISION / 'data' / 'eval' / 'nets' / name.replace(':', '_').replace('@', '_')
            if not (d / 'card.json').exists():
                d.mkdir(parents=True, exist_ok=True)
                for f in [*json.loads((Path(models) / 'card.json').read_text(encoding='utf8'))['files'].values(), 'card.json']:
                    shutil.copyfile(Path(models) / f, d / f)
            if net_name(d) == name:
                return d, name
        except (ValueError, OSError):
            if i == tries - 1:
                raise
        time.sleep(1)
    raise ValueError('the net changes all the time')


def eyes(models, device='cuda:0'):
    """one file on one device for the whole run -> eyes, 'name@hash fp16 cuda:0'. Eyes changes to the int8 net on the CPU without a word when a device doesn't start"""
    import onnxruntime as ort
    from shotcam import net
    if device == 'product':  # vision/.run: DirectML picks the card itself. Anything else than the fp16 net on it is an error here
        e = net.Eyes(models=str(models))
        if not e.device.startswith('dml'):
            raise RuntimeError(f'DirectML did not start, {e.device} did')
        e.order = []
        f = Path(models) / e.card['files']['fp16']
        return e, f"{e.card['name']}@{hashlib.sha256(f.read_bytes()).hexdigest()[:8]} fp16 DirectML {e.device} .run"
    if device.startswith('cuda'):
        import torch  # noqa: brings the CUDA files the training venv has
        ort.preload_dlls()
    e = net.Eyes(models=str(models), device=device)
    if e.device != device:
        raise RuntimeError(f'{device} did not start, {e.device} did')
    e.order = []
    kind = 'int8' if device == 'cpu' else 'fp16'
    f = Path(models) / e.card['files'][kind]
    return e, f"{e.card['name']}@{hashlib.sha256(f.read_bytes()).hexdigest()[:8]} {kind} {device}"


def look(gate, reason, allow, net=None):
    """a look at hold data: refused without the flag, always written down before the numbers exist"""
    if not allow:
        raise PermissionError(f'{gate} on hold data needs --hold "why this is a release candidate"')
    if not HOLD_LOG.exists():
        HOLD_LOG.write_text('when\tgate\tnet\treason\n', encoding='utf8', newline='\n')
    with open(HOLD_LOG, 'a', encoding='utf8', newline='\n') as f:
        f.write('\t'.join([datetime.datetime.now().strftime('%Y-%m-%d %H:%M'), gate, net or net_name(), ' '.join(reason.split())]) + '\n')
