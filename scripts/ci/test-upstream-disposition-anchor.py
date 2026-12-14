#!/usr/bin/env python3
"""Controls for rewrite anchors and pure-deletion downgrades in upstream-disposition.py.

The generator used to omit the `anchor=<path>|<line>` token that upstream-merge-guard.py gate 7e
requires, rejected the `|` that token contains, and wrote `rewrite=none` for pure deletions that
gate 7b refuses. This test builds a throwaway repository with:

  * an upstream commit whose added lines the product line carries with a moved context
    (the generator must emit rewrite=<commit> plus a tree-verified anchor), and
  * a pure-deletion upstream commit with no added line (the generator must downgrade it to
    UNVERIFIED while keeping the measured counts and reason).

It then feeds the generated ledger to the real guard in audit mode (gate 4 skipped only because
this tiny fixture has no exact patch-id counterpart) so gates 3, 7b, 7c, 7d, 7e and 8 are actually
exercised. A second run with an overlay decision containing a valid anchor and an extra bare pipe
must still be refused by the generator's table-pipe check.

Run: python scripts/ci/test-upstream-disposition-anchor.py
"""
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
GENERATOR = os.path.join(HERE, "upstream-disposition.py")
GUARD = os.path.join(HERE, "upstream-merge-guard.py")
ROW = re.compile(r"^\| `([0-9a-f]{40})` \| .*? \| `([A-Z][A-Z0-9-]*)` \| (.*) \|$")

BASE_APP = """package app

func Handle() {
\tstable := "base-stable-context-line"
\tobsolete := "upstream-only-obsolete-line"
\tlegacy := "upstream-only-legacy-line"
\t_ = stable
\t_ = obsolete
\t_ = legacy
}
"""

U1_APP = """package app

func Handle() {
\tstable := "base-stable-context-line"
\trewritten := "upstream-rewritten-added-line"
\tlegacy := "upstream-only-legacy-line"
\t_ = stable
\t_ = rewritten
\t_ = legacy
}
"""

U2_APP = """package app

func Handle() {
\tstable := "base-stable-context-line"
\trewritten := "upstream-rewritten-added-line"
\t_ = stable
\t_ = rewritten
}
"""

P1_APP = """package app

func Handle() {
\tstable := "base-stable-context-line"
\tproductOnly := "product-side-context-not-in-upstream"
\trewritten := "upstream-rewritten-added-line"
\tlegacy := "upstream-only-legacy-line"
\t_ = stable
\t_ = productOnly
\t_ = rewritten
\t_ = legacy
}
"""

P2_APP = """package app

func Handle() {
\tstable := "base-stable-context-line"
\tproductOnly := "product-side-context-not-in-upstream"
\trewritten := "upstream-rewritten-added-line"
\t_ = stable
\t_ = productOnly
\t_ = rewritten
\tproductTail := "product-tail-context-prevents-reverse-apply"
\t_ = productTail
}
"""

ANCHOR_LINE = 'rewritten := "upstream-rewritten-added-line"'


def run(cmd, cwd):
    return subprocess.run(cmd, cwd=cwd, capture_output=True, text=True,
                          encoding="utf-8", errors="replace")


def git(cwd, *args):
    result = run(("git",) + args, cwd)
    if result.returncode != 0:
        raise SystemExit("fixture git %s failed: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout.strip()


def commit(cwd, message, files):
    for path, content in files.items():
        full = os.path.join(cwd, path)
        os.makedirs(os.path.dirname(full) or cwd, exist_ok=True)
        # Binary on purpose: a text-mode write on Windows would turn "\n" into "\r\n" and the
        # tree blob would differ from the patch's line endings.
        with open(full, "wb") as handle:
            handle.write(content.encode("utf-8"))
        git(cwd, "add", path)
    git(cwd, "commit", "-q", "-m", message)
    return git(cwd, "rev-parse", "HEAD")


def build_fixture(root):
    git(root, "init", "-q", "-b", "main")
    git(root, "config", "user.email", "disposition@example.invalid")
    git(root, "config", "user.name", "disposition test")
    git(root, "config", "commit.gpgsign", "false")
    git(root, "config", "core.autocrlf", "false")
    base = commit(root, "base", {"app.go": BASE_APP})

    git(root, "checkout", "-q", "-b", "upstream", base)
    u1 = commit(root, "U1 rewrites Handle", {"app.go": U1_APP})
    u2 = commit(root, "U2 removes the legacy line", {"app.go": U2_APP})
    upstream = git(root, "rev-parse", "HEAD")

    git(root, "checkout", "-q", "-b", "product", base)
    p1 = commit(root, "P1 carries the rewritten line with moved context", {"app.go": P1_APP})
    p2 = commit(root, "P2 removes the legacy line with moved context", {"app.go": P2_APP})
    return {"base": base, "u1": u1, "u2": u2, "upstream": upstream,
            "p1": p1, "p2": p2, "product": git(root, "rev-parse", "HEAD")}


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


def main():
    root = tempfile.mkdtemp(prefix="upstream-disposition-anchor-test-")
    try:
        fixture = build_fixture(root)
        ledger_path = os.path.join(root, "DISPOSITION-fixture.md")
        generator = [sys.executable, GENERATOR,
                     "--range-base", fixture["base"],
                     "--upstream", fixture["upstream"],
                     "--first-parent", fixture["product"],
                     "--no-ancestry-search"]
        result = run(generator + ["--write", ledger_path], root)
        case = Case()
        case.expect("generator: exits zero", result.returncode == 0,
                    result.stdout + result.stderr)
        if result.returncode != 0:
            print()
            print("FAILED: %d of %d checks" % (len(case.failures), case.checks))
            return 1

        with open(ledger_path, encoding="utf-8") as handle:
            ledger_text = handle.read()
        rows = {}
        for line in ledger_text.splitlines():
            match = ROW.match(line)
            if match:
                rows[match.group(1)] = (match.group(2), match.group(3))

        u1_category, u1_decision = rows.get(fixture["u1"], ("", ""))
        u2_category, u2_decision = rows.get(fixture["u2"], ("", ""))
        anchor = "anchor=`app.go`|`%s`" % ANCHOR_LINE
        case.expect("rewrite row: category is MATCHED-H", u1_category == "MATCHED-H",
                    u1_category)
        case.expect("rewrite row: starts REWRITTEN-EQUIVALENT",
                    u1_decision.startswith("REWRITTEN-EQUIVALENT:"), u1_decision)
        case.expect("rewrite row: names the first-parent rewrite commit",
                    "rewrite=%s" % fixture["p1"][:10] in u1_decision, u1_decision)
        case.expect("rewrite row: emits the tree-verified anchor", anchor in u1_decision,
                    u1_decision)
        case.expect("rewrite row: keeps measured added/removed counts",
                    "added 2/2 present, removed 2/2 gone" in u1_decision, u1_decision)
        case.expect("pure deletion row: downgraded to UNVERIFIED", u2_category == "UNVERIFIED",
                    u2_category)
        case.expect("pure deletion row: records the downgrade reason",
                    u2_decision.startswith("UNVERIFIED: prior mechanical verdict was "
                                           "REWRITTEN-EQUIVALENT"), u2_decision)
        case.expect("pure deletion row: keeps measured counts",
                    "0/0 added lines and 2/2 removed lines" in u2_decision, u2_decision)
        case.expect("pure deletion row: emits no fabricated anchor",
                    "anchor=" not in u2_decision and "rewrite=none" in u2_decision,
                    u2_decision)
        case.expect("summary: one MATCHED-H and one UNVERIFIED",
                    "| `MATCHED-H` | 1 |" in ledger_text
                    and "| `UNVERIFIED` | 1 |" in ledger_text, ledger_text)

        guard = [sys.executable, GUARD, "--premerge", "product",
                 "--upstream", fixture["upstream"], "--range-base", fixture["base"],
                 "--disposition", ledger_path, "--audit-only", "--skip-inventory"]
        guard_result = run(guard, root)
        case.expect("guard: accepts the generated ledger (gates 3/7b/7e/8)",
                    guard_result.returncode == 0 and "PASS: every gate satisfied" in guard_result.stdout,
                    guard_result.stdout + guard_result.stderr)
        case.expect("guard: re-verified one REWRITTEN-EQUIVALENT row",
                    "gate 7b: 1 REWRITTEN-EQUIVALENT rows re-verified" in guard_result.stdout,
                    guard_result.stdout)

        overlay_path = os.path.join(root, "overlay-bare-pipe.json")
        overlay = {fixture["u1"]: {
            "decision": ("REWRITTEN-EQUIVALENT: added 2/2 present, removed 2/2 gone on `app.go` "
                         "@bad; rewrite=%s; %s | bare pipe" % (fixture["p1"][:10], anchor)),
        }}
        with open(overlay_path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(overlay, handle)
        bad_ledger = os.path.join(root, "DISPOSITION-bare-pipe.md")
        bad = run(generator + ["--write", bad_ledger, "--overlay", overlay_path], root)
        case.expect("bare pipe: generator refuses the decision", bad.returncode != 0,
                    bad.stdout + bad.stderr)
        case.expect("bare pipe: generator says the pipe breaks the row grammar",
                    "contains a pipe outside the anchor grammar" in (bad.stdout + bad.stderr),
                    bad.stdout + bad.stderr)
        case.expect("bare pipe: no ledger is written", not os.path.isfile(bad_ledger))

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
