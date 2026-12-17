#!/usr/bin/env python3
"""Negative and positive controls for scripts/ci/upstream-merge-guard.py.

The guard is the only thing standing between this fork and a second 2026-11-28: a merge that
records upstream as an ancestor while the first parent's tree does not carry the work. A guard
that has never been seen to refuse is not evidence of anything - which is why every check below
asserts both the exit code and the sentence that explains the refusal.

The fixture is a throwaway repository, not this one. It builds the exact shape of the accident:

    base -> upstream: U1 adds a.go, U2 adds b.go
    base -> product:  P1 adds a.go, P2 adds b.go        (the content really is there)
    product + upstream -> a merge whose tree is the product's tree  (the -s ours shape)

so the guard is asked to judge a merge that is *legitimate*, and then asked to judge the same
merge with one thing broken at a time:

  * the ledger is missing
  * a category is not in the frozen vocabulary
  * the summary disagrees with the rows
  * a row is left pending
  * the range is not the frozen range
  * a row claims STILL-PRESENT for content the product line no longer has
  * the ledger names a different frozen range
  * --no-verify-tree is asked for outside audit mode
  * a LOST row is present

Run: python scripts/ci/test-upstream-merge-guard.py
Exit 0 only when every control behaves as described.
"""
import os
import shutil
import subprocess
import sys
import tempfile
import importlib.util

GUARD = os.path.join(os.path.dirname(os.path.abspath(__file__)), "upstream-merge-guard.py")
READER = os.path.join(os.path.dirname(os.path.abspath(__file__)), "read-approved-tree.py")
LAND = os.path.join(os.path.dirname(os.path.abspath(__file__)), "land-approved-merge.py")

SUMMARY = """## Summary

| Category | Count |
| --- | --- |
%s

## Per-commit disposition

| Upstream commit | Subject | Category | Tree verdict and evidence |
| --- | --- | --- | --- |
%s
"""


def run(args, cwd):
    return subprocess.run([sys.executable, GUARD] + args, cwd=cwd, capture_output=True, text=True)


def git(cwd, *args):
    result = subprocess.run(("git",) + args, cwd=cwd, capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit("fixture git %s failed: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout.strip()


def commit(cwd, message, files):
    for path, content in files.items():
        full = os.path.join(cwd, path)
        os.makedirs(os.path.dirname(full) or cwd, exist_ok=True)
        # Binary mode on purpose: a text-mode write on Windows turns "\n" into "\r\n", the blob
        # then differs from the patch's line ending, and reverse-apply reports a content mismatch
        # that has nothing to do with what the test is about.
        with open(full, "wb") as handle:
            handle.write(content.encode("utf-8"))
        git(cwd, "add", path)
    git(cwd, "commit", "-q", "-m", message)
    return git(cwd, "rev-parse", "HEAD")


def build_fixture(root):
    """A repository, a legitimate merge, and the two frozen objects it is judged against."""
    git(root, "init", "-q", "-b", "main")
    git(root, "config", "user.email", "guard@example.invalid")
    git(root, "config", "user.name", "guard test")
    git(root, "config", "commit.gpgsign", "false")
    # The runner's global config must not decide what this test measures.
    git(root, "config", "core.autocrlf", "false")
    base = commit(root, "base", {"README.md": "base\n"})

    git(root, "checkout", "-q", "-b", "upstream", base)
    u1 = commit(root, "U1 adds a.go", {"a.go": "package a\n"})
    u2 = commit(root, "U2 adds b.go", {"b.go": "package b\n"})
    upstream = git(root, "rev-parse", "HEAD")

    git(root, "checkout", "-q", "-b", "product", base)
    commit(root, "P1 adds a.go", {"a.go": "package a\n"})
    commit(root, "P2 adds b.go", {"b.go": "package b\n"})
    first_parent = git(root, "rev-parse", "HEAD")

    # Exactly the shape of the 2026-11-28 merge and of the 2026-12-10/11 ancestry records: two
    # parents, tree byte-for-byte the first parent's tree.
    tree = git(root, "rev-parse", first_parent + "^{tree}")
    merge = git(root, "commit-tree", tree, "-p", first_parent, "-p", upstream,
                "-m", "merge: record upstream as an ancestor (tree unchanged)")
    git(root, "update-ref", "refs/heads/product", merge)
    git(root, "checkout", "-q", "product")
    return {"base": base, "u1": u1, "u2": u2, "upstream": upstream,
            "first_parent": first_parent, "merge": merge}


def ledger(path, base, upstream, rows, summary=None):
    """Write a ledger fixture. `rows` is [(sha, subject, category, decision)]."""
    counts = {}
    for _, _, category, _ in rows:
        counts[category] = counts.get(category, 0) + 1
    if summary is None:
        summary = "\n".join("| `%s` | %d |" % (category, count)
                            for category, count in sorted(counts.items()))
    body = "\n".join("| `%s` | %s | `%s` | %s |" % row for row in rows)
    text = ("# Disposition ledger fixture\n\n"
            "## Frozen objects\n\n"
            "| Object | Value |\n"
            "| --- | --- |\n"
            "| Range base (F0) | `%s` |\n"
            "| Upstream (U0) | `%s` |\n"
            "| Non-merge commits in range | `%d` |\n\n" % (base, upstream, len(rows)))
    text += SUMMARY % (summary, body)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write(text)
    return path


def build_reverted_fixture(root):
    """A product line where the upstream removal was put back, and the row still claims the rewrite.

    Its own repository, with exactly one upstream commit, so the ledger's row set matches the frozen
    range and the only thing under test is the tree verdict.
    """
    git(root, "init", "-q", "-b", "main")
    git(root, "config", "user.email", "guard@example.invalid")
    git(root, "config", "user.name", "guard test")
    git(root, "config", "commit.gpgsign", "false")
    git(root, "config", "core.autocrlf", "false")
    # The line has to EXIST before the upstream commit removes it, or the patch is a pure addition and
    # has no removed line to check the tree against.
    base = commit(root, "base", {"README.md": "base\n",
                                 "legacy.go": "// keep\nconst legacyTimeout = 15\n"})

    git(root, "checkout", "-q", "-b", "upstream", base)
    removed = commit(root, "U1 removes the legacy line", {"legacy.go": "// keep\n"})
    upstream = removed

    git(root, "checkout", "-q", "-b", "product", base)
    commit(root, "P1 takes the removal", {"legacy.go": "// keep\n"})
    reverted = commit(root, "P2 puts the legacy line back",
                      {"legacy.go": "// keep\nconst legacyTimeout = 15\n"})
    tree = git(root, "rev-parse", reverted + "^{tree}")
    merge = git(root, "commit-tree", tree, "-p", reverted, "-p", upstream,
                "-m", "merge: record upstream as an ancestor (tree unchanged)")
    git(root, "update-ref", "refs/heads/product", merge)
    git(root, "checkout", "-q", "product")
    return {"base": base, "u3": upstream, "upstream": upstream,
            "first_parent": reverted, "merge": merge}


def still_present_rows(fixture, verdict="STILL-PRESENT"):
    return [
        (fixture["u1"], "U1 adds a.go", "MATCHED-H",
         "%s: reverse-apply ok on `a.go` @" % verdict),
        (fixture["u2"], "U2 adds b.go", "MATCHED-H",
         "%s: reverse-apply ok on `b.go` @" % verdict),
    ]


class Case(object):
    def __init__(self):
        self.failures = []
        self.checks = 0

    def expect(self, name, condition, detail=""):
        self.checks += 1
        if not condition:
            self.failures.append("%s%s" % (name, (": " + detail) if detail else ""))
            print("FAIL  %s%s" % (name, ("\n      " + detail) if detail else ""))
        else:
            print("ok    %s" % name)


def precheck_controls(case):
    """The PR-precheck split: strict candidate gate + separate old-baseline check + one-record reader.

    The old baseline here is genuinely behind: the new absorption patches exist in the candidate's tree
    and not in the base's tree. Running the new round's strict gate on the old tree is the wrong
    question (it refuses), so the workflow must ask it only of the candidate and check the old baseline's
    identity/inheritance separately. Each case below is a refusal (or a pass) that must be mechanical.
    """
    with tempfile.TemporaryDirectory(prefix="upstream-merge-precheck-test-") as work:
        repo = os.path.join(work, "repo")
        os.makedirs(repo)
        fixture = build_fixture(repo)
        base = fixture["base"]
        upstream = fixture["upstream"]
        candidate = fixture["first_parent"]
        tree = git(repo, "rev-parse", candidate + "^{tree}")

        origin = os.path.join(work, "origin.git")
        git(work, "init", "--bare", "-q", origin)
        git(repo, "remote", "add", "origin", origin)
        git(repo, "push", "-q", "origin", "%s:refs/heads/testing" % base)

        good = ledger(os.path.join(work, "DISPOSITION-precheck-good.md"), base, upstream,
                      still_present_rows(fixture))
        target = ["--premerge-target-name", "refs/heads/testing"]

        # --- candidate has the new absorption, old baseline naturally does not ---------------------
        head_result = run(["--premerge", candidate, "--premerge-baseline", base] + target + [
            "--upstream", upstream, "--range-base", base, "--disposition", good], repo)
        head_output = head_result.stdout
        case.expect("precheck: candidate that newly absorbs patches the old baseline lacks passes "
                    "the strict new-triple gate", head_result.returncode == 0,
                    head_result.stdout + head_result.stderr)
        case.expect("precheck: the successful strict record binds candidate, tree, baseline, target ref, "
                    "upstream and carries the completion verdict",
                    ("premerge-candidate=%s" % candidate in head_output)
                    and ("premerge-tree=%s" % tree in head_output)
                    and ("premerge-base=%s" % base in head_output)
                    and "premerge-target=refs/heads/testing" in head_output
                    and ("premerge-upstream=%s" % upstream in head_output)
                    and "precheck-verdict=PASS" in head_output, head_output)
        old_result = run(["--premerge", base, "--premerge-baseline", base] + target + [
            "--upstream", upstream, "--range-base", base, "--disposition", good], repo)
        case.expect("precheck: the same new ledger against the old baseline refuses (the old tree lacks "
                    "the patches), which is why it is not the content gate",
                    old_result.returncode != 0 and "gate 7" in old_result.stdout, old_result.stdout)

        # --- old baseline is checked for identity, ancestry and its own upstream delta -------------
        baseline_args = ["--check-baseline", base, "--candidate", candidate] + target + [
            "--upstream", upstream]
        baseline_result = run(baseline_args, repo)
        case.expect("baseline: actual remote tip + ancestor candidate + old-baseline delta passes",
                    baseline_result.returncode == 0
                    and "baseline-check=PASS" in baseline_result.stdout,
                    baseline_result.stdout + baseline_result.stderr)
        case.expect("baseline: records the remote tip, candidate and new-upstream set computed from "
                    "the old baseline (2 commits, 2 non-merge), not from the round F0",
                    "baseline-check-upstream-count=2" in baseline_result.stdout
                    and "baseline-check-upstream-nonmerge-count=2" in baseline_result.stdout
                    and ("baseline-check-remote=%s" % base) in baseline_result.stdout
                    and ("baseline-check-candidate=%s" % candidate) in baseline_result.stdout,
                    baseline_result.stdout)
        case.expect("baseline: its separate log is not an approval record",
                    "precheck-verdict" not in baseline_result.stdout
                    and "premerge-candidate=" not in baseline_result.stdout,
                    baseline_result.stdout)

        # --- a candidate that itself misses a patch is refused -------------------------------------
        git(repo, "checkout", "-q", "-b", "missing-patch", candidate)
        git(repo, "rm", "-q", "b.go")
        git(repo, "commit", "-q", "-m", "P3 drops b.go")
        missing_candidate = git(repo, "rev-parse", "HEAD")
        missing_result = run(["--premerge", missing_candidate, "--premerge-baseline", base] + target + [
            "--upstream", upstream, "--range-base", base, "--disposition", good], repo)
        case.expect("candidate missing a patch: the strict gate refuses", missing_result.returncode != 0,
                    missing_result.stdout)
        case.expect("candidate missing a patch: gate 7 names the missing row and no verdict is emitted",
                    "gate 7:" in missing_result.stdout
                    and fixture["u2"][:10] in missing_result.stdout
                    and "precheck-verdict=PASS" not in missing_result.stdout, missing_result.stdout)

        # --- a candidate that does not retain the old baseline is refused --------------------------
        orphan = git(repo, "commit-tree", git(repo, "rev-parse", base + "^{tree}"), "-m", "orphan")
        orphan_result = run(["--check-baseline", base, "--candidate", orphan] + target + [
            "--upstream", upstream], repo)
        case.expect("baseline: a candidate that does not retain the baseline is refused",
                    orphan_result.returncode != 0 and "does not retain" in orphan_result.stdout
                    and "baseline-check=PASS" not in orphan_result.stdout, orphan_result.stdout)

        # --- the remote target has moved since BASE_SHA: refused -----------------------------------
        git(repo, "push", "-q", "origin", "%s:refs/heads/testing" % fixture["u1"])
        moved_result = run(baseline_args, repo)
        case.expect("baseline moved: the old baseline check refuses",
                    moved_result.returncode != 0 and "baseline has moved" in moved_result.stdout,
                    moved_result.stdout)
        case.expect("baseline moved: the log shows the recorded base and the actual remote tip, and "
                    "never says PASS",
                    ("baseline-check-remote=%s" % fixture["u1"]) in moved_result.stdout
                    and ("baseline-check-pr-base=%s" % base) in moved_result.stdout
                    and "baseline-check=PASS" not in moved_result.stdout, moved_result.stdout)

        # --- reader: one complete record only ------------------------------------------------------
        def make_artifact(name, text, extras=None):
            directory = os.path.join(work, name)
            os.makedirs(directory, exist_ok=True)
            with open(os.path.join(directory, "guard-precheck-head.log"), "w", encoding="utf-8",
                      newline="\n") as handle:
                handle.write(text)
            for extra_name, extra_text in (extras or {}).items():
                with open(os.path.join(directory, extra_name), "w", encoding="utf-8",
                          newline="\n") as handle:
                    handle.write(extra_text)
            return directory

        def read(directory, candidate_arg):
            return subprocess.run(
                [sys.executable, READER, "--precheck-dir", directory, "--candidate", candidate_arg,
                 "--target-ref", "refs/heads/testing", "--target-sha", base,
                 "--upstream", upstream],
                cwd=repo, capture_output=True, text=True)

        complete_dir = make_artifact("artifact-complete", head_output)
        complete_result = read(complete_dir, candidate)
        case.expect("approval reader: one complete strict candidate record is accepted",
                    complete_result.returncode == 0
                    and ("approved-tree=%s" % tree) in complete_result.stdout,
                    complete_result.stdout + complete_result.stderr)

        split_target_dir = make_artifact(
            "artifact-split-target",
            "\n".join(line for line in head_output.splitlines()
                      if not line.startswith("premerge-target=")) + "\n",
            {"guard-precheck-baseline.log": "premerge-target=refs/heads/testing\n"})
        split_target_result = read(split_target_dir, candidate)
        case.expect("approval reader: a target ref found only in another log is refused as incomplete",
                    split_target_result.returncode != 0
                    and "premerge-target" in split_target_result.stderr,
                    split_target_result.stdout + split_target_result.stderr)

        stitched_candidate_dir = make_artifact(
            "artifact-stitched-candidate", head_output,
            {"guard-precheck.log": "premerge-candidate=%s\n" % base})
        stitched_result = read(stitched_candidate_dir, base)
        case.expect("approval reader: a candidate named only by a second log is refused",
                    stitched_result.returncode != 0 and "candidate" in stitched_result.stderr,
                    stitched_result.stdout + stitched_result.stderr)

        conflicting_dir = make_artifact(
            "artifact-conflicting", head_output + "premerge-base=%s\n" % fixture["u1"])
        conflicting_result = read(conflicting_dir, candidate)
        case.expect("approval reader: two different baselines in one record are refused",
                    conflicting_result.returncode != 0
                    and "conflicting premerge-base" in conflicting_result.stderr,
                    conflicting_result.stdout + conflicting_result.stderr)

        no_verdict_dir = make_artifact(
            "artifact-no-verdict",
            "\n".join(line for line in head_output.splitlines()
                      if line != "precheck-verdict=PASS") + "\n")
        no_verdict_result = read(no_verdict_dir, candidate)
        case.expect("approval reader: coordinate fields without the completed-gate verdict are refused",
                    no_verdict_result.returncode != 0
                    and "precheck-verdict=PASS" in no_verdict_result.stderr,
                    no_verdict_result.stdout + no_verdict_result.stderr)

        # The formal landing parser imports the same reader rather than keeping a second concatenating one.
        spec = importlib.util.spec_from_file_location("guard_test_land_approved_merge", LAND)
        land = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(land)
        values, reason = land.approved(complete_dir)
        case.expect("landing reader: accepts the same complete record",
                    values is not None and values["tree"] == tree
                    and values["candidate"] == candidate, reason or "")
        values, reason = land.approved(split_target_dir)
        case.expect("landing reader: refuses a record whose fields were split across logs",
                    values is None and "premerge-target" in (reason or ""), reason or "")


def main():
    root = tempfile.mkdtemp(prefix="upstream-merge-guard-test-")
    try:
        fixture = build_fixture(root)
        base = fixture["base"]
        gate = ["--merge", fixture["merge"], "--upstream", fixture["upstream"],
                "--first-parent", fixture["first_parent"]]

        case = Case()

        # --- positive control -------------------------------------------------------------
        path = ledger(os.path.join(root, "DISPOSITION-good.md"), base, fixture["upstream"],
                      still_present_rows(fixture))
        result = run(gate + ["--disposition", path, "--range-base", base, "--audit-only"], root)
        case.expect("positive: a correct ledger passes audit mode", result.returncode == 0,
                    result.stdout + result.stderr)
        case.expect("positive: gate 7 reports the rows it re-verified",
                    "gate 7: 2 STILL-PRESENT rows re-verified" in result.stdout, result.stdout)
        case.expect("positive: gate 8 reports the frozen objects",
                    "gate 8: the ledger's frozen objects are the revisions" in result.stdout,
                    result.stdout)

        # --- 1. a missing ledger is refused ------------------------------------------------
        result = run(gate + ["--disposition", "docs/fork/NOPE.md", "--range-base", base,
                             "--audit-only"], root)
        case.expect("missing ledger: non-zero", result.returncode != 0)
        case.expect("missing ledger: says 'not found'", "not found" in result.stdout,
                    result.stdout)

        # --- 2. a pending row is refused ---------------------------------------------------
        rows = still_present_rows(fixture)
        rows[0] = (rows[0][0], rows[0][1], rows[0][2], "pending")
        path = ledger(os.path.join(root, "DISPOSITION-pending.md"), base, fixture["upstream"], rows)
        result = run(gate + ["--disposition", path, "--range-base", base, "--audit-only"], root)
        case.expect("pending row: non-zero", result.returncode != 0)
        case.expect("pending row: names the missing tree verdict",
                    "no tree verdict" in result.stdout, result.stdout)

        # --- 3. a wrong range is refused ---------------------------------------------------
        # The ledger is written for base..upstream, the run is told to judge u1..upstream. Even
        # though every sha named is real, the row set and the frozen object disagree.
        path = ledger(os.path.join(root, "DISPOSITION-wrong-range.md"), base,
                      fixture["upstream"], still_present_rows(fixture))
        result = run(["--merge", fixture["merge"], "--upstream", fixture["upstream"],
                      "--first-parent", fixture["first_parent"], "--disposition", path,
                      "--range-base", fixture["u1"], "--audit-only"], root)
        case.expect("wrong range: non-zero", result.returncode != 0)
        case.expect("wrong range: rejects the row set or the frozen objects",
                    ("outside" in result.stdout) or ("is not the ledger's frozen F0" in result.stdout),
                    result.stdout)

        # --- 4. history has a counterpart but the tree no longer carries it ----------------
        # P3 removes a.go from the product line. U1's counterpart is still in the ancestry, so
        # every patch-id and ancestry test still says "absorbed" - gate 7 is the only gate that
        # can see this, which is precisely the 2026-11-28 shape.
        git(root, "rm", "-q", "a.go")
        git(root, "commit", "-q", "-m", "P3 removes a.go")
        reverted_parent = git(root, "rev-parse", "HEAD")
        tree = git(root, "rev-parse", reverted_parent + "^{tree}")
        reverted_merge = git(root, "commit-tree", tree, "-p", reverted_parent,
                             "-p", fixture["upstream"], "-m", "merge after a revert")
        git(root, "update-ref", "refs/heads/product", reverted_merge)
        path = ledger(os.path.join(root, "DISPOSITION-reverted.md"), base, fixture["upstream"],
                      still_present_rows(fixture))
        result = run(["--merge", reverted_merge, "--upstream", fixture["upstream"],
                      "--first-parent", reverted_parent, "--disposition", path,
                      "--range-base", base, "--audit-only"], root)
        case.expect("reverted content: non-zero", result.returncode != 0, result.stdout)
        case.expect("reverted content: gate 7 names the row",
                    "gate 7:" in result.stdout and fixture["u1"][:10] in result.stdout,
                    result.stdout)

        # --- 5. an unknown category is refused ---------------------------------------------
        rows = still_present_rows(fixture)
        rows[0] = (rows[0][0], rows[0][1], "MATCHED-X", rows[0][3])
        path = ledger(os.path.join(root, "DISPOSITION-bad-category.md"), base,
                      fixture["upstream"], rows)
        result = run(gate + ["--disposition", path, "--range-base", base, "--audit-only"], root)
        case.expect("unknown category: non-zero", result.returncode != 0)
        case.expect("unknown category: says it is not in the vocabulary",
                    "not in the frozen vocabulary" in result.stdout, result.stdout)

        # --- 6. a summary that disagrees with the rows is refused --------------------------
        rows = still_present_rows(fixture)
        bad_summary = "| `MATCHED-H` | 5 |"
        path = ledger(os.path.join(root, "DISPOSITION-bad-summary.md"), base,
                      fixture["upstream"], rows, summary=bad_summary)
        result = run(gate + ["--disposition", path, "--range-base", base, "--audit-only"], root)
        case.expect("summary mismatch: non-zero", result.returncode != 0)
        case.expect("summary mismatch: says so", "summary says MATCHED-H=5" in result.stdout,
                    result.stdout)

        # --- 7. a LOST row is refused ------------------------------------------------------
        rows = still_present_rows(fixture)
        rows[1] = (rows[1][0], rows[1][1], "LOST-BY-OURS-MERGE", "lost in the -s ours merge")
        path = ledger(os.path.join(root, "DISPOSITION-lost.md"), base, fixture["upstream"], rows)
        result = run(gate + ["--disposition", path, "--range-base", base, "--audit-only"], root)
        case.expect("LOST row: non-zero", result.returncode != 0)
        case.expect("LOST row: says it must be re-landed",
                    "LOST/FORK-FIX-LOST" in result.stdout, result.stdout)

        # --- 8. the ledger's frozen objects must be the ones asked about -------------------
        path = ledger(os.path.join(root, "DISPOSITION-other-u0.md"), base, fixture["upstream"],
                      still_present_rows(fixture))
        result = run(["--merge", reverted_merge, "--upstream", fixture["upstream"],
                      "--first-parent", reverted_parent, "--disposition", path,
                      "--range-base", fixture["u1"], "--audit-only"], root)
        case.expect("frozen objects mismatch: non-zero", result.returncode != 0)
        case.expect("frozen objects mismatch: names F0", "is not the ledger's frozen F0"
                    in result.stdout, result.stdout)

        # --- 9. --no-verify-tree cannot gate a merge ---------------------------------------
        path = ledger(os.path.join(root, "DISPOSITION-good2.md"), base, fixture["upstream"],
                      still_present_rows(fixture))
        result = run(gate + ["--disposition", path, "--range-base", base, "--no-verify-tree"],
                     root)
        case.expect("--no-verify-tree without --audit-only: non-zero", result.returncode != 0)
        case.expect("--no-verify-tree without --audit-only: says it is audit-only",
                    "audit-only" in result.stdout, result.stdout)

        # --- 10. a merge whose tree is not the first parent's is refused -------------------
        result = run(["--merge", fixture["merge"], "--upstream", fixture["upstream"],
                      "--first-parent", base, "--disposition", path, "--range-base", base,
                      "--audit-only"], root)
        case.expect("wrong first parent: non-zero", result.returncode != 0)
        case.expect("wrong first parent: gate 1 refuses",
                    "gate 1:" in result.stdout or "gate 2:" in result.stdout, result.stdout)

        # --- 11. the first parent already contains the upstream tip -------------------------
        # This is the state the real candidate is in: 2026-12-10/11 recorded U0 as an ancestor with
        # the tree unchanged, so `first_parent..upstream` is empty. Gate 4 then has no upstream
        # commit to inventory, and must say so rather than refuse a merge for an empty range. The
        # tree claims are what still has to hold, and gate 7 re-reads them.
        after = git(root, "commit-tree", git(root, "rev-parse", fixture["merge"] + "^{tree}"),
                    "-p", fixture["merge"], "-p", fixture["upstream"], "-m", "second ancestry record")
        path = ledger(os.path.join(root, "DISPOSITION-after-record.md"), base, fixture["upstream"],
                      still_present_rows(fixture))
        result = run(["--merge", after, "--upstream", fixture["upstream"],
                      "--first-parent", fixture["merge"], "--disposition", path,
                      "--range-base", base, "--audit-only"], root)
        case.expect("upstream already an ancestor: the guard still passes", result.returncode == 0,
                    result.stdout)
        case.expect("upstream already an ancestor: gate 4 explains the empty range",
                    "already contains" in result.stdout, result.stdout)

        # --- 12. a rewrite claim the product line does not hold ----------------------------
        # R12 asked for the positive half of a rewrite verdict: the patch not applying is consistent
        # with the change having been undone. The fixture puts the removed line back on the product
        # line, so every sentence the row says is true except the one that matters, and gate 7c has to
        # refuse it.
        with tempfile.TemporaryDirectory() as reverted_root:
            reverted = build_reverted_fixture(reverted_root)
            # The anchor is valid on purpose: gate 7e runs before 7c and would otherwise be the one to
            # refuse, and this case exists to prove 7c catches the residue.
            rows = [(reverted["u3"], "U3 removes the legacy line", "MATCHED-H",
                     "REWRITTEN-EQUIVALENT: added 0/0 present, removed 1/1 gone on `legacy.go` "
                     "@product; rewrite=%s; anchor=`legacy.go`|`// keep`" % reverted["first_parent"])]
            path = ledger(os.path.join(reverted_root, "DISPOSITION-revert.md"), reverted["base"],
                          reverted["upstream"], rows)
            result = run(["--merge", reverted["merge"], "--upstream", reverted["upstream"],
                          "--first-parent", reverted["first_parent"], "--disposition", path,
                          "--range-base", reverted["base"], "--audit-only"], reverted_root)
            case.expect("a reverted rewrite: non-zero", result.returncode != 0, result.stdout)
            case.expect("a reverted rewrite: gate 7c refuses",
                        "gate 7c" in result.stdout, result.stdout)

        precheck_controls(case)

        print()
        if case.failures:
            print("FAILED: %d of %d checks" % (len(case.failures), case.checks))
            return 1
        print("PASS: %d checks" % case.checks)
        return 0
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
