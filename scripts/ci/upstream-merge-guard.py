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
3. the ledger is closed: no pending recheck, no LOST, no unreasoned rejection; every row's
   category is one of the frozen vocabulary; the summary counts equal the per-row counts
4. the patch-id inventory agrees with the ledger, computed with `--first-parent` only
5. is-ancestor(upstream, merge)
6. rev-list --count(merge..upstream) == 0
7. every `MATCHED-H` + `STILL-PRESENT` row still reverse-applies to the first-parent tree.
   This is the check that makes the ledger's presence claims mechanical: history having a
   corresponding commit is not the same as the tree still carrying it.
8. the ledger's own `Frozen objects` section names the `--upstream` and `--range-base` this run
   was given. A ledger written for one range cannot validate a merge that claims another.

Usage:
    python scripts/ci/upstream-merge-guard.py --merge <sha> --upstream <sha>
        --first-parent <sha> --disposition <ledger.md>
    audit (not a merge gate): add --audit-only [--allow-lost] [--skip-inventory]
    [--no-verify-tree]   (the last two are audit-only)

Exit status 0 means every gate passed; non-zero means a merge commit must not be created from this
state, and the printed reasons say which gate refused.
"""
import argparse
import atexit
import hashlib
import os
import re
import shutil
import subprocess
import sys
import tempfile

CATEGORIES = frozenset((
    "MATCHED-H", "MATCHED-R", "RE-LANDED", "RE-LANDED-PARTIAL", "DONE-PRESENT",
    "DEFERRED-PIN-CHAIN", "DEFERRED-DESIGN", "DEFERRED-DEVICE", "PIN-CHAIN-PRIORITY",
    "UNVERIFIED", "SAMPLED-NOT-RECHECKED", "LOST-BY-OURS-MERGE", "FORK-FIX-LOST", "FORK-KEPT",
))
FROZEN_RANGE = re.compile(r"^\| *Range base \(F0\) *\| *`([0-9a-f]{40})` *\| *$")
FROZEN_UPSTREAM = re.compile(r"^\| *Upstream \(U0\) *\| *`([0-9a-f]{40})` *\| *$")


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
ANCHOR_CLAIM = re.compile(r"anchor=`([^`]+)`\|`([^`]+)`")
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


def frozen_objects(path):
    """The F0/U0 the ledger says it was written for, read from its own Frozen objects section.

    Returns (range_base, upstream) or (None, None). The guard compares these against the
    revisions it was invoked with: a ledger for a different range must not validate a merge.
    """
    range_base = upstream = None
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.rstrip("\n")
            match = FROZEN_RANGE.match(line)
            if match:
                range_base = match.group(1)
            match = FROZEN_UPSTREAM.match(line)
            if match:
                upstream = match.group(1)
    return range_base, upstream


def reverse_applies(tree, patch, paths):
    """Does `git apply --reverse` of this patch apply to `tree`?

    Neither the caller's working directory nor its index takes part. `git apply --cached` implies
    `--index`, which rejects a patch when the index and the working tree disagree, so a temporary
    index seeded with `read-tree` is not enough on its own: the patched paths are materialised into
    a temporary working tree as well, and only those paths. That makes the answer about the
    committed tree object, which is the only thing this gate is entitled to judge - a checkout the
    runner happened to dirty must not be able to change a refusal into a pass.
    """
    root = tempfile.mkdtemp(prefix="upstream-merge-guard-")
    try:
        index = os.path.join(root, "index")
        worktree = os.path.join(root, "wt")
        os.makedirs(worktree)
        env = dict(os.environ, GIT_INDEX_FILE=index, GIT_WORK_TREE=worktree)
        if subprocess.run(("git", "read-tree", tree), env=env,
                          capture_output=True).returncode != 0:
            return False, "cannot read tree " + tree[:10]
        for path in paths:
            blob = subprocess.run(("git", "cat-file", "blob", "%s:%s" % (tree, path)),
                                  capture_output=True)
            if blob.returncode != 0:
                continue
            destination = os.path.join(worktree, *path.split("/"))
            os.makedirs(os.path.dirname(destination) or worktree, exist_ok=True)
            with open(destination, "wb") as handle:
                handle.write(blob.stdout)
        result = subprocess.run(("git", "apply", "--reverse", "--check", "--cached",
                                 "--whitespace=nowarn"), input=patch.encode(), env=env,
                                capture_output=True)
        return result.returncode == 0, result.stderr.decode("utf-8", "replace").strip()
    finally:
        shutil.rmtree(root, ignore_errors=True)


def show_patch(sha, paths):
    """The upstream commit's diff, byte-exact.

    Deliberately not routed through `git()`: that helper strips stdout, and a patch whose last
    line lost its newline is rejected by `git apply` as "corrupt patch", which would read as a
    real tree mismatch.
    """
    result = subprocess.run(["git", "show", "--no-color", "--no-ext-diff", "--format=", sha,
                             "--"] + list(paths), capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    return result.stdout if result.returncode == 0 else None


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


def baseline_check(args):
    """Check the PR's OLD base without asking it to satisfy the new round's ledger.

    The old baseline is the target branch's tip before this round's absorption. It cannot pass the new
    round's tree gates - by construction it predates the patches the candidate adds - so running the
    strict content gate on it refutes the wrong object. What has to be true of the baseline is:

      * it is still the actual remote tip of the target ref and the PR's base (an approval for a
        target that has since moved, or for another ref, is not an approval for this write);
      * the candidate retains it (the baseline is an ancestor of the candidate); and
      * its new-upstream difference set is computed FROM THAT OLD BASELINE, not from this round's F0.

    This mode emits no approval fields and reads no disposition ledger: it is deliberately not a
    content gate. The strict candidate gate is the only --premerge run that can produce an approval.
    """
    failures = []

    baseline = (args.check_baseline or "").strip()
    if not re.match(r"^[0-9a-fA-F]{40}$", baseline):
        failures.append("--check-baseline is not a 40-hex revision: %r" % baseline)
        baseline = ""
    else:
        code, resolved, _ = git("rev-parse", "--verify", "--quiet", baseline + "^{commit}")
        if code != 0:
            failures.append("the old baseline %s is not a commit in this clone" % baseline)
            baseline = ""
        else:
            baseline = resolved

    target_ref = (args.premerge_target_name or args.premerge_target or "").strip()
    if not target_ref:
        failures.append("no target ref: pass --premerge-target-name refs/heads/<branch>")
    elif not target_ref.startswith("refs/heads/"):
        failures.append("the target ref %r is not a branch ref (refs/heads/<branch>)" % target_ref)

    remote_sha = ""
    if target_ref.startswith("refs/heads/"):
        code, out, err = git("ls-remote", "--exit-code", "origin", target_ref)
        if code != 0:
            failures.append("cannot read %s from origin: %s" % (target_ref, err or "no such ref"))
        else:
            for line in out.splitlines():
                fields = line.split()
                if len(fields) == 2 and fields[1] == target_ref:
                    remote_sha = fields[0]
                    break
            if not remote_sha:
                failures.append("origin did not report %s" % target_ref)
    if baseline and remote_sha and remote_sha != baseline:
        failures.append("the baseline has moved: the PR base is %s but origin %s is now %s"
                        % (baseline[:10], target_ref, remote_sha[:10]))

    candidate_input = (args.candidate or "").strip()
    candidate = ""
    if not candidate_input:
        failures.append("no candidate: pass --candidate <commit> so the baseline can be checked as its ancestor")
    else:
        code, resolved, _ = git("rev-parse", "--verify", "--quiet", candidate_input + "^{commit}")
        if code != 0:
            failures.append("the candidate %s is not a commit in this clone" % candidate_input)
        else:
            candidate = resolved
    if baseline and candidate and not is_ancestor(baseline, candidate):
        failures.append("the candidate does not retain the baseline: %s is not an ancestor of %s"
                        % (baseline[:10], candidate[:10]))

    upstream = ""
    code, resolved, _ = git("rev-parse", "--verify", "--quiet", args.upstream + "^{commit}")
    if code != 0:
        failures.append("the upstream %s is not a commit in this clone" % args.upstream)
    else:
        upstream = resolved

    new_count = None
    new_nonmerge = None
    new_set_digest = ""
    if baseline and upstream:
        rev_range = "%s..%s" % (baseline, upstream)
        code, out, _ = git("rev-list", "--count", rev_range)
        if code == 0 and out.isdigit():
            new_count = int(out)
        else:
            failures.append("cannot count the new upstream set %s" % rev_range)
        code, out, _ = git("rev-list", "--no-merges", "--count", rev_range)
        if code == 0 and out.isdigit():
            new_nonmerge = int(out)
        else:
            failures.append("cannot count the new non-merge upstream set %s" % rev_range)
        code, out, _ = git("rev-list", rev_range)
        if code == 0:
            listed = sorted(line for line in out.splitlines() if line)
            new_set_digest = hashlib.sha256("\n".join(listed).encode("utf-8")).hexdigest()

    print("baseline-check: target ref %s" % (target_ref or "<missing>"))
    print("baseline-check: recorded PR base %s" % (baseline or args.check_baseline or "<missing>"))
    print("baseline-check: remote tip %s" % (remote_sha or "<unreadable>"))
    print("baseline-check: candidate %s" % (candidate or candidate_input or "<missing>"))
    print("baseline-check: upstream %s" % (upstream or args.upstream or "<missing>"))
    print("baseline-check-pr-base=%s" % (baseline or args.check_baseline or "<missing>"))
    print("baseline-check-target=%s" % (target_ref or "<missing>"))
    print("baseline-check-remote=%s" % (remote_sha or "<missing>"))
    print("baseline-check-candidate=%s" % (candidate or candidate_input or "<missing>"))
    print("baseline-check-upstream=%s" % (upstream or args.upstream or "<missing>"))
    print("baseline-check-upstream-count=%s"
          % (new_count if new_count is not None else "<unknown>"))
    print("baseline-check-upstream-nonmerge-count=%s"
          % (new_nonmerge if new_nonmerge is not None else "<unknown>"))
    print("baseline-check-upstream-set-sha256=%s" % (new_set_digest or "<unknown>"))
    print("baseline-check: no old-tree content audit is run; this round's ledger judges only the candidate")
    if failures:
        print("REFUSED: baseline check failed")
        for failure in failures:
            print("  -", failure)
        print("baseline-check=REFUSED")
        return 1
    print("baseline-check=PASS")
    return 0


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--merge", help="the two-parent merge commit to validate")
    parser.add_argument("--premerge-target-name",
                        help="the ref name the landing would move, recorded as premerge-target=. A sha alone "
                             "cannot tell two branches with the same tip apart.")
    parser.add_argument("--premerge-baseline",
                        help="the commit the landing will move FROM, as a literal revision. The premerge "
                             "output records it as premerge-base=, which is what a landing checks the "
                             "target against.")
    parser.add_argument("--premerge-target",
                        help="the branch the landing will move. When given, the premerge output records its "
                             "tip as the baseline this approval was issued against, so a landing can refuse "
                             "an approval for a branch that has moved since.")
    parser.add_argument("--check-baseline", metavar="OLD_BASE",
                        help="PR precheck only: verify the OLD baseline is the remote tip of the target ref, "
                             "is an ancestor of --candidate, and report the upstream set since that old "
                             "baseline. This is not a content gate and emits no approval fields.")
    parser.add_argument("--candidate",
                        help="with --check-baseline: the candidate commit that must retain the old baseline")
    parser.add_argument("--premerge", metavar="PROJECT_REF",
                        help="build the prospective merge from this real product ref and judge it: the "
                             "tree is the ref's tree, the first parent is the ref, and the second parent "
                             "is --upstream. This is the strict pre-merge path: it judges the object a "
                             "merge would create, from the objects that exist, instead of an existing "
                             "merge after the fact.")
    parser.add_argument("--upstream", required=True, help="the upstream commit that must become an ancestor")
    parser.add_argument("--first-parent", help="the product tip the merge keeps; with --premerge it is "
                                               "derived from the product ref")
    parser.add_argument("--disposition", help="DISPOSITION-*.md")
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
    parser.add_argument("--expect-tree", dest="expect_tree",
                        help="require the judged object's tree to be this sha. A pre-merge run records the "
                             "tree it approved; the merge entry passes it back here, so what lands is the "
                             "object that was judged rather than an object that merely resembles it.")
    parser.add_argument("--audit-only", action="store_true",
                        help="audit mode: permits --allow-lost and --skip-inventory, never a merge gate")
    parser.add_argument("--verify-tree", dest="verify_tree", action="store_true", default=True,
                        help="gate 7: re-run the reverse-apply check on every MATCHED-H row whose "
                             "decision says STILL-PRESENT (default)")
    parser.add_argument("--no-verify-tree", dest="verify_tree", action="store_false",
                        help="audit only: skip gate 7. The ledger's presence claims then rest on "
                             "the author's word, which is what gate 7 exists to replace")
    args = parser.parse_args()
    if args.check_baseline:
        if args.premerge:
            parser.error("--check-baseline and --premerge are separate runs; choose one")
        return baseline_check(args)
    if not args.disposition:
        parser.error("--disposition is required unless --check-baseline is used")
    if args.premerge:
        # Resolve the product ref and synthesise the merge object it would produce. Nothing is written to
        # a ref: `commit-tree` returns an id, and every gate then reads that object like any other.
        code, resolved_project, _ = git("rev-parse", args.premerge)
        if code != 0:
            print("REFUSED: --premerge %s is not a revision" % args.premerge)
            return 1
        resolved_project = resolved_project.strip()
        tree = tree_of(resolved_project)
        if not tree:
            print("REFUSED: cannot resolve a tree for %s" % resolved_project[:10])
            return 1
        code, prospective, stderr = git("commit-tree", tree, "-p", resolved_project,
                                        "-p", args.upstream, "-m",
                                        "premerge: %s + %s" % (resolved_project[:10], args.upstream[:10]))
        if code != 0:
            print("REFUSED: cannot create the prospective merge: %s" % stderr)
            return 1
        prospective = prospective.strip()
        # A commit nothing points at can be pruned by the auto-gc a later git command triggers, and then
        # gate 2b reads a missing object and refuses for the wrong reason. A temporary ref keeps it alive
        # for the length of the run and is removed on exit.
        hold = "refs/jiejiebox/premerge-%s" % prospective[:12]
        git("update-ref", hold, prospective)
        atexit.register(lambda: git("update-ref", "-d", hold))
        args.merge = prospective
        args.first_parent = resolved_project
        print("premerge: judging %s (tree of %s, second parent %s)"
              % (prospective[:10], resolved_project[:10], args.upstream[:10]))
        print("premerge-candidate=%s" % resolved_project)
        # The baseline is the tip the landing will move FROM: either a ref whose current value is read, or
        # a literal sha the caller already knows (the PR path knows its base and does not want a lookup).
        baseline = ""
        if args.premerge_baseline:
            resolved_code, resolved_baseline, _ = git("rev-parse", args.premerge_baseline)
            if resolved_code != 0:
                print("REFUSED: --premerge-baseline %s is not a revision" % args.premerge_baseline)
                return 1
            baseline = resolved_baseline.strip()
        elif args.premerge_target:
            resolved_code, resolved_baseline, _ = git("rev-parse", args.premerge_target)
            if resolved_code != 0:
                print("REFUSED: --premerge-target %s is not a revision" % args.premerge_target)
                return 1
            baseline = resolved_baseline.strip()
        if baseline:
            print("premerge-base=%s" % baseline)
        target_name = args.premerge_target_name or args.premerge_target
        if target_name:
            print("premerge-target=%s" % target_name)
        print("premerge-tree=%s" % tree)
        print("premerge-upstream=%s" % args.upstream)
    if not args.merge:
        parser.error("one of --merge or --premerge is required")
    if not args.first_parent:
        parser.error("--first-parent is required unless --premerge derives it")

    failures = []
    notes = []

    if args.audit_only:
        notes.append("audit mode: --allow-lost/--skip-inventory are permitted; this run cannot gate a merge")
    elif args.allow_lost:
        failures.append("--allow-lost is audit-only; it cannot be used for a merge decision")
    if not args.verify_tree and not args.audit_only:
        failures.append("gate 7: --no-verify-tree is audit-only; a merge decision must re-check that "
                        "every STILL-PRESENT row is still in the tree")

    # 1. the merge's tree must be the first parent's tree, byte for byte
    merge_tree = tree_of(args.merge)
    parent_tree = tree_of(args.first_parent)
    if merge_tree is None or parent_tree is None:
        failures.append("cannot resolve a tree for %s or %s" % (args.merge[:10], args.first_parent[:10]))
    elif merge_tree != parent_tree:
        failures.append("gate 1: merge tree %s != first-parent tree %s" % (merge_tree[:10], parent_tree[:10]))
    else:
        notes.append("gate 1: tree unchanged (%s)" % merge_tree[:10])

    # 1b. the judged object's tree must be the one a pre-merge run approved. Two runs that each
    # synthesise an object from their own tree are two different objects; naming the tree is what makes
    # "judged" and "landed" the same thing.
    if args.expect_tree:
        expected_tree = args.expect_tree.strip()
        actual_tree = tree_of(args.merge)
        if actual_tree != expected_tree:
            failures.append("gate 1b: the judged object's tree is %s, but the approved tree is %s"
                            % ((actual_tree or "?")[:10], expected_tree[:10]))
        else:
            notes.append("gate 1b: tree is the approved one (%s)" % expected_tree[:10])
            # The approved tree, in full and in one line, so a later step can read it without parsing
            # prose. A ten-character note cannot be matched by a reader that expects a whole sha.
            print("approved-tree=%s" % expected_tree)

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

    # 2b. the merge's SECOND parent must be the frozen upstream object. Gate 5 asks whether U0 is an
    # ancestor of the merge, and after the 2026-12-11 ancestry markers it is an ancestor of the tip
    # before the merge even exists - so ancestry cannot say which object the merge actually absorbed.
    # The second parent is that object. A merge that names some other branch has not merged U0 however
    # its ancestry graph looks.
    if code == 0:
        second_code, second_parent_of_merge, _ = git("rev-parse", args.merge + "^2")
        _, resolved_upstream_arg, _ = git("rev-parse", args.upstream)
        if second_code != 0:
            if args.audit_only:
                # A pre-merge audit names a synthesised object: it exists to ask the row and tree
                # questions before any merge is created, so "no second parent yet" is the expected
                # state rather than a refusal. The strict path is where the real merge is checked.
                notes.append("gate 2b: audit object %s has no second parent; the strict path checks "
                             "the real merge's second parent against U0" % args.merge[:10])
            else:
                failures.append("gate 2b: %s is not a two-parent merge, so it absorbed no upstream object"
                                % args.merge[:10])
        elif second_parent_of_merge != resolved_upstream_arg:
            failures.append("gate 2b: merge's second parent is %s, expected the frozen upstream %s"
                            % (second_parent_of_merge[:10], resolved_upstream_arg[:10]))
        else:
            notes.append("gate 2b: second parent is the frozen upstream (%s)"
                         % second_parent_of_merge[:10])

    # 3. the ledger must be closed, row by row - a summary can say LOST 0 while rows say pending
    counts = {}
    if not os.path.isfile(args.disposition):
        failures.append("gate 3: ledger %s not found" % args.disposition)
    else:
        counts, owing, deferred = ledger_status(args.disposition)
        rows = ledger_rows(args.disposition)
        total_rows = sum(counts.values())
        # 3a. the category column is part of the contract, not free text. A typo such as
        # MATCHED-X used to fall through every branch below and pass as if it had been judged.
        row_counts = {}
        for upstream_sha, disposition, _decision in rows:
            if disposition not in CATEGORIES:
                failures.append("gate 3: %s uses category %s, which is not in the frozen vocabulary"
                                % (upstream_sha[:10], disposition))
            row_counts[disposition] = row_counts.get(disposition, 0) + 1
        # 3b. the summary is a census of the rows. When the two disagree the ledger has two
        # answers to the same question and neither can be trusted as the count.
        for category in sorted(set(counts) | set(row_counts)):
            if counts.get(category, 0) != row_counts.get(category, 0):
                failures.append("gate 3: summary says %s=%d but the rows have %d"
                                % (category, counts.get(category, 0), row_counts.get(category, 0)))
        if total_rows != len(rows):
            failures.append("gate 3: the summary counts sum to %d but the ledger has %d rows"
                            % (total_rows, len(rows)))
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
            if total == 0:
                # The first parent already contains the upstream tip, so `first_parent..upstream` is
                # empty and there is no upstream commit to inventory. That is the state this gate is
                # normally asked about - the ancestry has already been recorded - and an empty range
                # cannot be a lower bound on anything. Gate 7 re-reads the tree, which is what still
                # has to hold here.
                notes.append("gate 4: %s already contains %s, so there is no upstream range left to "
                             "inventory; the per-commit tree claims are re-checked by gate 7"
                             % (args.first_parent[:10], args.upstream[:10]))
            else:
                if matched_fp == 0 and matched_all == 0:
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

    # 7. the tree still carries what the ledger says it carries. This is the whole point: a
    # patch-id counterpart, an ancestry path and a row of prose can all survive a revert, and on
    # 2026-11-28 they did. Only re-reading the tree can tell the difference.
    checked_tree = 0
    if args.verify_tree and os.path.isfile(args.disposition):
        tree = resolved_first_parent or args.first_parent
        for upstream_sha, disposition, decision in ledger_rows(args.disposition):
            if disposition != "MATCHED-H" or not decision.startswith("STILL-PRESENT"):
                continue
            code, out, _ = git("diff-tree", "--no-commit-id", "--name-only", "-r", upstream_sha)
            if code != 0:
                failures.append("gate 7: %s names an upstream commit this clone does not have"
                                % upstream_sha)
                continue
            paths = [path for path in out.splitlines() if path]
            if not paths:
                failures.append("gate 7: %s is claimed STILL-PRESENT but changes no path"
                                % upstream_sha[:10])
                continue
            patch = show_patch(upstream_sha, paths)
            if not patch or not patch.strip():
                failures.append("gate 7: %s is claimed STILL-PRESENT but produces no patch"
                                % upstream_sha[:10])
                continue
            applies, error = reverse_applies(tree, patch, paths)
            checked_tree += 1
            if not applies:
                failures.append("gate 7: %s is claimed STILL-PRESENT but its patch no longer "
                                "reverse-applies to %s (%s)"
                                % (upstream_sha[:10], tree[:10],
                                   (error.splitlines() or [""])[0]))
        # 7b. REWRITTEN-EQUIVALENT claims the opposite of STILL-PRESENT - the upstream patch no
        # longer applies because the behaviour was rewritten - so it is checked the other way round,
        # and the rewrite it names must be on the product line. The command is cheap and it is the
        # only mechanical difference between a rewrite and a revert nobody noticed.
        rewrites_checked = 0
        # The product line is a chain, and a rewrite has to be on it: `rev-list --first-parent`
        # enumerates exactly that, so membership is a set lookup rather than a second ancestry walk.
        _, first_parent_list, _ = git("rev-list", "--first-parent", tree)
        first_parent_chain = set(line for line in first_parent_list.splitlines() if line)
        for upstream_sha, disposition, decision in ledger_rows(args.disposition):
            if disposition != "MATCHED-H" or not decision.startswith("REWRITTEN-EQUIVALENT"):
                continue
            rewrite = re.search(r"rewrite=([0-9a-f]{7,40})", decision)
            if not rewrite:
                failures.append("gate 7b: %s is claimed REWRITTEN-EQUIVALENT without naming the "
                                "rewrite commit (decision: %s)"
                                % (upstream_sha[:10], decision[:80]))
                continue
            rewrite_sha = rewrite.group(1)
            if git("merge-base", "--is-ancestor", rewrite_sha, tree)[0] != 0:
                failures.append("gate 7b: %s cites rewrite %s, which is not an ancestor of %s"
                                % (upstream_sha[:10], rewrite_sha[:10], tree[:10]))
                continue
            _, resolved_rewrite, _ = git("rev-parse", rewrite_sha)
            if resolved_rewrite not in first_parent_chain:
                failures.append("gate 7b: %s cites rewrite %s, which is not on the first-parent "
                                "chain of %s: a rewrite off the product line cannot explain the "
                                "tree's state" % (upstream_sha[:10], rewrite_sha[:10], tree[:10]))
                continue
            code, out, _ = git("diff-tree", "--no-commit-id", "--name-only", "-r", upstream_sha)
            if code != 0:
                failures.append("gate 7b: %s names an upstream commit this clone does not have"
                                % upstream_sha)
                continue
            paths = [path for path in out.splitlines() if path]
            patch = show_patch(upstream_sha, paths) if paths else ""
            if not patch or not patch.strip():
                failures.append("gate 7b: %s is claimed REWRITTEN-EQUIVALENT but produces no patch"
                                % upstream_sha[:10])
                continue
            applies, _ = reverse_applies(tree, patch, paths)
            rewrites_checked += 1
            if applies:
                failures.append("gate 7b: %s is claimed REWRITTEN-EQUIVALENT but its patch still "
                                "reverse-applies to %s, so the row is a STILL-PRESENT claim in the "
                                "wrong column" % (upstream_sha[:10], tree[:10]))
                continue
            # 7e. Every rewrite row has to name a concrete piece of this tree, and that piece has to be
            # there. R13's point about 7d: 'one added line matched' is a weak threshold that a short line
            # can satisfy by accident, and it says nothing row by row. The anchor is a path plus a line
            # of the replacement that the row's author picked, so the check is per row and it names what
            # it verified.
            anchor_match = ANCHOR_CLAIM.search(decision)
            if not anchor_match:
                failures.append("gate 7e: %s is claimed REWRITTEN-EQUIVALENT without an "
                                "'anchor=`<path>`|`<line>`' naming the content it is verified against"
                                % upstream_sha[:10])
                continue
            anchor_path, anchor_line = anchor_match.group(1), anchor_match.group(2)
            code, anchor_content, _ = git("show", "%s:%s" % (tree, anchor_path))
            if code != 0:
                failures.append("gate 7e: %s names anchor path %s, which is not in %s"
                                % (upstream_sha[:10], anchor_path, tree[:10]))
            elif anchor_line not in anchor_content:
                failures.append("gate 7e: %s names anchor %.60s, which is not in %s at %s"
                                % (upstream_sha[:10], anchor_line, anchor_path, tree[:10]))
            # 7c. A rewrite has to be a rewrite, not a revert. The patch no longer applying is
            # consistent with the change having been undone, and R12 asked for the positive half: the
            # lines the upstream commit removed must be gone from the tree. Only substantial lines are
            # compared - a line of punctuation or a bare brace says nothing about behaviour.
            removed = [line[1:].strip() for line in patch.splitlines()
                       if line.startswith("-") and not line.startswith("---")]
            removed = [line for line in removed if len(line) >= 12]
            if not removed:
                continue
            for target in paths:
                code, content, _ = git("show", "%s:%s" % (tree, target))
                if code != 0 or not content:
                    continue
                present = [line for line in removed if line in content]
                if present:
                    failures.append("gate 7c: %s is claimed REWRITTEN-EQUIVALENT but %d removed "
                                    "line(s) are still in %s at %s (first: %.60s)"
                                    % (upstream_sha[:10], len(present), target, tree[:10], present[0]))
            # 7d. The residue check is only half of it: R12-A1 asked for the replacement to be shown
            # valid, not just for the old content to be gone. The replacement is the upstream change's
            # own added content, carried forward by the rewrite - so at least one of those added lines
            # has to be in the tree at the paths the commit touched. A revert of the rewrite leaves the
            # upstream patch unable to apply and the removed lines absent, and 7b and 7c would both
            # still pass; this is the half that notices.
            added = [line[1:].strip() for line in patch.splitlines()
                     if line.startswith("+") and not line.startswith("+++")]
            added = [line for line in added if len(line) >= 12]
            if not added:
                continue
            carried = 0
            for target in paths:
                code, content, _ = git("show", "%s:%s" % (tree, target))
                if code != 0 or not content:
                    continue
                carried += sum(1 for line in added if line in content)
            if carried == 0:
                failures.append("gate 7d: %s is claimed REWRITTEN-EQUIVALENT but none of its %d added "
                                "line(s) are in %s: the replacement was not kept, so the rewrite claim "
                                "has no content behind it" % (upstream_sha[:10], len(added), tree[:10]))
        if rewrites_checked:
            notes.append("gate 7b: %d REWRITTEN-EQUIVALENT rows re-verified against the first-parent "
                         "tree %s" % (rewrites_checked, (resolved_first_parent or args.first_parent)[:10]))
        if checked_tree:
            notes.append("gate 7: %d STILL-PRESENT rows re-verified against the first-parent tree %s"
                         % (checked_tree, (resolved_first_parent or args.first_parent)[:10]))
        else:
            notes.append("gate 7: no MATCHED-H row claims STILL-PRESENT, so there is nothing to "
                         "re-verify")
    elif not args.verify_tree:
        notes.append("gate 7: SKIPPED (audit only); the ledger's tree claims were not re-checked")

    # 8. the ledger's own frozen objects are the ones this run was given
    if os.path.isfile(args.disposition):
        ledger_range, ledger_upstream = frozen_objects(args.disposition)
        if ledger_range is None or ledger_upstream is None:
            failures.append("gate 8: the ledger's Frozen objects section does not name both F0 and "
                            "U0; a ledger that does not say which range it describes cannot "
                            "validate a merge")
        else:
            _, resolved_upstream, _ = git("rev-parse", args.upstream)
            if resolved_upstream != ledger_upstream:
                failures.append("gate 8: --upstream %s is not the ledger's frozen U0 %s"
                                % (resolved_upstream[:10] or args.upstream,
                                   ledger_upstream[:10]))
            if not args.range_base:
                failures.append("gate 8: the ledger names F0 %s but --range-base was not given"
                                % ledger_range[:10])
            else:
                _, resolved_range, _ = git("rev-parse", args.range_base)
                if resolved_range != ledger_range:
                    failures.append("gate 8: --range-base %s is not the ledger's frozen F0 %s"
                                    % (resolved_range[:10] or args.range_base,
                                       ledger_range[:10]))
            if (resolved_upstream == ledger_upstream and args.range_base
                    and git("rev-parse", args.range_base)[1].strip() == ledger_range):
                notes.append("gate 8: the ledger's frozen objects are the revisions this run was "
                             "given (%s..%s)" % (ledger_range[:10], ledger_upstream[:10]))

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
    if args.premerge and not args.audit_only:
        # Only a strict --premerge run that reached the end of every gate emits this. The approval
        # reader requires it, so a failed, truncated or audit-only precheck record is never an approval
        # even if its coordinate fields were printed before the gates ran.
        print("precheck-verdict=PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())
