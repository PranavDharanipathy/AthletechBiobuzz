"""tests: the number of tests never falls unless TEST_LEDGER.md names the change in the same push (8bd52e9 deleted 82
TeamCode tests with no alarm); TeamCode keeps unit tests for its pure logic."""
import re

from gate.common import TESTS, finding

LEDGER = 'TEST_LEDGER.md'
TEST = re.compile(r'@Test\b')


def counts(tree):
    out = {}
    for prefix in TESTS:
        for p in tree.files(prefix):
            out[p] = len(TEST.findall(tree.read(p) or ''))
    return out


def static(tree):
    c = counts(tree)
    team = sum(v for p, v in c.items() if p.startswith('TeamCode/'))
    if team == 0:
        return [finding('tests', 'no_teamcode_tests', 'TeamCode/src/test', 0, 'TeamCode has no unit tests: its pure logic is checked only through the Sim\'s copies')]
    return []


def change(base_tree, head_tree, changed):
    if base_tree is None:
        return []
    a, b = counts(base_tree), counts(head_tree)
    before, after = sum(a.values()), sum(b.values())
    lost = sorted((p, a[p] - b.get(p, 0)) for p in a if b.get(p, 0) < a[p])
    ledger = head_tree.read(LEDGER) or ''
    named = LEDGER in changed
    unnamed = [(p, n) for p, n in lost if not (named and p in ledger)]
    if after < before and unnamed:
        where = ', '.join('%s -%d' % (p.split('/')[-1], n) for p, n in unnamed[:5]) + (' and %d more files' % (len(unnamed) - 5) if len(unnamed) > 5 else '')
        return [finding('tests', 'fell', unnamed[0][0], 0, 'tests fell %d -> %d and TEST_LEDGER.md does not name the change: %s' % (before, after, where))]
    return []
