#!/usr/bin/env python3
"""Generate and check the per-commit disposition ledger for a frozen upstream range.

# Why this exists

`scripts/ci/upstream-merge-guard.py` refuses a merge unless the FIRST PARENT's tree already
carries every behaviour the ledger claims. The ledger is therefore not paperwork: it is the
only statement the guard cannot compute for itself about *intent*. This script produces it
from the tree, so the claim and the measurement cannot drift apart silently.

# The one criterion

`git diff first-parent merge` being empty proves the merge changed nothing. It does not prove
the first parent already had what the merge claims to absorb - that is the 2026-11-28 accident.
The criterion here is narrower and mechanical:

    reverse-apply the upstream commit's diff onto the current first-parent tree
    -> it applies  ==  the tree contains that commit's post-image exactly (STILL-PRESENT)

When it does not apply, two things are still true and must be told apart before a row can be
called matched:

  * every added line is present and every removed line is gone, but a hunk's *context* moved.
    The behaviour is there in rewritten form -> REWRITTEN-EQUIVALENT, and the row names the
    first-parent commit that introduced the added line (`git log --first-parent -S`).
  * the paths carry no executable object at all (docs, release metadata, client submodule
    pointers). There is nothing for a tree check to find -> NO-IN-TREE-OBJECT, and only after
    the consumer question has been asked, because a `go.mod` replace directive *does* decide
    which module a package resolves to, so dependency manifests are not "no object".

Anything else stays UNVERIFIED. A row is never promoted to STILL-PRESENT to make a count reach
zero: the guard re-runs the reverse-apply check on every STILL-PRESENT row and refuses the
merge when one no longer holds, so a false claim is caught mechanically.

# Measured, not assumed

Patch-id equality is used only to *locate* a counterpart commit. It is not evidence that the
content is still in the tree: this repository once merged a sync branch with `-s ours`, eleven
upstream changes plus one fork fix lived on in the ancestry while their content did not, and
every patch-id test said "absorbed". The tree check is the authority.

Usage:
    python scripts/ci/upstream-disposition.py --range-base <F0> --upstream <U0> --write <ledger.md>
    python scripts/ci/upstream-disposition.py --check <ledger.md>
    python scripts/ci/upstream-disposition.py --range-base <F0> --upstream <U0> --inventory out.tsv

Exit status 0 means the ledger is consistent with the tree it describes.
"""
import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

CATEGORIES = [
    "MATCHED-H", "MATCHED-R", "RE-LANDED", "RE-LANDED-PARTIAL", "DONE-PRESENT",
    "DEFERRED-PIN-CHAIN", "DEFERRED-DESIGN", "DEFERRED-DEVICE", "PIN-CHAIN-PRIORITY",
    "UNVERIFIED", "SAMPLED-NOT-RECHECKED", "LOST-BY-OURS-MERGE", "FORK-FIX-LOST", "FORK-KEPT",
]
LOST_CATEGORIES = ("LOST-BY-OURS-MERGE", "FORK-FIX-LOST")
DEFERRED_CATEGORIES = ("DEFERRED-PIN-CHAIN", "DEFERRED-DESIGN", "DEFERRED-DEVICE",
                       "PIN-CHAIN-PRIORITY", "SAMPLED-NOT-RECHECKED")
LANDING_CATEGORIES = ("RE-LANDED", "RE-LANDED-PARTIAL", "DONE-PRESENT")
ORPHAN = "0" * 40

SUMMARY_ROW = re.compile(r"^\| `([A-Z-]+)` \| (\d+) \|$")
ROW = re.compile(r"^\| `([0-9a-f]{7,40})` \| .*? \| `([A-Z][A-Z0-9-]*)` \| (.*) \|$")
FROZEN_ROW = re.compile(r"^\| [^|]*\| `([0-9a-f]{40})` \|$")
ADDED_CLAIM = re.compile(r"added (\d+)/(\d+) present")
REMOVED_CLAIM = re.compile(r"removed (\d+)/(\d+) gone")
PID_CLAIM = re.compile(r"pid=([0-9a-f]{7,40})")
COUNTERPART_ROW_CLAIM = re.compile(r"counterpart is row (\d+)")
COUNTERPART_TABLE_ROW = re.compile(
    r"^\| (\d+) \| `([0-9a-f]{40})` \| `([0-9a-f]{40})` \| `([0-9a-f]{40})` \|$")
ANCHOR_CLAIM = re.compile(r"anchor=`([^`]+)`\|`([^`]+)`")

NON_OBJECT = (
    re.compile(r"^docs/"),
    re.compile(r"\.md$"),
    re.compile(r"^\.github/"),
    re.compile(r"^Dockerfile"),
    re.compile(r"^\.golangci\.yml$"),
)
DEPENDENCY = (re.compile(r"^go\.mod$"), re.compile(r"^go\.sum$"),
              re.compile(r"^test/go\.mod$"), re.compile(r"^test/go\.sum$"))
# A release pin is an object the tree does carry, but adopting it means moving the pin chain the
# round is not authorised to move - so these are deferred, never "no object".
PIN = (re.compile(r"^clients/"), re.compile(r"^release/source-lock\.json$"),
       re.compile(r"^release/android-libbox-binding\.json$"),
       re.compile(r"^release/dependencies\.json$"))
DEPENDENCY = (re.compile(r"^go\.mod$"), re.compile(r"^go\.sum$"),
              re.compile(r"^test/go\.mod$"), re.compile(r"^test/go\.sum$"))


# --------------------------------------------------------------------------- git helpers


def git(*args, **kwargs):
    stdin = kwargs.pop("stdin", None)
    return subprocess.run(("git",) + args, capture_output=True, text=True, encoding="utf-8",
                          errors="replace", input=stdin, **kwargs)


def rev(revish):
    result = git("rev-parse", "--verify", revish + "^{commit}")
    return result.stdout.strip() if result.returncode == 0 else None


def is_ancestor(ancestor, descendant):
    return git("merge-base", "--is-ancestor", ancestor, descendant).returncode == 0


def patch_id_of(text):
    if not text.strip():
        return None
    result = subprocess.run(("git", "patch-id", "--stable"), input=text, capture_output=True,
                            text=True, encoding="utf-8", errors="replace")
    fields = result.stdout.split()
    return fields[0] if fields else None


def first_parent_patch_ids(tree):
    """patch-id -> commit on the FIRST-PARENT chain only.

    Deliberately not `git log HEAD`: that walks second parents, which is exactly how eleven
    discarded changes were counted as absorbed. A counterpart found here is a mainline commit.
    """
    command = ["git", "log", "-p", "--no-merges", "--no-color", "--first-parent",
               "--format=commit %H", tree]
    diff = subprocess.run(command, capture_output=True, text=True, encoding="utf-8",
                          errors="replace")
    hashed = subprocess.run(("git", "patch-id", "--stable"), input=diff.stdout,
                            capture_output=True, text=True, encoding="utf-8",
                            errors="replace")
    out = {}
    for line in hashed.stdout.splitlines():
        fields = line.split()
        if len(fields) >= 2 and fields[1] != ORPHAN:
            out.setdefault(fields[0], fields[1])
    return out


def ancestry_patch_ids(tree):
    """patch-id -> commit anywhere in the tree's ancestry (second parents included)."""
    command = ["git", "log", "-p", "--no-merges", "--no-color", "--format=commit %H", tree]
    diff = subprocess.run(command, capture_output=True, text=True, encoding="utf-8",
                          errors="replace")
    hashed = subprocess.run(("git", "patch-id", "--stable"), input=diff.stdout,
                            capture_output=True, text=True, encoding="utf-8",
                            errors="replace")
    out = {}
    for line in hashed.stdout.splitlines():
        fields = line.split()
        if len(fields) >= 2 and fields[1] != ORPHAN:
            out.setdefault(fields[0], fields[1])
    return out


# --------------------------------------------------------------------------- range facts


def parse_range(range_base, upstream):
    """One pass over the frozen range: sha, subject, per-path added/removed lines.

    The patch text used for the reverse-apply check and for `git patch-id` is taken from
    `git show` per commit, not rebuilt from this stream: a rebuilt patch loses the `---`/`+++`
    headers, every patch-id then differs, and the counterpart search silently finds nothing.
    """
    log = subprocess.run(["git", "log", "-p", "--no-merges", "--no-color", "--reverse",
                          "--format=@@@%H%x09%s", "%s..%s" % (range_base, upstream)],
                         capture_output=True, text=True, encoding="utf-8", errors="replace")
    if log.returncode != 0:
        raise SystemExit("cannot read the frozen range: " + log.stderr.strip())
    commits = []
    current = None
    path = None
    for line in log.stdout.splitlines():
        if line.startswith("@@@"):
            sha, _, subject = line[3:].partition("\t")
            current = {"sha": sha, "subject": subject, "paths": [], "per_path": {}}
            commits.append(current)
            path = None
            continue
        if current is None:
            continue
        if line.startswith("diff --git "):
            path = line.split(" b/", 1)[1] if " b/" in line else ""
            current["paths"].append(path)
            current["per_path"].setdefault(path, {"added": [], "removed": []})
        elif line.startswith("+++") or line.startswith("---"):
            continue
        elif line.startswith("+") and path is not None:
            text = line[1:].strip()
            if text:
                current["per_path"][path]["added"].append(text)
        elif line.startswith("-") and path is not None:
            text = line[1:].strip()
            if text:
                current["per_path"][path]["removed"].append(text)
    for commit in commits:
        show = subprocess.run(["git", "show", "--no-color", "--no-ext-diff", "--format=",
                               commit["sha"]], capture_output=True, text=True,
                              encoding="utf-8", errors="replace")
        commit["patch"] = show.stdout
        commit["patch_id"] = patch_id_of(commit["patch"])
    return commits


def tree_text(tree):
    """Every blob of a tree as {path: text}, in one `cat-file --batch` call."""
    listing = git("ls-tree", "-r", "-z", tree).stdout
    entries = []
    for item in listing.split("\x00"):
        if not item:
            continue
        meta, _, path = item.partition("\t")
        fields = meta.split()
        if len(fields) == 3 and fields[1] == "blob":
            entries.append((fields[2], path))
    if not entries:
        return {}
    ids = "".join(oid + "\n" for oid, _ in entries).encode()
    result = subprocess.run(("git", "cat-file", "--batch"), input=ids, capture_output=True)
    data = result.stdout
    out = {}
    pos = 0
    for _, path in entries:
        end = data.find(b"\n", pos)
        header = data[pos:end].split()
        # `cat-file --batch` answers "<oid> <type> <size>\n<content>\n" because the request was
        # an object id; a missing object answers "<oid> missing" and has no content.
        if len(header) < 3 or header[1] != b"blob":
            out[path] = ""
            pos = end + 1
            continue
        size = int(header[2])
        start = end + 1
        out[path] = data[start:start + size].decode("utf-8", "replace")
        pos = start + size + 1
    return out


def strip_lines(text):
    return set(line.strip() for line in text.splitlines() if line.strip())


def reverse_applies(tree, patch, paths):
    """Does `git apply --reverse` of this patch apply to `tree`?

    Neither the caller's working directory nor its index takes part. `git apply --cached` implies
    `--index`, which rejects a patch when the index and the working tree disagree, so a temporary
    index seeded with `read-tree` is not enough on its own: the patched paths are materialised into
    a temporary working tree as well, and only those paths. That is what makes the answer a
    statement about the tree object rather than about whatever is checked out.
    """
    root = tempfile.mkdtemp(prefix="upstream-disposition-")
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


def introducing_commit(line, path, first_parent):
    result = git("log", "--first-parent", "--format=%H", "-S", line, first_parent, "--", path)
    if result.returncode != 0:
        return None
    hits = [item for item in result.stdout.split() if item]
    return hits[-1] if hits else None


def is_non_object(paths):
    return bool(paths) and all(any(p.search(path) for p in NON_OBJECT) for path in paths)


def is_dependency(paths):
    return bool(paths) and all(any(p.search(path) for p in DEPENDENCY) for path in paths)


def is_pin(paths):
    return any(any(p.search(path) for p in PIN) for path in paths)


def rewrite_evidence(commit, stripped, tree):
    """Locate a real rewrite commit and a tree-verified anchor, or (None, None).

    The anchor is an added line of the upstream commit that is actually present in the
    first-parent tree at its own path, and the rewrite commit is the first-parent commit that
    introduced that same line. Lines containing a backtick are skipped because the guard's
    anchor grammar is `anchor=`<path>`|`<line>`` and a backtick would break it. Rows that cannot
    name both are later downgraded to UNVERIFIED rather than emitting rewrite=none or a
    fabricated anchor.
    """
    candidates = []
    for path, part in commit["per_path"].items():
        if "`" in path:
            continue
        have = stripped.get(path, set())
        for line in part["added"]:
            if line in have and "`" not in line:
                candidates.append((path, line))
    # Prefer a substantial line so the anchor says something, then deterministically by length
    # and spelling.
    candidates.sort(key=lambda item: (len(item[1]) < 12, -len(item[1]), item[0], item[1]))
    for path, line in candidates:
        rewrite = introducing_commit(line, path, tree)
        if rewrite:
            return rewrite, (path, line)
    return None, None


def missing_rewrite_evidence(row):
    """A complete rewrite claim with no rewrite commit or in-tree anchor is not provable."""
    return (row["complete"] and not row["applies"] and not row["non_object"]
            and not (row.get("rewrite") and row.get("anchor")))


def measure(commit, tree, blobs, fp_ids, all_ids, counterparts=None, absorbed_via=None):
    stripped = {}
    for path in commit["paths"]:
        stripped[path] = strip_lines(blobs.get(path, ""))
    added_total = sum(len(part["added"]) for part in commit["per_path"].values())
    added_present = sum(1 for path, part in commit["per_path"].items()
                        for line in part["added"] if line in stripped.get(path, ()))
    removed_total = sum(len(part["removed"]) for part in commit["per_path"].values())
    removed_gone = sum(1 for path, part in commit["per_path"].items()
                       for line in part["removed"] if line not in stripped.get(path, ()))
    # A commit that only deletes adds nothing; "all added lines present" is vacuously true and
    # would call a deletion landed when the deleted code is still sitting there. Score both
    # directions, and treat a zero denominator as satisfied so a pure deletion can still be
    # complete - but only when its removed lines are actually gone.
    added_complete = added_present >= added_total
    removed_complete = removed_gone >= removed_total
    total_lines = added_total + removed_total
    carried_lines = added_present + removed_gone
    ratio = 1.0 if total_lines == 0 else carried_lines / total_lines
    missing = []
    for path, part in commit["per_path"].items():
        have = stripped.get(path, set())
        for line in part["added"]:
            if line not in have:
                missing.append((path, line))
    applies, error = reverse_applies(tree, commit["patch"], commit["paths"])
    fork_commit = fp_ids.get(commit["patch_id"]) if commit["patch_id"] else None
    ancestry_commit = all_ids.get(commit["patch_id"]) if commit["patch_id"] else None
    if fork_commit:
        only = "equal-patch-on-first-parent"
    elif ancestry_commit:
        only = "no-equal-patch-on-first-parent; ancestry-counterpart=%s" % ancestry_commit[:10]
    else:
        only = "no-equal-patch-in-first-parent-ancestry"
    counterpart = (counterparts or {}).get(commit["patch_id"]) if commit["patch_id"] else None
    rewrite = None
    anchor = None
    if not applies:
        rewrite, anchor = rewrite_evidence(commit, stripped, tree)
    return {
        "sha": commit["sha"], "subject": commit["subject"], "patch_id": commit["patch_id"],
        "fork_commit": fork_commit, "ancestry_commit": ancestry_commit, "only": only,
        "counterpart": counterpart, "absorbed_via": absorbed_via,
        "paths": commit["paths"], "applies": applies, "error": error, "rewrite": rewrite,
        "anchor": anchor,
        "added_total": added_total, "added_present": added_present,
        "removed_total": removed_total, "removed_gone": removed_gone,
        "complete": added_complete and removed_complete, "ratio": ratio, "missing": missing,
        "non_object": is_non_object(commit["paths"]),
        "dependency": is_dependency(commit["paths"]),
        "pin": is_pin(commit["paths"]),
        "tree10": tree[:10],
    }


def verdict_of(row, override):
    """The tree verdict, mechanical except where a human adjudication narrows it.

    STILL-PRESENT is only reachable from a passing reverse-apply, and an override may not
    invent one: the guard re-runs that check, so allowing it here would only move the refusal
    later. An override may downgrade (to UNVERIFIED or a deferred reason), never upgrade.
    """
    if override and override.get("verdict"):
        claimed = override["verdict"]
        if claimed == "STILL-PRESENT" and not row["applies"]:
            raise SystemExit("refusing to write STILL-PRESENT for %s: its patch does not apply "
                             "to %s" % (row["sha"][:10], row["tree10"]))
        return claimed
    if row["applies"]:
        return "STILL-PRESENT"
    # A path family with no executable object is decided before line presence: a stale docs
    # sentence or a client submodule pointer can look "settled" while the object the guard could
    # read does not exist at all.
    if row["non_object"]:
        return "NO-IN-TREE-OBJECT"
    if missing_rewrite_evidence(row):
        return "UNVERIFIED"
    if row["complete"]:
        return "REWRITTEN-EQUIVALENT"
    return "UNVERIFIED"


def propose(row, verdict):
    """The mechanical category for a verdict. Human adjudication overrides this explicitly."""
    if missing_rewrite_evidence(row):
        return "UNVERIFIED"
    if verdict in ("STILL-PRESENT", "REWRITTEN-EQUIVALENT"):
        return "MATCHED-H"
    if verdict == "NO-IN-TREE-OBJECT":
        return "MATCHED-R"
    if row["dependency"] or row["pin"]:
        return "DEFERRED-PIN-CHAIN"
    if row["counterpart"] and row["absorbed_via"] and (row["added_present"] + row["removed_gone"]):
        # The patch never landed verbatim, but the lineage it belongs to was merged for real, so
        # there is a landing commit to cite and a measured fraction to quote. No threshold: the
        # row says how much carried, and a reader can judge the remainder. A row that carried
        # *nothing* is not a partial landing, so it falls through to UNVERIFIED.
        return "RE-LANDED-PARTIAL"
    return "UNVERIFIED"


def default_decision(row, verdict, counterpart_row=None):
    paths = ", ".join("`%s`" % path for path in row["paths"][:3]) or "no paths"
    fork = row["fork_commit"][:10] if row["fork_commit"] else "none"
    pid = (row["patch_id"] or "none")[:12]
    if verdict == "STILL-PRESENT":
        return ("STILL-PRESENT: reverse-apply ok on %s @%s; fork=%s; pid=%s"
                % (paths, row["tree10"], fork, pid))
    if missing_rewrite_evidence(row):
        return ("UNVERIFIED: prior mechanical verdict was REWRITTEN-EQUIVALENT but no "
                "rewrite commit and in-tree anchor could be named (rewrite=%s); carried "
                "%d/%d added lines and %d/%d removed lines on %s @%s; needs a behavioural "
                "check before it can be called matched"
                % ((row.get("rewrite") or "none")[:10], row["added_present"],
                   row["added_total"], row["removed_gone"], row["removed_total"],
                   paths, row["tree10"]))
    if verdict == "REWRITTEN-EQUIVALENT":
        anchor = row.get("anchor")
        anchor_token = ("; anchor=`%s`|`%s`" % anchor) if anchor else ""
        return ("REWRITTEN-EQUIVALENT: added %d/%d present, removed %d/%d gone on %s @%s; "
                "rewrite=%s; fork=%s; pid=%s%s"
                % (row["added_present"], row["added_total"], row["removed_gone"],
                   row["removed_total"], paths, row["tree10"],
                   (row["rewrite"] or "none")[:10], fork, pid, anchor_token))
    if verdict == "NO-IN-TREE-OBJECT":
        return ("NO-IN-TREE-OBJECT: no executable object on %s @%s; consumption checked; pid=%s"
                % (paths, row["tree10"], pid))
    if row["dependency"] or row["pin"]:
        return ("DEFERRED-PIN-CHAIN: dependency manifests %s @%s; the pinned revision this "
                "commit asks for is not what the tree resolves; moving the pin chain is a "
                "separate authorised round; resume when the fork's dependency forks are "
                "released at that revision" % (paths, row["tree10"]))
    if counterpart_row is not None:
        # The upstream counterpart is cited by table row, never as a bare sha: the guard reads
        # every 7-40 hex token in this column as a landing commit and requires it to be an
        # ancestor of the first parent, and an upstream object need not be one.
        return ("RE-LANDED-PARTIAL: carried %d/%d lines of this commit on %s; landed-via=%s; "
                "the upstream counterpart this content came from is row %d of the Counterparts "
                "table; %d added lines not in the tree"
                % (row["added_present"] + row["removed_gone"],
                   row["added_total"] + row["removed_total"], paths,
                   row["absorbed_via"][:11], counterpart_row,
                   row["added_total"] - row["added_present"]))
    if row["counterpart"]:
        return ("UNVERIFIED: carried %d/%d lines on %s @%s; the absorbed lineage has a counterpart "
                "for this patch but none of its diff is in the tree, so there is no landing claim "
                "to make; needs re-landing or a behavioural check"
                % (row["added_present"] + row["removed_gone"],
                   row["added_total"] + row["removed_total"], paths, row["tree10"]))
    return ("UNVERIFIED: carried %d/%d lines on %s @%s; no absorbed-lineage counterpart for "
            "this patch, so there is no landing commit to cite; needs a behavioural check "
            "against the fork's own implementation before this row can be called matched"
            % (row["added_present"] + row["removed_gone"],
               row["added_total"] + row["removed_total"], paths, row["tree10"]))


def load_overlay(path):
    if not path:
        return {}
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


# --------------------------------------------------------------------------- write


def write_inventory(rows, path):
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("sha\tsubject\tpatch_id\tfork_commit\tcounterpart\tpaths\treverse_apply\t"
                     "added_present\tadded_total\tremoved_gone\tremoved_total\tverdict\t"
                     "category\tratio\tnote\n")
        for row in rows:
            verdict = verdict_of(row, None)
            category = propose(row, verdict)
            handle.write("\t".join([
                row["sha"], row["subject"], row["patch_id"] or "",
                row["fork_commit"] or "", row["counterpart"] or "", ";".join(row["paths"]),
                "ok" if row["applies"] else "blocked",
                str(row["added_present"]), str(row["added_total"]),
                str(row["removed_gone"]), str(row["removed_total"]),
                verdict, category, "%.3f" % row["ratio"], row["only"],
            ]) + "\n")


def ledger_name(range_base, upstream):
    return "docs/fork/DISPOSITION-%s..%s.md" % (range_base[:10], upstream[:10])


def write_ledger(path, rows, range_base, upstream, tree, overlay):
    resolved = []
    counts = {}
    counterparts = []
    for row in rows:
        verdict = verdict_of(row, overlay.get(row["sha"]))
        category = (overlay.get(row["sha"]) or {}).get("category") or propose(row, verdict)
        if category not in CATEGORIES:
            raise SystemExit("category %r for %s is not in the whitelist" % (category, row["sha"]))
        counts[category] = counts.get(category, 0) + 1
        counterpart_row = None
        if category in LANDING_CATEGORIES and row["counterpart"]:
            counterparts.append((len(counterparts) + 1, row["sha"], row["counterpart"],
                                 row["absorbed_via"]))
            counterpart_row = counterparts[-1][0]
        decision = (overlay.get(row["sha"]) or {}).get("decision") or default_decision(
            row, verdict, counterpart_row)
        if "|" in ANCHOR_CLAIM.sub("", decision):
            raise SystemExit("decision for %s contains a pipe outside the anchor grammar, which "
                             "breaks the row grammar"
                             % row["sha"][:10])
        resolved.append((row, category, decision))
    order = [category for category in CATEGORIES if counts.get(category)]
    total = len(rows)

    out = [
        "# Disposition ledger - `SagerNet/sing-box testing` `%s..%s`" % (range_base[:10],
                                                                        upstream[:10]),
        "",
        "Every non-merge commit in the frozen range, with the tree-level answer to one question:",
        "**does the current first-parent tree already carry what this upstream commit changed?**",
        "The guard re-runs the reverse-apply check on every `STILL-PRESENT` row, so a stale claim",
        "is refused mechanically instead of being trusted.",
        "",
        "## Frozen objects",
        "",
        "| Object | Value |",
        "| --- | --- |",
        "| Range base (F0) | `%s` |" % range_base,
        "| Upstream (U0) | `%s` |" % upstream,
        "| Product tip judged | `%s` |" % tree,
        "| Non-merge commits in range | `%d` |" % total,
        "",
        "The guard cross-checks `--range-base` and `--upstream` against these two rows, so a",
        "ledger written for one range cannot validate a merge that claims another.",
        "",
        "## Summary",
        "",
        "| Category | Count |",
        "| --- | --- |",
    ]
    for category in order:
        out.append("| `%s` | %d |" % (category, counts[category]))
    out += [
        "",
        "The counts sum to %d, which is the number of per-commit rows below and the number the" % total,
        "guard derives from `rev-list --no-merges F0..U0`. There is no `TOTAL` row on purpose:",
        "the summary is a census of categories, and an extra row would be read as a category.",
        "",
        "## Per-commit disposition",
        "",
        "| Upstream commit | Subject | Category | Tree verdict and evidence |",
        "| --- | --- | --- | --- |",
    ]
    for row, category, decision in resolved:
        out.append("| `%s` | %s | `%s` | %s |"
                   % (row["sha"], row["subject"].replace("|", "/"), category, decision))
    out += [
        "",
        "## Counterparts",
        "",
        "The lineage each `RE-LANDED-PARTIAL` row's content actually came through. These are",
        "upstream objects, not product-line commits, so they are cited here by row number",
        "rather than in the decision column: the guard reads every 7-40 hex token in that column",
        "as a landing commit and requires it to be an ancestor of the first parent, and an",
        "upstream counterpart need not be one. Column four is the merge the range was absorbed",
        "by, which *is* on the product line and is what the decision cites.",
        "",
        "| Row | Upstream commit | Absorbed-lineage counterpart | Absorbed by |",
        "| --- | --- | --- | --- |",
    ]
    for number, upstream_sha, counterpart, absorbed_via in counterparts:
        out.append("| %d | `%s` | `%s` | `%s` |" % (number, upstream_sha, counterpart,
                                                    absorbed_via))
    out += [
        "",
        "## Method",
        "",
        "1. `git rev-list --no-merges F0..U0` fixes the row set. The guard derives the same set",
        "   and refuses a ledger that is missing, duplicating or inventing a row.",
        "2. `git patch-id --stable` locates a counterpart commit. On the first-parent chain the",
        "   finder reports the mainline commit; off it, the row records that the only counterpart",
        "   lives on a lineage the product line did not take - a hint, never a verdict, because",
        "   2026-11-28 produced exactly that pattern with the content discarded.",
        "3. `git show <upstream> | git apply --reverse --check --cached` against the first-parent",
        "   tree is the verdict. The index file is a temporary one, so the answer is about the",
        "   tree object and an edit in the worktree cannot change it.",
        "4. When the patch does not apply, every added line is looked for in its own path and the",
        "   first-parent commit that introduced it is named with `git log --first-parent -S`.",
        "5. A path family with no executable object is called that only after the consumer",
        "   question is asked: a `go.mod` replace directive decides which module a package",
        "   resolves to, so dependency manifests are deferred rather than matched.",
        "",
        "## Recompute",
        "",
        "```sh",
        "python scripts/ci/upstream-disposition.py --range-base %s \\" % range_base,
        "    --upstream %s --check %s" % (upstream, ledger_name(range_base, upstream)),
        "python scripts/ci/upstream-merge-guard.py --merge <merge> --upstream %s \\" % upstream,
        "    --first-parent <tip> --range-base %s --disposition %s"
        % (range_base, ledger_name(range_base, upstream)),
        "```",
        "",
    ]
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("\n".join(out))
    sys.stderr.write("wrote %s (%d rows, %d categories)\n" % (path, total, len(order)))


# --------------------------------------------------------------------------- check


def read_ledger(path):
    with open(path, encoding="utf-8") as handle:
        text = handle.read()
    summary = dict((match.group(1), int(match.group(2)))
                   for match in (SUMMARY_ROW.match(line.rstrip("\n"))
                                 for line in text.splitlines()) if match)
    rows = []
    for line in text.splitlines():
        match = ROW.match(line.rstrip("\n"))
        if match:
            rows.append((match.group(1), match.group(2), match.group(3).strip()))
    frozen = [match.group(1) for match in (FROZEN_ROW.match(line.rstrip("\n"))
                                           for line in text.splitlines()) if match]
    return summary, rows, frozen


def read_counterparts(path):
    """The Counterparts table as {row number: (upstream sha, counterpart sha, absorbed-by sha)}."""
    table = {}
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            match = COUNTERPART_TABLE_ROW.match(line.rstrip("\n"))
            if match:
                table[int(match.group(1))] = (match.group(2), match.group(3), match.group(4))
    return table


def check_ledger(args):
    path = args.check
    if not os.path.isfile(path):
        print("FAIL: ledger %s not found" % path)
        return 1
    summary, rows, frozen = read_ledger(path)
    counterparts = read_counterparts(path)
    # The ledger names F0 and U0 in its own Frozen objects section; the check trusts neither the
    # caller nor the filename, because the whole point is that a wrong range must not validate.
    if len(frozen) < 2:
        print("FAIL: the ledger has no Frozen objects section with F0 and U0")
        return 1
    range_base, upstream = frozen[0], frozen[1]
    if not rev(range_base) or not rev(upstream):
        print("FAIL: the ledger names objects this clone does not have (%s, %s)"
              % (range_base[:10], upstream[:10]))
        return 1
    if not is_ancestor(range_base, upstream):
        print("NOTE: F0 is not an ancestor of U0 - upstream rewrote the branch, so the range is "
              "the set of commits U0 carries that F0 does not. That is expected here and does "
              "not weaken the row set, which is derived from rev-list, not from ancestry.")
    tree = rev(args.first_parent)
    commits = parse_range(range_base, upstream)
    expected = [commit["sha"] for commit in commits]
    failures = []

    ledger_shas = [row[0] for row in rows]
    if len(set(ledger_shas)) != len(ledger_shas):
        failures.append("the ledger repeats a commit sha")
    missing = sorted(set(expected) - set(ledger_shas))
    foreign = sorted(set(ledger_shas) - set(expected))
    if missing:
        failures.append("missing %d frozen commits (first: %s)" % (len(missing),
                                                                 ", ".join(missing[:5])))
    if foreign:
        failures.append("%d rows cite commits outside the frozen range (first: %s)"
                        % (len(foreign), ", ".join(foreign[:5])))
    if len(rows) != len(expected):
        failures.append("ledger has %d rows, the frozen range has %d" % (len(rows), len(expected)))

    row_counts = {}
    for _, category, _ in rows:
        row_counts[category] = row_counts.get(category, 0) + 1
    for category, count in summary.items():
        if row_counts.get(category, 0) != count:
            failures.append("summary says %s=%d, the rows have %d"
                            % (category, count, row_counts.get(category, 0)))
    for category, count in row_counts.items():
        if summary.get(category, 0) != count:
            failures.append("the rows have %s=%d, the summary says %d"
                            % (category, count, summary.get(category, 0)))
    if sum(summary.values()) != len(expected):
        failures.append("summary counts sum to %d, the frozen range has %d"
                        % (sum(summary.values()), len(expected)))
    if sum(row_counts.values()) != len(expected):
        failures.append("row counts sum to %d, the frozen range has %d"
                        % (sum(row_counts.values()), len(expected)))

    blobs = tree_text(tree)
    by_sha = {commit["sha"]: commit for commit in commits}
    checked = 0
    for sha, category, decision in rows:
        commit = by_sha.get(sha)
        if commit is None:
            continue
        if category not in CATEGORIES:
            failures.append("%s has category %s, which is not in the whitelist" % (sha[:10],
                                                                                  category))
            continue
        if category == "MATCHED-H":
            verdict = decision.split(":", 1)[0].strip()
            if verdict == "STILL-PRESENT":
                checked += 1
                applies, error = reverse_applies(tree, commit["patch"], commit["paths"])
                if not applies:
                    failures.append("%s is claimed STILL-PRESENT but it no longer applies to %s"
                                    " (%s)" % (sha[:10], tree[:10], error.splitlines()[0] if error else ""))
            elif verdict == "REWRITTEN-EQUIVALENT":
                added_match = ADDED_CLAIM.search(decision)
                removed_match = REMOVED_CLAIM.search(decision)
                if not (added_match and removed_match):
                    failures.append("%s claims REWRITTEN-EQUIVALENT without an 'added N/M present, "
                                    "removed N/M gone' claim" % sha[:10])
                    continue
                present = sum(1 for path, part in commit["per_path"].items()
                              for line in part["added"]
                              if line in strip_lines(blobs.get(path, "")))
                gone = sum(1 for path, part in commit["per_path"].items()
                           for line in part["removed"]
                           if line not in strip_lines(blobs.get(path, "")))
                added_total = sum(len(part["added"]) for part in commit["per_path"].values())
                removed_total = sum(len(part["removed"]) for part in commit["per_path"].values())
                if (present < int(added_match.group(1))
                        or int(added_match.group(2)) != added_total
                        or gone < int(removed_match.group(1))
                        or int(removed_match.group(2)) != removed_total):
                    failures.append("%s claims added %s/%d present and removed %s/%d gone, the "
                                    "tree has %d/%d and %d/%d"
                                    % (sha[:10], added_match.group(1), added_total,
                                       removed_match.group(1), removed_total,
                                       present, added_total, gone, removed_total))
            elif verdict != "NO-IN-TREE-OBJECT":
                failures.append("%s starts with %r, which is not a tree verdict" % (sha[:10],
                                                                                   verdict))
        if category in LANDING_CATEGORIES:
            cited = [item for item in re.findall(r"\b[0-9a-f]{7,40}\b", decision)]
            if not cited:
                failures.append("%s only applies with a landing commit it does not cite" % sha[:10])
            for landing in cited:
                if not rev(landing):
                    continue
                if not is_ancestor(landing, tree):
                    failures.append("%s cites landing %s, which is not on %s's history"
                                    % (sha[:10], landing, tree[:10]))
            number = COUNTERPART_ROW_CLAIM.search(decision)
            if number:
                entry = counterparts.get(int(number.group(1)))
                if entry is None:
                    failures.append("%s cites Counterparts row %s, which the table does not have"
                                    % (sha[:10], number.group(1)))
                elif rev(entry[0]) != rev(sha):
                    failures.append("%s cites Counterparts row %s, which names %s"
                                    % (sha[:10], number.group(1), entry[0][:10]))
        pid_match = PID_CLAIM.search(decision)
        if pid_match and commit["patch_id"]:
            if not commit["patch_id"].startswith(pid_match.group(1)):
                failures.append("%s cites pid=%s, its patch-id is %s"
                                % (sha[:10], pid_match.group(1), commit["patch_id"][:12]))
    for category in LOST_CATEGORIES:
        if row_counts.get(category):
            failures.append("%d rows are %s; a lost row must be re-landed or re-judged"
                            % (row_counts[category], category))
    deferred = sum(row_counts.get(category, 0) for category in DEFERRED_CATEGORIES)
    if deferred:
        print("note: %d rows are deferred or unverified; a history merge may proceed, a "
              "content-complete claim may not" % deferred)
    if failures:
        print("FAIL: the ledger no longer matches the tree")
        for failure in failures:
            print("  -", failure)
        return 1
    print("PASS: %d rows cover exactly the %d non-merge commits in %s..%s; %d STILL-PRESENT "
          "claims re-verified against %s"
          % (len(rows), len(expected), range_base[:10], upstream[:10], checked, tree[:10]))
    return 0


# --------------------------------------------------------------------------- entry point


def range_patch_ids(rev_range):
    """patch-id -> commit for an explicit range, used to locate the absorbed counterpart."""
    log = subprocess.run(["git", "log", "-p", "--no-merges", "--no-color", "--reverse",
                          "--format=commit %H", rev_range],
                         capture_output=True, text=True, encoding="utf-8", errors="replace")
    hashed = subprocess.run(("git", "patch-id", "--stable"), input=log.stdout,
                            capture_output=True, text=True, encoding="utf-8",
                            errors="replace")
    out = {}
    for line in hashed.stdout.splitlines():
        fields = line.split()
        if len(fields) >= 2 and fields[1] != ORPHAN:
            out.setdefault(fields[0], fields[1])
    return out


def collect(args, tree):
    if args.first_parent_patchids and os.path.isfile(args.first_parent_patchids):
        fp_ids = {}
        with open(args.first_parent_patchids, encoding="utf-8") as handle:
            for line in handle:
                fields = line.split()
                if len(fields) >= 2 and fields[1] != ORPHAN:
                    fp_ids.setdefault(fields[0], fields[1])
    else:
        sys.stderr.write("computing the first-parent patch-id map (~100s on this repository)\n")
        fp_ids = first_parent_patch_ids(tree)
    if args.no_ancestry_search:
        all_ids = {}
    else:
        sys.stderr.write("computing the ancestry patch-id map (~150s on this repository)\n")
        all_ids = ancestry_patch_ids(tree)
    counterparts = {}
    absorbed_via = None
    if args.absorbed_range:
        start, _, end = args.absorbed_range.partition("..")
        if not (rev(start) and rev(end)):
            raise SystemExit("--absorbed-range %r does not resolve" % args.absorbed_range)
        counterparts = range_patch_ids(args.absorbed_range)
        sys.stderr.write("absorbed-lineage counterparts: %d patch-ids\n" % len(counterparts))
        absorbed_via = rev(args.absorbed_via) if args.absorbed_via else rev(end)
        if absorbed_via is None:
            raise SystemExit("--absorbed-via %r does not resolve" % args.absorbed_via)
    commits = parse_range(args.range_base, args.upstream)
    blobs = tree_text(tree)
    return [measure(commit, tree, blobs, fp_ids, all_ids, counterparts, absorbed_via)
            for commit in commits]


def main(argv=None):
    parser = argparse.ArgumentParser()
    parser.add_argument("--range-base", help="F0: the frozen lower bound")
    parser.add_argument("--upstream", help="U0: the frozen upstream tip")
    parser.add_argument("--first-parent", default="HEAD", help="the product tip tree to judge")
    parser.add_argument("--write", help="write the ledger to this path")
    parser.add_argument("--check", help="verify this existing ledger against the tree")
    parser.add_argument("--inventory", help="write the measured facts as TSV here")
    parser.add_argument("--overlay", help="JSON adjudication overlay {sha: {category, verdict, "
                                          "decision}}")
    parser.add_argument("--first-parent-patchids", help="reuse a precomputed patch-id map "
                                                       "(patch-id<space>commit per line)")
    parser.add_argument("--absorbed-range", help="A0..F0: the upstream range an earlier REAL "
                                                 "sync absorbed; used to locate the counterpart "
                                                 "commit a row's content actually landed through")
    parser.add_argument("--absorbed-via", help="the merge commit that absorbed that range "
                                               "(cited by RE-LANDED-PARTIAL rows)")
    parser.add_argument("--no-ancestry-search", action="store_true",
                        help="skip the second pass over all ancestry (slower, and the brief asks "
                             "for it, so it is on by default)")
    args = parser.parse_args(argv)

    if args.check:
        return check_ledger(args)
    if not (args.range_base and args.upstream):
        parser.error("--range-base and --upstream are required with --write/--inventory")
    tree = rev(args.first_parent)
    if tree is None:
        parser.error("cannot resolve --first-parent %r" % args.first_parent)
    rows = collect(args, tree)
    if args.inventory:
        write_inventory(rows, args.inventory)
        sys.stderr.write("wrote %s (%d rows)\n" % (args.inventory, len(rows)))
    if args.write:
        write_ledger(args.write, rows, args.range_base, args.upstream, tree,
                     load_overlay(args.overlay))
    if not (args.inventory or args.write):
        print("nothing to do: pass --write, --inventory or --check")
    return 0


if __name__ == "__main__":
    sys.exit(main())
