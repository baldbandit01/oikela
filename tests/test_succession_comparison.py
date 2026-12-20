"""Decision research for #62. No credentials, provider calls or product imports."""

import unittest
from itertools import combinations


# Each set lists the independent parties needed in addition to the nominee's
# own verified sign-in. Treat a party as a whole, even with several devices.
OPTIONS = {
    "designated": [frozenset()],
    "quorum": [frozenset(pair) for pair in combinations("ABC", 2)],
    "escrow": [frozenset("E")],
}


def can_transfer(option, available):
    return "N" in available and any(group <= available for group in OPTIONS[option])


def minimal_sets(option, *, outage):
    parties = frozenset("NABCE")
    found = set()
    for size in range(len(parties) + 1):
        for subset in combinations(sorted(parties), size):
            subset = frozenset(subset)
            available = parties - subset if outage else subset
            if can_transfer(option, available) != outage and not any(s <= subset for s in found):
                found.add(subset)
    return {"".join(sorted(s)) for s in found}


class SuccessionComparison(unittest.TestCase):
    def test_minimal_coalitions_for_early_takeover(self):
        self.assertEqual(minimal_sets("designated", outage=False), {"N"})
        self.assertEqual(minimal_sets("quorum", outage=False), {"ABN", "ACN", "BCN"})
        self.assertEqual(minimal_sets("escrow", outage=False), {"EN"})

    def test_minimal_losses_blocking_transfer(self):
        self.assertEqual(minimal_sets("designated", outage=True), {"N"})
        self.assertEqual(minimal_sets("quorum", outage=True), {"N", "AB", "AC", "BC"})
        self.assertEqual(minimal_sets("escrow", outage=True), {"N", "E"})

    def test_joint_failure_of_one_shared_device(self):
        # Two approvers keep their only factors on one tablet.
        self.assertTrue(can_transfer("quorum", set("NABC") - set("A")))
        self.assertFalse(can_transfer("quorum", set("NABC") - set("AB")))
        self.assertTrue(can_transfer("quorum", set("NAB")))

    def test_nominee_factor_loss_and_recovery(self):
        for option in OPTIONS:
            self.assertFalse(can_transfer(option, set("ABCE")))
            self.assertTrue(can_transfer(option, set("NABCE")))

    def test_interruption_requires_fresh_authority_before_commit(self):
        # A previously viable plan cannot prove that it still qualifies.
        for option, before, after in (
            ("designated", "N", ""),
            ("quorum", "NAB", "NA"),
            ("escrow", "NE", "N"),
        ):
            with self.subTest(option=option):
                self.assertTrue(can_transfer(option, set(before)))
                self.assertFalse(can_transfer(option, set(after)))
