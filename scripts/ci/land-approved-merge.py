"""The landing half of the approval chain, rewritten for R19's three findings.

Findings, and what each one changes here:

  * The landing consumed fields the precheck did not write. It now consumes exactly one set, and the
    precheck writes that set for the PR path too.
  * A merge sha could be substituted for another with the same tree and parents, so the reviewed sha was
    not bound. The landing no longer accepts a merge at all: it CREATES it from the approved tree, the
    approved candidate and the frozen upstream, then lands that object and reads it back.
  * The remote write was a plain push, which has no compare-and-swap. The local update is
    `update-ref` with the old value, the remote push is `--force-with-lease` against the same old value,
    and the script prints the lease so the push step cannot use a different one.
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
    parser.add_argument("--target", required=True, help="the branch ref to move, e.g. refs/heads/testing")
    parser.add_argument("--upstream", required=True)
    parser.add_argument("--dry-run", action="store_true", help="run every check, create and move nothing")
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
    if not candidates:
        return refuse("the artifact does not say which candidate it judged")
    if not trees:
        return refuse("the artifact names no tree")
    if not baselines:
        return refuse("the artifact does not say which target tip it was issued against")
    if upstreams and args.upstream not in upstreams:
        return refuse("the artifact approved upstream %s, this records %s"
                      % (upstreams[0][:10], args.upstream[:10]))

    candidate = candidates[0]
    tree = trees[0]
    issued_on = baselines[0]
    candidate_tree = git("rev-parse", candidate + "^{tree}", check=False)
    if candidate_tree.returncode != 0:
        return refuse("%s is not a commit in this clone" % candidate[:10])
    if candidate_tree.stdout.strip() != tree:
        return refuse("the approved tree is %s, but %s has tree %s"
                      % (tree[:10], candidate[:10], candidate_tree.stdout.strip()[:10]))
    target_now = git("rev-parse", args.target, check=False)
    if target_now.returncode != 0:
        return refuse("%s does not exist" % args.target)
    target_now = target_now.stdout.strip()
    if target_now != issued_on:
        return refuse("the approval was issued against %s, the target is now %s"
                      % (issued_on[:10], target_now[:10]))

    # The merge is built here rather than accepted from outside, so the object that lands is the object
    # this process created from the approved values. Nothing else can be substituted for it.
    created = git("commit-tree", tree, "-p", candidate, "-p", args.upstream, "-m",
                  "merge: record %s as an ancestor of %s" % (args.upstream[:12], candidate[:12]))
    if created.returncode != 0:
        return refuse("cannot create the merge object: %s" % created.stderr.strip())
    merge = created.stdout.strip()
    readback_tree = git("rev-parse", merge + "^{tree}").stdout.strip()
    readback_first = git("rev-parse", merge + "^1").stdout.strip()
    readback_second = git("rev-parse", merge + "^2").stdout.strip()
    if readback_tree != tree or readback_first != candidate or readback_second != args.upstream:
        return refuse("the created merge does not read back as approved (tree %s, parents %s %s)"
                      % (readback_tree[:10], readback_first[:10], readback_second[:10]))

    if args.dry_run:
        print("WOULD LAND: %s -> %s (tree %s, first parent %s, second parent %s, lease %s)"
              % (args.target, merge, tree, candidate[:10], args.upstream[:10], target_now))
        return 0

    updated = git("update-ref", args.target, merge, target_now, check=False)
    if updated.returncode != 0:
        return refuse("the ref moved under us: %s" % updated.stderr.strip())
    landed = git("rev-parse", args.target).stdout.strip()
    if landed != merge:
        return refuse("the ref moved to %s, not to %s" % (landed[:10], merge[:10]))
    # Both facts a push needs, on their own lines: what to push, and the old value to lease against.
    print("landed-merge=%s" % merge)
    print("landed-lease=%s" % target_now)
    print("LANDED: %s is now %s (was %s, tree %s)" % (args.target, landed, target_now, tree))
    return 0


if __name__ == "__main__":
    sys.exit(main())
