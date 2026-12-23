#!/usr/bin/env python3
"""Cheap schema check for the historical release/pin-runs.json record.

This is deliberately NOT an evidence gate.  Current evidence comes from the
Actions API through check-pin-runs.py/release-artifacts.sh; the legacy record
only needs to remain readable as its declared historical schema.  No network,
Git object, or run lookup is needed here.
"""
import argparse
import json
import re
import sys


SCHEMA = 1
SHA = re.compile(r"^[0-9a-f]{40}$")


def validate_record(record):
    errors = []
    if not isinstance(record, dict):
        return ["top level is %s, expected an object" % type(record).__name__]
    if record.get("schema") != SCHEMA or isinstance(record.get("schema"), bool):
        errors.append("schema is %r, expected %d" % (record.get("schema"), SCHEMA))
    for key in ("parent_runs", "child_runs", "observed_tips", "not_covered"):
        if not isinstance(record.get(key), list):
            errors.append("%s is %s, expected a list" % (key, type(record.get(key)).__name__))
    for key in ("parent_runs", "child_runs"):
        rows = record.get(key)
        if not isinstance(rows, list):
            continue
        for index, row in enumerate(rows):
            where = "%s[%d]" % (key, index)
            if not isinstance(row, dict):
                errors.append("%s is not an object" % where)
                continue
            run_id = row.get("run_id")
            if isinstance(run_id, bool) or not isinstance(run_id, int) or run_id <= 0:
                errors.append("%s.run_id is %r, expected a positive integer" % (where, run_id))
            for field in ("repo", "workflow", "event", "conclusion", "url"):
                if not isinstance(row.get(field), str) or not row.get(field):
                    errors.append("%s.%s is not a non-empty string" % (where, field))
            sha = row.get("head_sha")
            if not isinstance(sha, str) or not SHA.fullmatch(sha):
                errors.append("%s.head_sha is not a full lowercase SHA" % where)
    observed = record.get("observed_tips")
    if isinstance(observed, list):
        for index, row in enumerate(observed):
            where = "observed_tips[%d]" % index
            if not isinstance(row, dict):
                errors.append("%s is not an object" % where)
                continue
            for field in ("repo", "branch"):
                if not isinstance(row.get(field), str) or not row.get(field):
                    errors.append("%s.%s is not a non-empty string" % (where, field))
    if isinstance(record.get("not_covered"), list):
        for index, row in enumerate(record["not_covered"]):
            if not isinstance(row, dict):
                errors.append("not_covered[%d] is not an object" % index)
    return errors


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("record", nargs="?", default="release/pin-runs.json")
    args = parser.parse_args(argv)
    try:
        with open(args.record, encoding="utf-8") as handle:
            record = json.load(handle)
    except (OSError, ValueError) as exc:
        print("FAIL: cannot read %s as JSON: %s" % (args.record, exc), file=sys.stderr)
        return 1
    errors = validate_record(record)
    if errors:
        for error in errors:
            print("FAIL: %s" % error, file=sys.stderr)
        return 1
    print(
        "PASS: %s is readable legacy schema %d (%d parent, %d child records)"
        % (
            args.record,
            SCHEMA,
            len(record["parent_runs"]),
            len(record["child_runs"]),
        )
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
