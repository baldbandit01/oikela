"""Local evidence review for #129. One de-identified household per input."""
import calendar
from collections import Counter
from datetime import date, timedelta
import json
import sys


TRIGGERS = {"update", "renewal", "backup", "capacity", "network", "device",
            "sign-in", "app", "deletion", "sharing", "succession"}
ACTORS = {"owner", "member", "successor", "family", "vendor", "engineer", "automation"}
WORK = {"ordinary", "inspection", "physical", "consent", "spending", "chore", "rescue"}
CHECKS = {"clean-device", "retained-access", "latest-point", "known-change", "loss-window",
          "exclusions", "revocation", "usable-service", "original", "metadata", "new-backup"}
METRICS = {"effort_minutes", "repeat_prompts", "lost_minutes"}
COUNTS = METRICS | {"cost_minor", "exposure_minutes"}


def require(condition):
    if not condition:
        raise ValueError("invalid or inconsistent observation")


def fields(value, names):
    require(type(value) is dict and set(value) == set(names))


def day(raw):
    require(type(raw) is str)
    parsed = date.fromisoformat(raw)
    require(parsed.isoformat() == raw)
    return parsed


def anniversary(start, offset):
    # Always use the original day. July 31 must not drift to October 30.
    years, month = divmod(start.month - 1 + offset, 12)
    year = start.year + years
    return date(year, month + 1, min(start.day, calendar.monthrange(year, month + 1)[1]))


def counts(record, names):
    for key in names:
        require(type(record[key]) is int and record[key] >= 0)


def review(record, *, today=None):
    """Report gaps and observed failures independently. Never certify a pass."""
    fields(record, {"profile", "apps", "mode", "handoff", "limits", "baseline",
                    "setup", "withdrawn", "periods", "events", "final"})
    require(record["profile"] in {"unfamiliar", "declines-admin"})
    require(record["apps"] in {"core", "photos"})
    require(record["mode"] in {"independent", "managed", "drill"})
    require(record["setup"] in {"unassisted", "assisted", "unknown"})
    require(type(record["withdrawn"]) is bool)
    require(type(record["baseline"]) is bool)
    require(type(record["periods"]) is list and type(record["events"]) is list)
    start = day(record["handoff"])
    edges = [anniversary(start, i) for i in range(7)]
    end = edges[-1]
    cutoff = today or date.today()
    failures, gaps = set(), set()
    if record["mode"] != "independent":
        gaps.add("no independent observation")
    if record["withdrawn"]:
        gaps.add("withdrawal")
    if not record["baseline"] or record["setup"] == "unknown":
        gaps.add("baseline or setup evidence missing")
    limits = record["limits"]
    if limits is None:
        gaps.add("no predeclared limits")
    else:
        fields(limits, METRICS | {"declared"})
        counts(limits, METRICS)
        if day(limits["declared"]) >= start:
            gaps.add("limits not established before handoff")
            limits = None

    # Only completed, independently accounted-for days can contribute.
    covered, reported = set(), set()
    for period in record["periods"]:
        fields(period, {"start", "end", "use", "protection", "help_known"})
        left, right = day(period["start"]), day(period["end"])
        require(start <= left < right <= end)
        require(period["use"] in {"observed", "inactive", "unknown"})
        require(period["protection"] in {"checked", "silent-lapse", "unknown"})
        require(type(period["help_known"]) is bool)
        days = {left + timedelta(days=i) for i in range((right - left).days)}
        require(reported.isdisjoint(days))
        reported.update(days)
        if period["protection"] == "silent-lapse":
            failures.add("silent protection lapse")
        if period["use"] != "observed" or period["protection"] == "unknown" or not period["help_known"]:
            gaps.add("unverified use, protection or assistance")
            continue
        covered.update(d for d in days if d < cutoff)
    if record["mode"] == "drill":
        covered.clear()
    if len(covered) != (end - start).days:
        gaps.add("incomplete calendar coverage")

    totals = Counter(dict.fromkeys(COUNTS | {"events"}, 0))
    actors, work, seen = Counter(), Counter(), set()
    missing = Counter()
    months = [Counter() for _ in range(6)]
    for event in record["events"]:
        fields(event, COUNTS | {"date", "actor", "work", "trigger", "outcome"})
        unknown = {key for key in COUNTS if event[key] is None}
        counts(event, COUNTS - unknown)
        missing.update(unknown)
        if unknown:
            gaps.add("partial totals")
        when = day(event["date"])
        require(start <= when < end)
        require(event["actor"] in ACTORS and event["work"] in WORK)
        require(event["trigger"] in TRIGGERS)
        require(event["outcome"] in {"checked", "failed", "false-assurance", "abandoned", "unknown"})
        if when not in covered:
            gaps.add("event outside verified observation")
        if event["work"] in {"chore", "rescue"}:
            failures.add("required technical " + event["work"])
        if event["outcome"] == "unknown":
            gaps.add("unknown outcome")
        elif event["outcome"] != "checked":
            failures.add(event["outcome"])
        elif when in covered:
            seen.add(event["trigger"])
        if "effort_minutes" not in unknown:
            actors[event["actor"]] += event["effort_minutes"]
        work[event["work"]] += 1
        month = next(i for i in range(6) if when < edges[i + 1])
        if unknown:
            months[month]["incomplete_events"] += 1
        for counter in (totals, months[month]):
            counter["events"] += 1
            for key in COUNTS - unknown:
                counter[key] += event[key]
    if limits is not None:
        for key in METRICS:
            if totals[key] > limits[key]:
                failures.add(key + " exceeded")

    final = record["final"]
    require(type(final) is dict and set(final) <= CHECKS)
    for check in CHECKS:
        outcome = final.get(check, "unknown")
        require(outcome in {"checked", "failed", "unknown"})
        if outcome == "failed":
            failures.add("recovery " + check)
        elif outcome == "unknown":
            gaps.add("missing recovery " + check)

    return {
        "profile": record["profile"], "apps": record["apps"], "mode": record["mode"],
        "setup": record["setup"], "withdrawn": record["withdrawn"],
        "failures": sorted(failures), "gaps": sorted(gaps),
        "triggers_without_checked_outcome": sorted(TRIGGERS - seen),
        "known_minutes_by_actor": actors, "events_by_work": work, "known_totals": totals,
        "missing_counts": missing,
        "months": [dict(months[i], month=i + 1, days=(edges[i + 1] - edges[i]).days,
                        accounted_days=sum(edges[i] <= d < edges[i + 1] for d in covered))
                   for i in range(6)],
        "requires_human_review": True,
    }


def unique_keys(pairs):
    require(len(dict(pairs)) == len(pairs))
    return dict(pairs)


if __name__ == "__main__":
    try:
        result = review(json.load(sys.stdin, object_pairs_hook=unique_keys))
    except (ValueError, TypeError, OverflowError, RecursionError):
        sys.exit("Cannot review this record. Check the fields, dates and counts privately.")
    print(json.dumps(result, indent=2, sort_keys=True))
