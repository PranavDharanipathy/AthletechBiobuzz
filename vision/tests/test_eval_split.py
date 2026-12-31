import csv
import json
import sys
import tempfile
import unittest
from pathlib import Path

VISION = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(VISION))
from eval import split

SRC = {k: dict(set=s) for k, s in (('0fcxhiDK4ik', 'dev'), ('pZipWS-UwEc', 'hold'), ('glnVBEtVzj4', 'fit'), ('sUH3z5a5S9I', 'render'))}


class Split(unittest.TestCase):
    def test_training_footage_gives_no_number(self):
        self.assertEqual(split.group('glnVBEtVzj4', SRC), 'train')
        self.assertEqual(split.group('sUH3z5a5S9I', SRC), 'train')
        with self.assertRaises(ValueError):
            split.only(['0fcxhiDK4ik', 'glnVBEtVzj4'], 'dev', SRC)

    def test_dev_and_hold_never_mix(self):
        split.only(['0fcxhiDK4ik'], 'dev', SRC)
        with self.assertRaises(ValueError):
            split.only(['0fcxhiDK4ik', 'pZipWS-UwEc'], 'dev', SRC)
        with self.assertRaises(ValueError):
            split.only(['0fcxhiDK4ik'], 'hold', SRC)

    def test_a_video_called_dev_but_not_on_the_trainers_list_counts_as_trained(self):
        self.assertEqual(split.group('glnVBEtVzj4', {'glnVBEtVzj4': dict(set='dev')}), 'train')

    def test_the_200_frames(self):
        rows = list(csv.DictReader(open(VISION / 'eval' / 'labels' / 'frames.tsv', encoding='utf8'), delimiter='\t'))
        for which in ('dev', 'hold'):
            clips = [r['clip'] for r in rows if r['set'] == which]
            self.assertEqual(len(clips), 100)
            split.only(clips, which)

    def test_no_hold_video_in_the_training_folder(self):
        self.assertEqual(split.clean(), [])

    def test_hold_needs_the_flag_and_leaves_a_line(self):
        old = split.HOLD_LOG
        with tempfile.TemporaryDirectory() as d:
            split.HOLD_LOG = Path(d) / 'hold_log.tsv'
            try:
                with self.assertRaises(PermissionError):
                    split.look('N1', '', False)
                self.assertFalse(split.HOLD_LOG.exists())
                split.look('N1', 'candidate 1', True)
                t = split.HOLD_LOG.read_text(encoding='utf8').splitlines()
                self.assertEqual(len(t), 2)
                self.assertIn(split.net_name(), t[1])
            finally:
                split.HOLD_LOG = old

    def test_a_card_that_lies_is_refused(self):
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / 'ball.onnx').write_bytes(b'other weights')
            (Path(d) / 'card.json').write_text(json.dumps(dict(name='x', files=dict(fp16='ball.onnx'), sha256={'ball.onnx': '0' * 64})))
            with self.assertRaises(ValueError):
                split.net_name(d)


if __name__ == '__main__':
    unittest.main()
