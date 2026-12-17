#!/usr/bin/env python3
"""Read the tree a precheck run approved, and refuse an approval issued for something else.

The merge entry needs one answer: may this merge land, and which tree was approved for it. Keeping that
answer in a shell pipeline made the seam untestable, and it is the seam that failed twice - first a field
nothing wrote, then a reader that matched twelve characters of a ten-character note. So the reader is a
script with an exit code and a test.

Input is the directory a precheck artifact was downloaded into. An approval is ONE complete record, the
strict candidate run's `guard-precheck-head.log`. Fields are read from that single file and nowhere else:
an artifact also carries the separate baseline log and other evidence, and concatenating files let fields
from one record complete another. A record must name all five coordinates - candidate, tree, baseline,
target ref and upstream - carry the strict run's `precheck-verdict=PASS`, and agree with every coordinate
the caller is about to write. Nothing is filled in from a second file, and a missing or contradictory
field is refused rather than tolerated.

Exit 0 with `approved-tree=<40-hex>` on stdout when an approval names exactly this candidate; exit 1 with
the reason on stderr otherwise. An approval for another candidate, an approval for another upstream, and
no approval at all are different refusals, and they are told apart in the message.
"""

import argparse
import os
import re
import subprocess
import sys

# The one record a successful strict precheck writes. The baseline check and every other log in the
# artifact are deliberately NOT read here.
APPROVAL_RECORD = "guard-precheck-head.log"
# Printed by upstream-merge-guard.py only after a strict --premerge run returned from every gate clean.
VERDICT = re.compile(r"^precheck-verdict=PASS$", re.MULTILINE)
APPROVED = re.compile(r"^approved-tree=([0-9a-f]{40})$", re.MULTILINE)
FIELDS = (
    ("candidate", "premerge-candidate", re.compile(r"^premerge-candidate=([0-9a-f]{40})$", re.MULTILINE)),
    ("tree", "premerge-tree", re.compile(r"^premerge-tree=([0-9a-f]{40})$", re.MULTILINE)),
    ("baseline", "premerge-base", re.compile(r"^premerge-base=([0-9a-f]{40})$", re.MULTILINE)),
    ("target_ref", "premerge-target", re.compile(r"^premerge-target=(.+)$", re.MULTILINE)),
    ("upstream", "premerge-upstream", re.compile(r"^premerge-upstream=([0-9a-f]{40})$", re.MULTILINE)),
)


def decode(raw):
    # An artifact carries whatever the runner wrote. Windows shells default to UTF-16LE, and a reader that
    # assumes UTF-8 sees NUL bytes between every character and no fields at all - which is how a missing
    # field and an unreadable file look identical from the outside.
    if raw.startswith(b"\xff\xfe") or raw.startswith(b"\xfe\xff"):
        text = raw.decode("utf-16", "replace")
    else:
        text = raw.decode("utf-8", "replace")
    # CRLF is the normal line ending on a Windows runner, and the backslash-r sits between the value and
    # the line end, so a pattern anchored with a dollar sign never matches. Normalise the endings here
    # rather than loosening every pattern.
    return text.replace("\r\n", "\n").replace("\r", "\n")


def read_approval(directory):
    """Return ({candidate, tree, baseline, target_ref, upstream}, None), or (None, reason).

    The record file is selected by name, never by directory order. Other artifact files - the baseline
    log in particular - are ignored: mixing their fields into this one is exactly the seam this reader
    exists to close.
    """
    if not os.path.isdir(directory):
        return None, "%s is not a directory" % directory
    paths = []
    for root, _, files in os.walk(directory):
        for name in files:
            if name == APPROVAL_RECORD:
                paths.append(os.path.join(root, name))
    if not paths:
        return None, ("the precheck artifact has no %s: an approval is the one strict candidate record, "
                      "not an agreement assembled from other logs" % APPROVAL_RECORD)
    if len(paths) != 1:
        return None, ("the precheck artifact has %d %s files; which record is the approval is ambiguous"
                      % (len(paths), APPROVAL_RECORD))
    try:
        with open(paths[0], "rb") as handle:
            text = decode(handle.read())
    except OSError as exc:
        return None, "cannot read %s: %s" % (paths[0], exc)
    if not text.strip():
        return None, "%s is empty" % APPROVAL_RECORD

    record = {}
    for key, field, pattern in FIELDS:
        values = [value.strip() for value in pattern.findall(text)]
        distinct = sorted(set(values))
        if not distinct:
            return None, ("%s does not contain %s=..., so the record is incomplete"
                          % (APPROVAL_RECORD, field))
        if len(distinct) > 1:
            return None, ("%s has conflicting %s values (%s), so the record does not name one candidate"
                          % (APPROVAL_RECORD, field, ", ".join(value[:60] for value in distinct[:3])))
        if not distinct[0]:
            return None, "%s has an empty %s value" % (APPROVAL_RECORD, field)
        record[key] = distinct[0]

    verdicts = VERDICT.findall(text)
    if not verdicts:
        return None, ("%s has no precheck-verdict=PASS: only a strict precheck that completed every "
                      "gate is an approval" % APPROVAL_RECORD)
    if len(verdicts) != 1:
        return None, ("%s has %d precheck-verdict=PASS lines; an approval is one completed run"
                      % (APPROVAL_RECORD, len(verdicts)))
    for approved in APPROVED.findall(text):
        if approved != record["tree"]:
            return None, ("%s names approved-tree %s but premerge-tree %s"
                          % (APPROVAL_RECORD, approved[:10], record["tree"][:10]))
    return record, None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--precheck-dir", required=True, help="directory the precheck artifact was unpacked into")
    parser.add_argument("--candidate", required=True, help="the commit this merge will keep as its first parent")
    parser.add_argument("--upstream", required=True, help="the approval must name this upstream too")
    parser.add_argument("--target-ref", required=True, help="the ref this landing moves. The approval must "
                                                            "name that same ref: two branches with the same "
                                                            "tip are not the same branch")
    parser.add_argument("--target-sha", help="the target's current tip, when the caller already read it from "
                                             "the remote and there is no local ref to resolve")
    parser.add_argument("--target", help="the target branch's CURRENT tip. When given, the approval must "
                                         "have been issued against that same baseline: an approval for a "
                                         "branch that has moved since is not an approval for this write")
    args = parser.parse_args()
    if not args.target_sha and not args.target:
        parser.error("one of --target-sha or --target is required: an approval is bound to a baseline")

    record, reason = read_approval(args.precheck_dir)
    if record is None:
        print("no approval: %s" % reason, file=sys.stderr)
        return 1
    if record["candidate"] != args.candidate:
        print("no approval for this candidate: the record approved %s, this merge keeps %s"
              % (record["candidate"][:10], args.candidate[:10]), file=sys.stderr)
        return 1
    if record["upstream"] != args.upstream:
        print("no approval for this upstream: the record approved %s, the merge records %s"
              % (record["upstream"][:10], args.upstream[:10]), file=sys.stderr)
        return 1
    if record["target_ref"] != args.target_ref:
        print("no approval for this ref: the record approved %s, this landing moves %s"
              % (record["target_ref"], args.target_ref), file=sys.stderr)
        return 1

    target = args.target_sha or args.target
    if not args.target_sha and not re.match(r"^[0-9a-f]{40}$", target):
        # A ref is a legitimate argument: resolve it here rather than making every caller do it, because
        # the caller that forgot is the one that compared "refs/heads/testing" against a sha and refused.
        resolved = subprocess.run(("git", "rev-parse", "--verify", "--quiet", target + "^{commit}"),
                                  capture_output=True, text=True, encoding="utf-8")
        if resolved.returncode != 0:
            print("no approval: --target %s is neither a sha nor a resolvable ref" % target,
                  file=sys.stderr)
            return 1
        target = resolved.stdout.strip()
    if record["baseline"] != target:
        print("no approval for this baseline: the record approved on %s, the target is now %s"
              % (record["baseline"][:10], target[:10]), file=sys.stderr)
        return 1

    print("approved-tree=%s" % record["tree"])
    print("approved-base=%s" % record["baseline"])
    return 0


if __name__ == "__main__":
    sys.exit(main())
