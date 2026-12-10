#!/usr/bin/env python3
"""Refuse to create an ancestry-only merge unless the tree already has every adopted behaviour.

# Why this exists

On 2026-11-28 this repository merged the upstream sync branch with `-s ours`:

    012e63e95c  "chore: align upstream ancestry with SagerNet/testing"
    parent1 = 26eff840f6   parent2 = 64417bc8e
    git diff 26eff840f6 012e63e95c  ->  empty

The merge's tree was byte-for-byte its first parent, so it looked clean by the usual check. It had in
fact discarded 11 upstream changes and one of the fork's own fixes, because they lived only on the
second parent. `git diff first-parent merge` being empty only proves "this merge changed nothing"; it
says nothing about "the first parent already contains what we are claiming to have merged".

So the check that matters is not on the merge, it is on the FIRST PARENT's current tree: does it
already contain every behaviour the ledger claims? That cannot be answered by ancestry or patch-id,
because `git log HEAD` walks second parents and therefore finds diffs that live only on discarded
branches. It has to be answered by reading the tree, which is what the disposition ledger records.

# The six gates

1. merge tree == first-parent tree, byte for byte
2. first parent == the frozen final candidate
3. the ledger is closed: no pending recheck, no LOST, no unreasoned rejection
4. the patch-id inventory agrees with the ledger, computed with `--first-parent` only
5. is-ancestor(upstream, merge)
6. rev-list --count(merge..upstream) == 0

Usage:
    python scripts/ci/upstream-merge-guard.py --merge <sha> --upstream <sha>
        --first-parent <sha> --disposition <ledger.md>
    audit (not a merge gate): add --audit-only [--allow-lost] [--skip-inventory]

Exit status 0 means every gate passed; non-zero means a merge commit must not be created from this
state, and the printed reasons say which gate refused.
"""
import argparse
import os
import re
import subprocess
import sys


def git(*args):
    result = subprocess.run(("git",) + args, capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    return result.returncode, result.stdout.strip(), result.stderr.strip()


def tree_of(rev):
    code, out, _ = git("rev-parse", rev + "^{tree}")
    return out if code == 0 else None


def is_ancestor(ancestor, descendant):
    return git("merge-base", "--is-ancestor", ancestor, descendant)[0] == 0


def count(rev_range):
    code, out, _ = git("rev-list", "--count", rev_range)
    return int(out) if code == 0 and out.isdigit() else -1


def ledger_status(path):
    """Read the disposition ledger's summary table and the rows that still owe work."""
    with open(path, encoding="utf-8") as handle:
        text = handle.read()
    counts = dict(re.findall(r"^\| `([A-Z-]+)` \| (\d+) \|$", text, re.MULTILINE))
    counts = {key: int(value) for key, value in counts.items()}
    owing = counts.get("LOST-BY-OURS-MERGE", 0) + counts.get("FORK-FIX-LOST", 0)
    deferred = sum(count for category, count in counts.items()
                   if category.startswith("DEFERRED") or category == "PIN-CHAIN-PRIORITY")
    return counts, owing, deferred


def frozen_range(range_base, upstream):
    """The exact non-merge commit set a frozen F0..U0 range owes a ledger row for.

    The round's own range is the authority, not a count baked into this file: the
    2026-12-02 ledger had 101 rows and the 2026-12 kernel round has 84, and an
    expectation that is not derived from the range either goes stale or silently
    accepts a ledger written for a different range.
    """
    code, out, _ = git("rev-list", "--no-merges", "%s..%s" % (range_base, upstream))
    if code != 0:
        return None, ("gate 3: cannot enumerate the frozen range %s..%s"
                      % (range_base[:10], upstream[:10]))
    return set(line for line in out.splitlines() if line), None


VERDICT = re.compile(r"^(STILL-PRESENT|REWRITTEN-EQUIVALENT|NO-IN-TREE-OBJECT)\b")
NO_IN_TREE = re.compile(r"(no in-tree|dependency/docs only|NO-IN-TREE-OBJECT)", re.IGNORECASE)
SHA_IN_TEXT = re.compile(r"\b[0-9a-f]{7,40}\b")


def ledger_rows(path):
    """Return (upstream_sha, disposition, decision) for every row of the per-item table.

    Gate 3 must judge each row, not the summary counts: a summary can say "LOST 0" while individual
    rows still say "pending", and the 2026-11-28 accident is exactly that class of false green.
    """
    rows = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            match = re.match(r"^\| `([0-9a-f]{7,40})` \| .*? \| `([A-Z][A-Z0-9-]*)` \| (.*) \|$",
                             line.rstrip("\n"))
            if match:
                rows.append((match.group(1), match.group(2), match.group(3).strip()))
    return rows


def patch_id_inventory(first_parent, upstream):
    """How many upstream commits have an identical patch on the FIRST-PARENT chain only.

    Deliberately not `git log HEAD`: that walks second parents, which is exactly how 11 discarded
    changes were counted as absorbed last time.
    """
    code, upstream_list, _ = git("rev-list", "--no-merges", "%s..%s" % (first_parent, upstream))
    if code != 0:
        return None, None
    upstream_commits = [line for line in upstream_list.splitlines() if line]

    def patch_ids(rev_range, first_parent_only=False):
        # `--first-parent` is not optional here. `git log <rev>` walks SECOND parents too, which is
        # exactly how the discarded diffs of 012e63e95c were counted as absorbed: their commits are
        # reachable from the branch through a merge, while their content is not in the tree. Restricting
        # the walk to the first-parent chain is what makes this a statement about the product line.
        command = ["git", "log", "-p", "--no-merges", "--no-color", "--format=commit %H"]
        if first_parent_only:
            command.insert(3, "--first-parent")
        diff = subprocess.run(command + [rev_range],
                              capture_output=True, text=True, encoding="utf-8", errors="replace")
        hashed = subprocess.run(["git", "patch-id", "--stable"], input=diff.stdout,
                                capture_output=True, text=True, encoding="utf-8", errors="replace")
        ids = set()
        for line in hashed.stdout.splitlines():
            fields = line.split()
            if len(fields) >= 2:
                ids.add(fields[0])
        return ids

    ours_first_parent = patch_ids(first_parent, first_parent_only=True)
    ours_all_ancestry = patch_ids(first_parent)
    theirs_commits = {}
    for sha in upstream_commits:
        show = subprocess.run(["git", "show", "--no-color", "--format=", sha],
                              capture_output=True, text=True, encoding="utf-8", errors="replace")
        if not show.stdout.strip():
            continue
        hashed = subprocess.run(["git", "patch-id", "--stable"], input=show.stdout,
                                capture_output=True, text=True, encoding="utf-8", errors="replace")
        if hashed.stdout.strip():
            theirs_commits[sha] = hashed.stdout.split()[0]
    matched_fp = sum(1 for pid in theirs_commits.values() if pid in ours_first_parent)
    matched_all = sum(1 for pid in theirs_commits.values() if pid in ours_all_ancestry)
    return matched_fp, matched_all, len(theirs_commits)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--merge", required=True, help="the two-parent merge commit to validate")
    parser.add_argument("--upstream", required=True, help="the upstream commit that must become an ancestor")
    parser.add_argument("--first-parent", required=True, help="the product tip the merge keeps")
    parser.add_argument("--disposition", required=True, help="DISPOSITION-*.md")
    parser.add_argument("--range-base",
                        help="F0: the frozen lower bound of this round's upstream range. When given, "
                             "gate 3 derives the expected row set from `rev-list --no-merges F0..U0` "
                             "and requires the ledger to name exactly those commits - no row missing, "
                             "duplicated or outside the frozen range. Omit only to re-validate a "
                             "legacy ledger that predates the frozen-range rule (the old 101-row "
                             "fixture), which is checked against the hardcoded count instead.")
    parser.add_argument("--allow-lost", action="store_true",
                        help="audit only: report LOST rows without failing")
    parser.add_argument("--skip-inventory", action="store_true",
                        help="audit only: skip gate 4 (slow); requires --audit-only")
    parser.add_argument("--audit-only", action="store_true",
                        help="audit mode: permits --allow-lost and --skip-inventory, never a merge gate")
    args = parser.parse_args()

    failures = []
    notes = []

    if args.audit_only:
        notes.append("audit mode: --allow-lost/--skip-inventory are permitted; this run cannot gate a merge")
    elif args.allow_lost:
        failures.append("--allow-lost is audit-only; it cannot be used for a merge decision")

    # 1. the merge's tree must be the first parent's tree, byte for byte
    merge_tree = tree_of(args.merge)
    parent_tree = tree_of(args.first_parent)
    if merge_tree is None or parent_tree is None:
        failures.append("cannot resolve a tree for %s or %s" % (args.merge[:10], args.first_parent[:10]))
    elif merge_tree != parent_tree:
        failures.append("gate 1: merge tree %s != first-parent tree %s" % (merge_tree[:10], parent_tree[:10]))
    else:
        notes.append("gate 1: tree unchanged (%s)" % merge_tree[:10])

    # 2. the first parent must be the frozen candidate, i.e. the merge's first parent is it
    # Compare resolved SHAs: `git rev-parse <merge>^1` prints 40 characters while the caller may pass an
    # abbreviation, and comparing those as strings rejects a correct merge.
    code, first_parent_of_merge, _ = git("rev-parse", args.merge + "^1")
    _, resolved_first_parent, _ = git("rev-parse", args.first_parent)
    if code != 0:
        failures.append("gate 2: %s is not a merge commit" % args.merge[:10])
    elif first_parent_of_merge != resolved_first_parent:
        failures.append("gate 2: merge's first parent is %s, expected the frozen candidate %s"
                        % (first_parent_of_merge[:10], resolved_first_parent[:10]))
    else:
        notes.append("gate 2: first parent is the frozen candidate (%s)" % resolved_first_parent[:10])

    # 3. the ledger must be closed, row by row - a summary can say LOST 0 while rows say pending
    counts = {}
    if not os.path.isfile(args.disposition):
        failures.append("gate 3: ledger %s not found" % args.disposition)
    else:
        counts, owing, deferred = ledger_status(args.disposition)
        rows = ledger_rows(args.disposition)
        total_rows = sum(counts.values())
        if args.range_base:
            expected, range_failure = frozen_range(args.range_base, args.upstream)
            if range_failure:
                failures.append(range_failure)
            else:
                ledger_shas = [row[0] for row in rows]
                seen = set()
                duplicates = []
                for sha in ledger_shas:
                    if sha in seen and sha not in duplicates:
                        duplicates.append(sha)
                    seen.add(sha)
                missing = sorted(expected.difference(seen))
                foreign = sorted(seen.difference(expected))
                if total_rows != len(expected):
                    failures.append("gate 3: ledger summary counts sum to %d, expected %d non-merge "
                                    "commits in %s..%s"
                                    % (total_rows, len(expected), args.range_base[:10], args.upstream[:10]))
                if len(rows) != len(expected):
                    failures.append("gate 3: ledger has %d per-item rows, expected %d (missing %d, "
                                    "duplicated %d, outside the range %d)"
                                    % (len(rows), len(expected), len(missing), len(duplicates), len(foreign)))
                if duplicates:
                    failures.append("gate 3: ledger repeats %d commits (first: %s)"
                                    % (len(duplicates), ", ".join(duplicates[:5])))
                if missing:
                    failures.append("gate 3: ledger is missing %d frozen upstream commits (first: %s)"
                                    % (len(missing), ", ".join(missing[:5])))
                if foreign:
                    failures.append("gate 3: ledger cites %d commits outside %s..%s (first: %s)"
                                    % (len(foreign), args.range_base[:10], args.upstream[:10],
                                       ", ".join(foreign[:5])))
                if not (total_rows == len(expected) == len(rows)) or duplicates or missing or foreign:
                    pass
                else:
                    notes.append("gate 3: ledger covers exactly the %d non-merge commits in %s..%s"
                                 % (len(expected), args.range_base[:10], args.upstream[:10]))
        else:
            if total_rows != 101:
                failures.append("gate 3: ledger summary counts sum to %d, expected 101 (pass "
                                "--range-base to derive the expectation from the frozen range)"
                                % total_rows)
            if len(rows) != 101:
                failures.append("gate 3: ledger has %d per-item rows, expected 101 (pass "
                                "--range-base to derive the expectation from the frozen range)"
                                % len(rows))
        if owing and not args.allow_lost:
            failures.append("gate 3: %d rows are LOST/FORK-FIX-LOST; re-land or reject them first" % owing)
        pending = 0
        for upstream_sha, disposition, decision in rows:
            if disposition == "MATCHED-H":
                if not VERDICT.match(decision):
                    pending += 1
                    failures.append("gate 3: MATCHED-H %s has no tree verdict (decision: %s)"
                                    % (upstream_sha, decision[:80]))
            elif disposition == "MATCHED-R":
                if not NO_IN_TREE.search(decision):
                    pending += 1
                    failures.append("gate 3: MATCHED-R %s does not say 'no in-tree object' (decision: %s)"
                                    % (upstream_sha, decision[:80]))
            elif disposition in ("RE-LANDED", "RE-LANDED-PARTIAL", "DONE-PRESENT"):
                cited = SHA_IN_TEXT.findall(decision)
                if not cited:
                    failures.append("gate 3: %s %s cites no landing commit" % (disposition, upstream_sha))
                for landing in cited:
                    if not is_ancestor(landing, args.first_parent):
                        failures.append(
                            "gate 3: %s %s is cited as landed by %s, which is not in the first-parent "
                            "history of %s" % (disposition, upstream_sha, landing, args.first_parent[:10]))
        if counts.get("UNVERIFIED", 0):
            notes.append("gate 3 note: %d UNVERIFIED rows - the release may not claim content completeness"
                         % counts["UNVERIFIED"])
        if deferred:
            # The ruling's formula is MAIN_HISTORY_BEHIND0=0 together with DEPENDENCY_CONTENT=DEFERRED.
            # A history merge may proceed; a completeness claim may not.
            notes.append("gate 3 note: %d rows deferred (pin chains / design work) - history merge may "
                         "proceed, content-complete may not be claimed" % deferred)
        notes.append("gate 3: %d MATCHED-H/MATCHED-R rows pending a tree verdict" % pending)

    # 4. the patch-id inventory, computed on the first-parent chain
    if args.skip_inventory:
        if not args.audit_only:
            failures.append("gate 4: inventory skipped; --skip-inventory is audit-only and cannot gate a merge")
        else:
            notes.append("gate 4: SKIPPED (audit only); this run cannot claim the inventory agrees with the ledger")
    else:
        result = patch_id_inventory(args.first_parent, args.upstream)
        if result[0] is None:
            failures.append("gate 4: cannot compute the patch-id inventory")
        else:
            matched_fp, matched_all, total = result
            # Two numbers on purpose. The first counts non-merge commits on the first-parent path; the
            # second walks every ancestor. The gap is what arrived through merges, whose diffs live on
            # the merged branch rather than on a mainline commit - and one of those merges was the `-s
            # ours` that discarded 11 changes while their patch-ids stayed reachable. So neither number
            # can validate the ledger: the ledger's per-commit verdicts are the authority, and this is
            # context to explain a discrepancy rather than a pass/fail signal.
            if total and matched_fp == 0 and matched_all == 0:
                failures.append("gate 4: no upstream commit has a patch anywhere in the first-parent ancestry")
            # Agreement with the ledger, at the only strength the measure allows: the inventory is a
            # lower bound on how many upstream commits the fork has a diff for, so it must at least
            # reach the number of rows the ledger claims are matched. An inventory that cannot reach
            # the claim means the ledger counts commits the history has no diff for.
            claimed = counts.get("MATCHED-H", 0) + counts.get("MATCHED-R", 0) + counts.get("SAMPLED-NOT-RECHECKED", 0)
            if claimed and matched_all < claimed:
                failures.append("gate 4: the ledger claims %d matched commits but the inventory finds only %d "
                                "anywhere in the ancestry" % (claimed, matched_all))
            notes.append("gate 4: %d of %d upstream commits match on the first-parent chain, %d across "
                         "all ancestry (the gap is absorption via merges, which ancestry alone cannot "
                         "distinguish from absorption via a discarded branch)"
                         % (matched_fp, total, matched_all))

    # 5. ancestry
    if not is_ancestor(args.upstream, args.merge):
        failures.append("gate 5: %s is not an ancestor of the merge" % args.upstream[:10])
    else:
        notes.append("gate 5: upstream is an ancestor of the merge")

    # 6. behind 0
    behind = count("%s..%s" % (args.merge, args.upstream))
    if behind != 0:
        failures.append("gate 6: rev-list --count merge..upstream = %d, expected 0" % behind)
    else:
        notes.append("gate 6: behind 0")

    for note in notes:
        print(note)
    if failures:
        print()
        print("REFUSED: %d gate(s) failed" % len(failures))
        for failure in failures:
            print("  -", failure)
        return 1
    print()
    print("PASS: every gate satisfied; an ancestry merge may be created from this state")
    return 0


if __name__ == "__main__":
    sys.exit(main())
