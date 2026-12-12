#!/usr/bin/env python3
"""Land a reviewed merge on a branch, or refuse and leave the branch where it was.

R18's finding: everything so far checked commits, and the branch was already updated by the time the
check ran. A gate that runs after the write can only complain. This is the write itself, and it is the
only thing here that moves a ref.

It moves the ref only when all of these hold, and each refusal names which one failed:

  * the precheck artifact names the candidate this merge keeps as its first parent,
  * the artifact names the target branch's tip as it was when the precheck ran, and that tip is still
    there - an approval for a branch that has moved is not an approval for this write,
  * the merge's first parent is the candidate, its second parent is the frozen upstream, and its tree is
    the first parent's tree (an ancestry record, not a content change),
  * the tree the artifact approved is the tree that is about to land.

`--dry-run` performs every check and stops before the update, which is what the refusal controls use.
"""

import argparse
import os
import re
import subprocess
import sys

CANDIDATE = re.compile(r"^premerge-candidate=([0-9a-f]{40})$", re.MULTILINE)
TREE = re.compile(r"^premerge-tree=([0-9a-f]{40})$", re.MULTILINE)
BASELINE = re.compile(r"^premerge-base=([0-9a-f]{40})$", re.MULTILINE)
UPSTREAM = re.compile(r"^premerge-upstream=([0-9a-f]{40})$", re.MULTILINE)
APPROVED = re.compile(r"^approved-tree=([0-9a-f]{40})$", re.MULTILINE)


def git(*args, check=True):
    result = subprocess.run(("git",) + args, capture_output=True, text=True, encoding="utf-8",
                            errors="replace")
    if check and result.returncode != 0:
        raise SystemExit("git %s: %s" % (" ".join(args), result.stderr.strip()))
    return result


def read_logs(directory):
    chunks = []
    for root, _, files in os.walk(directory):
        for name in sorted(files):
            try:
                with open(os.path.join(root, name), "rb") as handle:
                    raw = handle.read()
            except OSError:
                continue
            if raw.startswith(b"\xff\xfe") or raw.startswith(b"\xfe\xff"):
                chunks.append(raw.decode("utf-16", "replace"))
            else:
                chunks.append(raw.decode("utf-8", "replace"))
    return "\n".join(chunks).replace("\r\n", "\n").replace("\r", "\n")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--precheck-dir", required=True)
    parser.add_argument("--merge", required=True, help="the merge commit to land")
    parser.add_argument("--target", required=True, help="the branch ref to move, e.g. refs/heads/testing")
    parser.add_argument("--upstream", required=True)
    parser.add_argument("--dry-run", action="store_true", help="run every check, move nothing")
    args = parser.parse_args()

    def refuse(reason):
        print("REFUSED: %s" % reason)
        print("target=%s unchanged" % args.target)
        return 1

    if not os.path.isdir(args.precheck_dir):
        return refuse("%s is not a directory" % args.precheck_dir)
    text = read_logs(args.precheck_dir)
    if not text.strip():
        return refuse("the precheck artifact is empty")

    candidates = CANDIDATE.findall(text)
    trees = TREE.findall(text)
    baselines = BASELINE.findall(text)
    upstreams = UPSTREAM.findall(text)
    approved = APPROVED.findall(text)
    if not candidates:
        return refuse("the artifact does not say which candidate it judged")
    if not baselines:
        return refuse("the artifact does not say which target tip it was issued against")
    tree = (trees or approved)[0] if (trees or approved) else None
    if tree is None:
        return refuse("the artifact names no tree")

    first_parent = git("rev-parse", args.merge + "^1", check=False)
    if first_parent.returncode != 0:
        return refuse("%s is not a merge commit" % args.merge[:10])
    first_parent = first_parent.stdout.strip()
    second_parent = git("rev-parse", args.merge + "^2", check=False).stdout.strip()
    merge_tree = git("rev-parse", args.merge + "^{tree}").stdout.strip()
    first_tree = git("rev-parse", first_parent + "^{tree}").stdout.strip()
    target_now = git("rev-parse", args.target, check=False)

    if first_parent not in candidates:
        return refuse("the artifact approved %s; this merge keeps %s"
                      % (", ".join(candidate[:10] for candidate in candidates), first_parent[:10]))
    if second_parent != args.upstream:
        return refuse("the merge's second parent is %s, not the frozen upstream %s"
                      % (second_parent[:10], args.upstream[:10]))
    if merge_tree != first_tree:
        return refuse("the merge changes content (tree %s, first parent's tree %s); an ancestry record "
                      "keeps the first parent's tree" % (merge_tree[:10], first_tree[:10]))
    if tree != merge_tree:
        return refuse("the artifact approved tree %s, the merge lands tree %s"
                      % (tree[:10], merge_tree[:10]))
    if upstreams and args.upstream not in upstreams:
        return refuse("the artifact approved upstream %s, this records %s"
                      % (upstreams[0][:10], args.upstream[:10]))
    if target_now.returncode != 0:
        return refuse("%s does not exist" % args.target)
    target_now = target_now.stdout.strip()
    if target_now not in baselines:
        return refuse("the approval was issued against %s, the target is now %s"
                      % (baselines[0][:10], target_now[:10]))

    if args.dry_run:
        print("WOULD LAND: %s -> %s (tree %s, approved on baseline %s)"
              % (args.target, args.merge[:10], merge_tree[:10], target_now[:10]))
        return 0

    git("update-ref", args.target, args.merge, target_now)
    landed = git("rev-parse", args.target).stdout.strip()
    if landed != args.merge:
        return refuse("the ref moved to %s, not to %s" % (landed[:10], args.merge[:10]))
    print("LANDED: %s is now %s (was %s, tree %s)" % (args.target, landed, target_now, merge_tree))
    return 0


if __name__ == "__main__":
    sys.exit(main())
