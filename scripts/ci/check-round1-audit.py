#!/usr/bin/env python3
"""Round-1 closure consistency gate, re-checked against its OWN snapshot.

The round-1 closure happened at fixed commits, and every fact its report depends on is anchored to
those commits. The gate used to compare those facts against the CURRENT tree and against the live
refs (`testing`, `origin/testing`, `upstream/testing`): it was therefore green only in the working
tree where it was written, was committed one commit later, and had exited 1 from the first pin
advance onwards - a gate nothing ran, whose documented PASS could not be reproduced.

This version reads the closure report's own files and the code tree at the commits they describe:

  SNAPSHOT_CODE  the commit whose tree was measured (facts.main.head)
  SNAPSHOT_DOCS  the docs-only commit on top of it that recorded the facts and this gate

Nothing here is compared against HEAD, a branch or a remote, so the historical claim stays
reproducible and the gate can run in CI. It is explicitly NOT a check of the current tree:
`check-pin-runs.py` owns the current pin ledger and `check-knowledge-facts.py` owns the current
baseline. The only HEAD-relative assertion is that the snapshot is still an ancestor of HEAD, because
a claim about a history the repository no longer contains is not reproducible either.

What is verified:

- 108 conflict paths == the reviewed matrix, no duplicates, category total 108
- merge commit parents and pre-merge/final merge-base semantics
- the recorded code head, refs, merge identity, ahead/behind and client pins ARE the snapshot's
- CI-tested head -> snapshot head is docs/audit only (or the audit gate itself)
- the source lock records the snapshot's client gitlinks, and the facts agree with the tree

`--self-test` injects six classes of deliberate errors and requires each one to be rejected. A gate
that cannot fail is not a gate.

The closure commits must be present: run with a full-history checkout (`fetch-depth: 0`).
"""

import argparse
import csv
import io
import json
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

# The round-1 closure, as recorded by docs/fork/ROUND1-FINAL-FACTS.json. These are HISTORY, not pins
# of the current tree; do not "refresh" them without re-doing the closure audit they describe.
SNAPSHOT_CODE = "40dfed27474eaf8d1219fc3bb13e17015c06e5fe"
SNAPSHOT_DOCS = "7712bbe236caf6c42221374a8563808f32343476"
MERGE = "303fbb47dfdca4520dd201fea8bd48b3db1f1010"
PRE_MERGE = "8eb4395a391b775ad240433a7009f39357c1eba0"
UPSTREAM = "a13dbe1f785f66c86acbf3985c33fdafea0cbfd6"
CI_TESTED = "b473c21f4803c0196e3eb920d530602d5f92867f"

# The client gitlinks AT THE SNAPSHOT. The current tree has moved on by design; comparing the pins it
# ships today against a report about round 1 is not a defect in either one.
CLIENT_PINS = {
    "clients/apple": "7fce7117b33a38ef4c73c81db67c49f0be7a7dad",
    "clients/android": "ba5c6b161827a830cb7343850bf547156fbfdfee",
    "clients/desktop": "e8b48beadd7d11a9bce46f62e12820f3e3773518",
}

ALLOWED_RESOLUTIONS = {"FORK", "UPSTREAM", "SEMANTIC_FUSION", "GENERATED", "OBSOLETE", "SAME"}
ALLOWED_REVIEW = {"VERIFIED", "RECONSTRUCTED"}
CI_ALLOWED = re.compile(
    r"^(docs/fork/|release/dependency-final-shas\.json$|release/source-lock\.json$|"
    r"0[0-9]_.*\.md$|INTEGRATION-LOG\.md$|CLEANUP.*\.md$|"
    r"scripts/ci/check-round1-audit\.py$)"
)


def git(*args):
    p = subprocess.run(["git", "-C", ROOT, *args], capture_output=True, text=True, encoding="utf-8")
    if p.returncode != 0:
        raise RuntimeError("git %s failed: %s" % (" ".join(args), p.stderr.strip()))
    return p.stdout.strip()


def snapshot_text(rev, path):
    """One file as it was at rev, or None when that revision does not contain it."""
    p = subprocess.run(["git", "-C", ROOT, "show", "%s:%s" % (rev, path)],
                       capture_output=True)
    if p.returncode != 0:
        return None
    return p.stdout.decode("utf-8")


def load_conflicts(list_text, csv_text):
    # The committed conflict list carries a UTF-8 BOM (the old gate opened it as utf-8-sig); a BOM
    # left in the first path makes it compare unequal to the same path in the matrix.
    list_text = list_text.lstrip("\ufeff")
    original = sorted({line.strip().replace("\\", "/") for line in list_text.splitlines() if line.strip()})
    rows = list(csv.DictReader(io.StringIO(csv_text)))
    return original, rows


def check_conflict_matrix(list_text, csv_text):
    errors = []
    original, rows = load_conflicts(list_text, csv_text)
    paths = [r["path"] for r in rows]
    if len(original) != 108:
        errors.append("original conflict list is %d, want 108" % len(original))
    if len(rows) != 108:
        errors.append("matrix has %d rows, want 108" % len(rows))
    if len(set(paths)) != len(paths):
        errors.append("matrix has duplicate paths")
    if set(paths) != set(original):
        errors.append("matrix paths differ from the original conflict list")
    counts = {}
    for row in rows:
        res = row.get("resolution", "")
        if res not in ALLOWED_RESOLUTIONS:
            errors.append("unknown resolution %r at %s" % (res, row.get("path")))
        if row.get("review_status") not in ALLOWED_REVIEW:
            errors.append("unknown review status %r at %s" % (row.get("review_status"), row.get("path")))
        counts[res] = counts.get(res, 0) + 1
    if sum(counts.values()) != 108:
        errors.append("resolution category sum is %d, want 108" % sum(counts.values()))
    return errors, counts


def check_graph(two_parents, pre_base, final_base):
    errors = []
    if len(two_parents) != 2:
        errors.append("merge commit does not have two parents")
    else:
        fork_parent, upstream_parent = two_parents
        if upstream_parent != UPSTREAM:
            errors.append("merge second parent is %s, want %s" % (upstream_parent, UPSTREAM))
        if git("merge-base", fork_parent, upstream_parent) != PRE_MERGE:
            errors.append("pre-merge merge-base is not %s" % PRE_MERGE)
    if final_base != UPSTREAM:
        errors.append("final merge-base is not the merged upstream head")
    return errors


def check_snapshot_anchors():
    """The snapshot's own structure: docs commit on top of the code commit, upstream already merged,
    and still reachable from HEAD."""
    errors = []
    if git("rev-parse", SNAPSHOT_DOCS + "^") != SNAPSHOT_CODE:
        errors.append("the closure commit is not the docs-only child of the code snapshot")
    if git("merge-base", SNAPSHOT_CODE, UPSTREAM) != UPSTREAM:
        errors.append("the code snapshot does not contain the merged upstream head")
    for sha, name in ((SNAPSHOT_CODE, "code snapshot"), (CI_TESTED, "CI-tested head"),
                      (SNAPSHOT_DOCS, "closure commit")):
        p = subprocess.run(["git", "-C", ROOT, "cat-file", "-e", sha + "^{commit}"])
        if p.returncode != 0:
            errors.append("the %s %s is not in this clone (use a full-history checkout)" % (name, sha[:12]))
    p = subprocess.run(["git", "-C", ROOT, "merge-base", "--is-ancestor", SNAPSHOT_DOCS, "HEAD"])
    if p.returncode != 0:
        errors.append("the round-1 closure snapshot %s is not an ancestor of HEAD"
                      % SNAPSHOT_DOCS[:12])
    return errors


def check_ci_set(changed):
    return ["non-docs changes after CI-tested head: %s" % ", ".join(p for p in changed if not CI_ALLOWED.match(p))] if any(not CI_ALLOWED.match(p) for p in changed) else []


def check_gitlinks(pins, lock_text):
    errors = []
    for path, sha in pins.items():
        tree = git("ls-tree", SNAPSHOT_CODE, path).split()
        actual = tree[2] if len(tree) > 2 else "-"
        if actual != sha:
            errors.append("%s gitlink at the snapshot is %s, want %s" % (path, actual, sha))
        if sha not in lock_text:
            errors.append("the snapshot's source lock does not record %s" % path)
    return errors


def check_facts(facts_text, changed):
    """The recorded facts must describe SNAPSHOT_CODE, not whatever HEAD is now."""
    errors = []
    if not facts_text:
        return ["the facts file is not in the closure commit"]
    try:
        document = json.loads(facts_text)
    except ValueError as error:
        return ["the facts file is not valid JSON: %s" % error]
    main = document.get("main", {})
    expected = {
        "head": SNAPSHOT_CODE,
        "testing": SNAPSHOT_CODE,
        "origin_testing": SNAPSHOT_CODE,
        "upstream_head": UPSTREAM,
        "merge_commit": MERGE,
        "pre_merge_merge_base": PRE_MERGE,
        "final_merge_base_at_observation": UPSTREAM,
    }
    for field, want in expected.items():
        got = main.get(field)
        if got != want:
            errors.append("facts main.%s is %r, want %s" % (field, got, want))
    if main.get("merge_parents") != git("show", "-s", "--format=%P", MERGE).split():
        errors.append("facts merge_parents do not match the merge commit")
    ahead, behind = git("rev-list", "--left-right", "--count",
                        SNAPSHOT_CODE + "..." + UPSTREAM).split()
    if main.get("ahead") != int(ahead) or main.get("behind") != int(behind):
        errors.append("facts ahead/behind is %r/%r, want %s/%s"
                      % (main.get("ahead"), main.get("behind"), ahead, behind))
    code = document.get("code_validation", {})
    if code.get("code_sha") != CI_TESTED:
        errors.append("facts code_sha is %r, want %s" % (code.get("code_sha"), CI_TESTED))
    if code.get("final_documentation_sha") != SNAPSHOT_CODE:
        errors.append("facts final_documentation_sha is %r, want %s"
                      % (code.get("final_documentation_sha"), SNAPSHOT_CODE))
    for client in document.get("clients", []):
        path = client.get("path", "")
        sha = client.get("sha", "")
        if path.startswith("clients/") and path.count("/") == 1 and sha:
            tree = git("ls-tree", SNAPSHOT_CODE, path).split()
            actual = tree[2] if len(tree) > 2 else "-"
            if actual != sha:
                errors.append("facts %s pin %s != snapshot tree %s" % (path, sha, actual))
    return errors


def normal():
    errors = []
    list_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/round1-main-merge-conflicts.txt")
    csv_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/ROUND1-MERGE-CONFLICT-RESOLUTION.csv")
    facts_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/ROUND1-FINAL-FACTS.json")
    lock_text = snapshot_text(SNAPSHOT_CODE, "release/source-lock.json")
    if list_text is None or csv_text is None or facts_text is None or lock_text is None:
        print("FAIL: the closure files are not present in the recorded snapshot "
              "(%s / %s); use a full-history checkout" % (SNAPSHOT_CODE[:12], SNAPSHOT_DOCS[:12]))
        return 1

    errors += check_snapshot_anchors()

    matrix_errors, counts = check_conflict_matrix(list_text, csv_text)
    errors += matrix_errors

    parents = git("show", "-s", "--format=%P", MERGE).split()
    final_base = git("merge-base", SNAPSHOT_CODE, UPSTREAM)
    errors += check_graph(parents, git("merge-base", parents[0], parents[1]) if len(parents) == 2 else "", final_base)

    changed = git("diff", "--name-only", CI_TESTED + ".." + SNAPSHOT_CODE).splitlines()
    errors += check_ci_set(changed)

    errors += check_gitlinks(CLIENT_PINS, lock_text)
    errors += check_facts(facts_text, changed)

    print("round-1 code snapshot:", SNAPSHOT_CODE)
    print("round-1 closure commit:", SNAPSHOT_DOCS)
    print("conflict rows:", len(load_conflicts(list_text, csv_text)[1]), "categories:", counts)
    print("merge parents:", parents)
    print("CI change set:", changed)
    if errors:
        for e in errors:
            print("FAIL:", e)
        return 1
    print("PASS: the round-1 closure facts are consistent at the recorded snapshot")
    return 0


def self_test():
    list_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/round1-main-merge-conflicts.txt")
    csv_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/ROUND1-MERGE-CONFLICT-RESOLUTION.csv")
    facts_text = snapshot_text(SNAPSHOT_DOCS, "docs/fork/ROUND1-FINAL-FACTS.json")
    lock_text = snapshot_text(SNAPSHOT_CODE, "release/source-lock.json")
    if list_text is None or csv_text is None or facts_text is None or lock_text is None:
        print("SELFTEST FAIL: the closure files are not present in the recorded snapshot")
        return 1
    _, rows = load_conflicts(list_text, csv_text)
    failures = 0

    def as_csv(matrix_rows):
        buffer = io.StringIO()
        writer = csv.DictWriter(buffer, fieldnames=list(rows[0].keys()))
        writer.writeheader()
        writer.writerows(matrix_rows)
        return buffer.getvalue()

    def expect_error(name, errors):
        nonlocal failures
        if errors:
            print("SELFTEST PASS:", name, "->", errors[0])
        else:
            print("SELFTEST FAIL:", name, "was accepted")
            failures += 1

    # 1 duplicate path
    expect_error("duplicate path", check_conflict_matrix(list_text, as_csv(rows + [rows[0]]))[0])

    # 2 missing path
    expect_error("missing path", check_conflict_matrix(list_text, as_csv(rows[:-1]))[0])

    # 3 bad category
    bad_rows = [dict(row) for row in rows]
    bad_rows[0]["resolution"] = "BOGUS"
    expect_error("unknown category", check_conflict_matrix(list_text, as_csv(bad_rows))[0])

    # 4 non-doc CI change
    expect_error("non-doc CI change", check_ci_set(["docs/fork/a.md", "protocol/direct/outbound.go"]))

    # 5 wrong gitlink
    expect_error("wrong gitlink", check_gitlinks({"clients/android": "deadbeef"}, lock_text))

    # 6 wrong final merge-base
    real_parents = git("show", "-s", "--format=%P", MERGE).split()
    expect_error("wrong final merge-base", check_graph(real_parents, PRE_MERGE, "c" * 40))

    if failures:
        print("SELFTEST FAILED:", failures, "case(s) accepted")
        return 1
    print("SELFTEST PASS: all injected inconsistencies were rejected")
    return 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    sys.exit(self_test() if args.self_test else normal())
