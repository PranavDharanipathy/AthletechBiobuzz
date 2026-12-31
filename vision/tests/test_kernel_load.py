import ctypes
import os
import shutil
import tempfile
import time
import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from unittest import mock

import numpy as np

from shotcam import hive
from shotcam.kernel import load
from shotcam.types import Cal

C = '''#ifdef _WIN32
#define API __declspec(dllexport)
#else
#define API
#endif
#ifndef {N}_STAMP
#define {N}_STAMP ""
#endif
API const char *{n}_stamp(void) {{ return {N}_STAMP; }}
API int {n}_abi(void) {{ return 1; }}
API int {n}_value(void) {{ return {v}; }}
'''


@unittest.skipUnless(shutil.which('gcc'), 'no gcc')
class Load(unittest.TestCase):
    def setUp(self):
        self.dir = Path(tempfile.mkdtemp())
        self.write('one', 1)

    def write(self, name, v):
        (self.dir / f'{name}.c').write_text(C.format(n=name, N=name.upper(), v=v))

    def test_a_changed_source_is_never_met_by_the_old_library(self):
        old = load.load('one', here=self.dir)
        self.assertEqual(old.one_value(), 1)
        self.write('one', 2)
        past = time.time() - 1e6
        os.utime(self.dir / 'one.c', (past, past))  # an old file time must not matter
        new = load.load('one', here=self.dir)
        self.assertEqual((new.one_value(), old.one_value()), (2, 1))

    def test_a_stale_kernel_dll_is_passed_over_and_a_fresh_one_is_used(self):
        self.write('two', 5)
        both = self.dir / f'kernel{load.EXT}'
        load.build(['one', 'two'], both, self.dir)
        self.assertEqual(load.sources(self.dir), ['one', 'two'])
        self.assertEqual(load.load('two', here=self.dir).two_value(), 5)
        self.assertFalse(list(self.dir.glob('two-*')))
        self.write('one', 7)
        self.assertEqual(load.load('one', here=self.dir).one_value(), 7)
        self.assertEqual(load.load('two', here=self.dir).two_value(), 5)

    def test_a_library_without_a_stamp_is_not_used(self):
        shutil.copy(self.dir / 'one.c', self.dir / 'x.txt')
        bare = [a for a in load.command(['one'], self.dir / f'kernel{load.EXT}', self.dir) if not a.startswith('-DONE')]
        load.subprocess.run(bare, check=True, creationflags=getattr(load.subprocess, 'CREATE_NO_WINDOW', 0))
        self.assertEqual(load.built_from(load.load('one', here=self.dir), 'one'), load.stamp('one', self.dir))

    def test_without_gcc_it_says_so(self):
        with mock.patch.object(load.shutil, 'which', return_value=None), self.assertRaisesRegex(load.Stale, 'no gcc'):
            load.load('one', here=self.dir)

    def test_another_argument_list_is_an_error_not_a_crash(self):
        with self.assertRaisesRegex(load.Stale, 'interface 1'):
            load.load('one', abi=2, here=self.dir)

    def test_a_mistake_in_the_source_is_named(self):
        (self.dir / 'one.c').write_text('int broken(')
        with self.assertRaisesRegex(load.Stale, 'error:'):
            load.load('one', here=self.dir)

    def test_line_ends_do_not_change_the_stamp(self):
        a = load.stamp('one', self.dir)
        (self.dir / 'one.c').write_bytes((self.dir / 'one.c').read_bytes().replace(b'\r\n', b'\n').replace(b'\n', b'\r\n'))
        self.assertEqual(load.stamp('one', self.dir), a)


class Rim(unittest.TestCase):
    def test_many_threads_at_once_from_nothing(self):
        real = load.load

        def slow(*a, **k):
            time.sleep(.05)
            return real(*a, **k)

        with mock.patch.object(hive, 'load', slow), mock.patch.object(hive, '_dll', None), ThreadPoolExecutor(12) as ex:
            for lib in ex.map(lambda _: hive._lib(), range(48)):
                self.assertTrue(lib.rim_refine.argtypes and lib.rim_look.argtypes and lib.rim_search.argtypes)

    @unittest.skipUnless(shutil.which('gcc'), 'no gcc')
    def test_no_memory_is_an_error_not_a_crash(self):
        # on a full PC a process once died here: every malloc of this build fails
        out = Path(tempfile.mkdtemp()) / f'poor{load.EXT}'
        poor = out.with_name('poor.c')
        poor.write_text('#include <stdlib.h>\n#define malloc(x) ((void) (x), (void *) 0)\n#include "%s"\n' % (load.HERE / 'rim.c').as_posix())
        cmd = [str(poor) if a.endswith('rim.c') else a for a in load.command(['rim'], out)]
        load.subprocess.run(cmd, check=True, capture_output=True, creationflags=getattr(load.subprocess, 'CREATE_NO_WINDOW', 0))
        im, one = np.zeros((1080, 1920, 3), np.uint8), np.ones(3)
        with mock.patch.object(hive, '_dll', None):
            hive._lib(out)
            pose = np.eye(3), np.array([0, 0, 150.0]), 1274.0, 0.0, {'red': 30.0, 'blue': 30.0}
            with self.assertRaises(MemoryError):
                hive._fit([im], one[None], *pose, Cal())
            with self.assertRaises(MemoryError):
                hive._look(im, one, *pose)
            with self.assertRaises(MemoryError):
                hive.search(im, one, Cal())

    def test_the_search_runs_on_the_library_of_todays_source(self):
        im = np.random.default_rng(0).integers(0, 255, (1080, 1920, 3), dtype=np.uint8)
        self.assertGreater(len(hive.search(im, np.ones(3), Cal())), 0)
        self.assertEqual(load.built_from(hive._lib(), 'rim'), load.stamp('rim'))
        self.assertIsInstance(hive._lib(), ctypes.CDLL)


if __name__ == '__main__':
    unittest.main()
