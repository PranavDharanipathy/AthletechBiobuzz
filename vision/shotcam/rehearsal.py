"""--rehearse: the real program, page, link and two processes, in real time, against a made-up robot and person and toy pictures. No camera, no cable.
Rendered pictures and the real ball finder take .4 s a picture: that is `python -m rehearse.matrix`. Runs from a checkout only."""
import threading
from time import perf_counter

from . import link, session, tune

ROOT = session.ROOT / 'rehearsal'


def toy(seed=1, quick=.3, mistakes=0.0):
    """-> source, robot's port, parts"""
    from rehearse.robot import FakeRobot, Port
    from tests import fastworld
    fake = FakeRobot(seed=seed, quick=quick, mistakes=mistakes)
    port = Port(fake, 0)
    field = fastworld.Field(perf_counter, fake, lambda hub: port.t0 + (hub - port.h0) / (1 + port.ppm * 1e-6), threading.Event().wait, seed=seed, draw=True)
    return field, port, fastworld.PARTS


def main(args, live, show=True, root=ROOT):
    source, port, parts = toy(quick=.3 if args.fast else 1.0)
    robot = link.Robot(ways=[('127.0.0.1', port.port)])
    try:
        live(args, robot, source, parts, root=root, old=tune.current_table(), rehearsal=True, show=show, port=0)
    finally:
        port.close()
    return 0
