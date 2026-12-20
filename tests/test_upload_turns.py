"""#94 scheduling comparison after storage has been reserved. Synthetic only."""
from collections import Counter, deque
import unittest


def fixed_limit(waiting, budget, cap):
    """Scan once in arrival order. Each whole request must fit."""
    used = Counter()
    for member, units in waiting:
        if units <= budget and used[member] + units <= cap:
            used[member] += units
            budget -= units
    return used


class Turns:
    """One active position per member. Model resumable work in equal units."""

    def __init__(self):
        self.ready = deque()
        self.work = {}
        self.sizes = {}
        self.done = set()

    def add(self, member, item, size):
        key = member, item
        if key in self.sizes:
            if self.sizes[key] != size:
                raise ValueError("changed request")
            return
        self.sizes[key] = size
        if member not in self.work:
            self.ready.append(member)
            self.work[member] = deque()
        self.work[member].append((item, size))

    def serve(self, budget):
        served = []
        while self.ready and budget:
            member = self.ready.popleft()
            queue = self.work[member]
            item, units = queue.popleft()
            if units > 1:
                queue.appendleft((item, units - 1))
            else:
                self.done.add((member, item))
            served.append(member)
            budget -= 1
            if queue:
                self.ready.append(member)
            else:
                del self.work[member]
        return served


class UploadTurns(unittest.TestCase):
    def test_same_bursts_in_every_position(self):
        for people in (8, 15, 20):
            for heavy in range(people):
                with self.subTest(people=people, heavy=heavy):
                    turns = Turns()
                    burst = []
                    for member in range(people):
                        for item in range(12 if member == heavy else 1):
                            burst.append((member, 1))
                            turns.add(member, item, 1)
                            turns.add(member, item, 1)
                    self.assertEqual(len(fixed_limit(burst, 8, 2)), 7 if heavy < 7 else 8)
                    first = turns.serve(8)
                    self.assertEqual(len(set(first)), 8)
                    self.assertEqual(first + turns.serve(people-8), list(range(people)))
                    self.assertEqual(turns.serve(100), [heavy]*11)
                    self.assertEqual(len(turns.done), people+11)

    def test_one_active_person(self):
        turns = Turns()
        for item in range(12):
            turns.add(0, item, 1)
        self.assertEqual(fixed_limit([(0, 1)]*12, 8, 2).total(), 2)
        self.assertEqual(turns.serve(8), [0]*8)

    def test_video_and_small_photos(self):
        # A whole item exceeding the fixed limit can never start on retry.
        waiting = [(0, 12)] + [(member, 1) for member in range(1, 8)]
        self.assertEqual(fixed_limit(waiting, 8, 2).total(), 7)
        self.assertEqual(fixed_limit([(0, 12)], 8, 2).total(), 0)
        # Separate the effect of splitting the video from the scheduling rule.
        # Same 12 chunks, same cap, same eight units per window.
        chunks = [(0, 1)]*12 + waiting[1:]
        capped = fixed_limit(chunks, 8, 2)
        self.assertEqual((len(capped), capped[0]), (7, 2))
        remaining = Counter(dict(waiting))
        for window in range(6):
            chunks = [(member, 1) for member in remaining.elements()]
            remaining.subtract(fixed_limit(chunks, 8, 2))
            if window < 5:
                self.assertGreater(remaining[0], 0)
        self.assertEqual(remaining, Counter())
        turns = Turns()
        for member, size in waiting:
            turns.add(member, 0, size)
        self.assertEqual(turns.serve(8), list(range(8)))
        self.assertEqual(turns.done, {(member, 0) for member in range(1, 8)})
        turns.add(0, 0, 12)
        with self.assertRaises(ValueError):
            turns.add(0, 0, 1)
        self.assertEqual(turns.serve(8), [0]*8)
        self.assertNotIn((0, 0), turns.done)
        self.assertEqual(turns.serve(8), [0]*3)
        self.assertIn((0, 0), turns.done)
        turns.add(0, 0, 12)
        self.assertEqual(turns.serve(8), [])

    def test_late_arrivals_and_retries_cannot_jump_the_queue(self):
        turns = Turns()
        for member in range(20):
            turns.add(member, 0, 20)
        for batch in range(5):
            self.assertEqual(turns.serve(4), list(range(batch*4, batch*4+4)))
            turns.add(0, 0, 20)
            turns.add(20+batch, 0, 1)
        self.assertEqual(turns.serve(5), [0, 1, 2, 3, 20])
