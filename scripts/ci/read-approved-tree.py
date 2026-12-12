#!/usr/bin/env python3
"""Read the tree a precheck run approved, and refuse an approval issued for something else.

The merge entry needs one answer: may this merge land, and which tree was approved for it. Keeping that
answer in a shell pipeline made the seam untestable, and it is the seam that failed twice - first a field
nothing wrote, then a reader that matched twelve characters of a ten-character note. So the reader is a
script with an exit code and a test.

Input is the directory a precheck artifact was downloaded into. The files it reads are the ones the guard
writes: `premerge-candidate=`, `premerge-tree=`, `premerge-upstream=` and `approved-tree=`.

Exit 0 with `approved-tree=<40-hex>` on stdout when an approval names exactly this candidate; exit 1 with
the reason on stderr otherwise. An approval for another candidate, an approval for another upstream, and
no approval at all are three different refusals, and they are told apart in the message.
"""

import argparse
import os
import re
import subprocess
import sys

CANDIDATE = re.compile(r"^premerge-candidate=([0-9a-f]{40})$", re.MULTILINE)
TREE = re.compile(r"^premerge-tree=([0-9a-f]{40})$", re.MULTILINE)
APPROVED = re.compile(r"^approved-tree=([0-9a-f]{40})$", re.MULTILINE)
BASELINE = re.compile(r"^premerge-base=([0-9a-f]{40})$", re.MULTILINE)
TARGET_REF = re.compile(r"^premerge-target=(.+)$", re.MULTILINE)
UPSTREAM = re.compile(r"^premerge-upstream=([0-9a-f]{40})$", re.MULTILINE)


def read_logs(directory):
    """Every text file under the artifact directory, concatenated. An artifact unpacks into whatever
    shape the upload used, so the reader does not assume a file name."""
    chunks = []
    for root, _, files in os.walk(directory):
        for name in sorted(files):
            path = os.path.join(root, name)
            try:
                with open(path, "rb") as handle:
                    raw = handle.read()
            except OSError:
                continue
            # An artifact carries whatever the runner wrote. Windows shells default to UTF-16LE, and a
            # reader that assumes UTF-8 sees NUL bytes between every character and no fields at all -
            # which is how a missing field and an unreadable file look identical from the outside.
            if raw.startswith(b"\xff\xfe") or raw.startswith(b"\xfe\xff"):
                chunks.append(raw.decode("utf-16", "replace"))
            else:
                chunks.append(raw.decode("utf-8", "replace"))
    # CRLF is the normal line ending on a Windows runner, and the backslash-r sits between the value and
    # the line end, so a pattern anchored with a dollar sign never matches. Normalise the endings here
    # rather than loosening every pattern.
    return "\n".join(chunks).replace("\r\n", "\n").replace("\r", "\n")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--precheck-dir", required=True, help="directory the precheck artifact was unpacked into")
    parser.add_argument("--candidate", required=True, help="the commit this merge will keep as its first parent")
    parser.add_argument("--upstream", help="when given, the approval must name this upstream too")
    parser.add_argument("--target-ref", help="the ref this landing moves. When given, the approval must "
                                             "name that same ref: two branches with the same tip are not "
                                             "the same branch")
    parser.add_argument("--target-sha", help="the target's current tip, when the caller already read it from "
                                             "the remote and there is no local ref to resolve")
    parser.add_argument("--target", help="the target branch's CURRENT tip. When given, the approval must "
                                         "have been issued against that same baseline: an approval for a "
                                         "branch that has moved since is not an approval for this write")
    args = parser.parse_args()

    if not os.path.isdir(args.precheck_dir):
        print("no approval: %s is not a directory" % args.precheck_dir, file=sys.stderr)
        return 1
    text = read_logs(args.precheck_dir)
    if not text.strip():
        print("no approval: the precheck artifact is empty", file=sys.stderr)
        return 1

    candidates = CANDIDATE.findall(text)
    trees = TREE.findall(text)
    approved = APPROVED.findall(text)
    upstreams = UPSTREAM.findall(text)
    if not trees and not approved:
        print("no approval: the artifact names no tree (looked for premerge-tree= and approved-tree=)",
              file=sys.stderr)
        return 1
    tree = (trees or approved)[0]
    if not candidates:
        print("no approval: the artifact does not say which candidate it judged", file=sys.stderr)
        return 1
    if args.candidate not in candidates:
        print("no approval for this candidate: the artifact approved %s, this merge keeps %s"
              % (", ".join(candidate[:10] for candidate in candidates), args.candidate[:10]), file=sys.stderr)
        return 1
    if args.upstream and upstreams and args.upstream not in upstreams:
        print("no approval for this upstream: the artifact approved %s, the merge records %s"
              % (", ".join(upstream[:10] for upstream in upstreams), args.upstream[:10]), file=sys.stderr)
        return 1
    baselines = BASELINE.findall(text)
    if args.target_sha:
        # A fresh checkout has no local branch to resolve, so the caller may pass the tip it read from the
        # remote. That is the value the artifact's premerge-base has to match either way.
        args.target = args.target_sha
    elif args.target and not re.match(r"^[0-9a-f]{40}$", args.target):
        # A ref is a legitimate argument: resolve it here rather than making every caller do it, because
        # the caller that forgot is the one that compared "refs/heads/testing" against a sha and refused.
        resolved = subprocess.run(("git", "rev-parse", "--verify", "--quiet", args.target + "^{commit}"),
                                  capture_output=True, text=True, encoding="utf-8")
        if resolved.returncode != 0:
            print("no approval: --target %s is neither a sha nor a resolvable ref" % args.target,
                  file=sys.stderr)
            return 1
        args.target = resolved.stdout.strip()
    target_refs = [name.strip() for name in TARGET_REF.findall(text)]
    if args.target_ref and target_refs and args.target_ref not in target_refs:
        print("no approval for this ref: the artifact approved %s, this landing moves %s"
              % (", ".join(target_refs), args.target_ref), file=sys.stderr)
        return 1
    if args.target_ref and not target_refs:
        print("no approval for this ref: the artifact does not say which ref it was issued for",
              file=sys.stderr)
        return 1
    if args.target:
        if not baselines:
            print("no approval for this baseline: the artifact does not say which target tip it was issued "
                  "against, so it cannot be an approval for %s" % args.target[:10], file=sys.stderr)
            return 1
        if args.target not in baselines:
            print("no approval for this baseline: the artifact approved on %s, the target is now %s"
                  % (baselines[0][:10], args.target[:10]), file=sys.stderr)
            return 1
    if approved and approved[0] != tree:
        print("no approval: the artifact names two different trees (%s and %s)"
              % (tree[:10], approved[0][:10]), file=sys.stderr)
        return 1
    print("approved-tree=%s" % tree)
    if baselines:
        print("approved-base=%s" % baselines[0])
    return 0


if __name__ == "__main__":
    sys.exit(main())
