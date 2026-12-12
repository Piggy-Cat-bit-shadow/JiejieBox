#!/usr/bin/env python3
"""Prepare and land one approved merge, where "the one that was checked" is a literal sha.

R20's two findings shaped this:

  * The strict gate checked one commit and the push carried another. So the merge is created ONCE, held
    under a ref, its full sha is printed, the gate runs on that sha, and the write only accepts that same
    sha back.
  * A lease on the old value makes the push safe against a concurrent move, but not against losing
    history: a new commit that does not contain the old tip still "wins" the compare-and-swap. So the old
    tip must be an ancestor of the merge before anything moves.

Two phases, because the gate has to run in between:

    --prepare        create the merge from the approved values, hold it, print landed-merge/landed-lease
    --commit SHA     verify the held object IS that sha, re-verify ancestry and lease, move the target

Either phase runs every check it can and refuses with a reason; `--commit` re-checks rather than trusting
the prepare output, because the ref could have moved between the two steps.
"""

import argparse
import os
import re
import subprocess
import sys

HOLD = "refs/jiejiebox/land-candidate"
CANDIDATE = re.compile(r"^premerge-candidate=([0-9a-f]{40})$", re.MULTILINE)
TREE = re.compile(r"^premerge-tree=([0-9a-f]{40})$", re.MULTILINE)
BASELINE = re.compile(r"^premerge-base=([0-9a-f]{40})$", re.MULTILINE)
UPSTREAM = re.compile(r"^premerge-upstream=([0-9a-f]{40})$", re.MULTILINE)
TARGET_REF = re.compile(r"^premerge-target=(.+)$", re.MULTILINE)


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


def approved(path):
    """The approved triple, or the reason there is none."""
    if not os.path.isdir(path):
        return None, "%s is not a directory" % path
    text = read_logs(path)
    if not text.strip():
        return None, "the precheck artifact is empty"
    candidates = CANDIDATE.findall(text)
    trees = TREE.findall(text)
    baselines = BASELINE.findall(text)
    upstreams = UPSTREAM.findall(text)
    if not candidates:
        return None, "the artifact does not say which candidate it judged"
    if not trees:
        return None, "the artifact names no tree"
    if not baselines:
        return None, "the artifact does not say which target tip it was issued against"
    return {"candidate": candidates[0], "tree": trees[0], "baseline": baselines[0],
            "upstreams": upstreams, "targets": [name.strip() for name in TARGET_REF.findall(text)]}, None


def remote_tip(remote, ref):
    result = git("ls-remote", remote, ref, check=False)
    if result.returncode != 0:
        return None, result.stderr.strip()
    for line in result.stdout.splitlines():
        parts = line.split()
        if len(parts) == 2 and parts[1] == ref:
            return parts[0], None
    return None, "the remote has no %s" % ref


def check_approval(values, target, upstream, remote=None, target_required=True):
    """Everything that has to be true of the artifact, the candidate and the target, in one place."""
    candidate_tree = git("rev-parse", values["candidate"] + "^{tree}", check=False)
    if candidate_tree.returncode != 0:
        return None, "%s is not a commit in this clone" % values["candidate"][:10]
    if candidate_tree.stdout.strip() != values["tree"]:
        return None, ("the approved tree is %s, but %s has tree %s"
                      % (values["tree"][:10], values["candidate"][:10],
                         candidate_tree.stdout.strip()[:10]))
    if values["upstreams"] and upstream not in values["upstreams"]:
        return None, ("the artifact approved upstream %s, this records %s"
                      % (values["upstreams"][0][:10], upstream[:10]))
    # The ref itself is part of the approval: two branches can share a tip, and landing on the other one is
    # not what was approved. R21's second refusal.
    if not values["targets"]:
        return None, "the artifact does not say which ref it was issued for"
    if target not in values["targets"]:
        return None, ("the artifact approved %s, this landing moves %s"
                      % (", ".join(values["targets"]), target))
    if remote:
        target_now, why = remote_tip(remote, target)
        if target_now is None:
            return None, why
    else:
        resolved_now = git("rev-parse", target, check=False)
        if resolved_now.returncode != 0:
            return None, "%s does not exist" % target
        target_now = resolved_now.stdout.strip()
    if target_required and target_now != values["baseline"]:
        return None, ("the approval was issued against %s, the target is now %s"
                      % (values["baseline"][:10], target_now[:10]))
    return target_now, None


def create_merge(values, upstream):
    created = git("commit-tree", values["tree"], "-p", values["candidate"], "-p", upstream, "-m",
                  "merge: record %s as an ancestor of %s" % (upstream[:12], values["candidate"][:12]))
    if created.returncode != 0:
        return None, "cannot create the merge object: %s" % created.stderr.strip()
    merge = created.stdout.strip()
    readback_tree = git("rev-parse", merge + "^{tree}").stdout.strip()
    readback_first = git("rev-parse", merge + "^1").stdout.strip()
    readback_second = git("rev-parse", merge + "^2").stdout.strip()
    if readback_tree != values["tree"] or readback_first != values["candidate"] \
            or readback_second != upstream:
        return None, ("the created merge does not read back as approved (tree %s, parents %s %s)"
                      % (readback_tree[:10], readback_first[:10], readback_second[:10]))
    return merge, None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--precheck-dir", required=True)
    parser.add_argument("--target", required=True)
    parser.add_argument("--remote", help="when given, the target's current tip is read from this "
                                         "remote and the write is pushed to it with a lease. A landing "
                                         "that needs a local branch cannot run from a fresh checkout, "
                                         "which is where it runs")
    parser.add_argument("--upstream", required=True)
    parser.add_argument("--prepare", action="store_true",
                        help="create and hold the merge, print its sha, move nothing")
    parser.add_argument("--commit", metavar="SHA",
                        help="land exactly this sha, which must be the held one")
    args = parser.parse_args()
    if not args.prepare and not args.commit:
        parser.error("one of --prepare or --commit is required")

    def refuse(reason):
        print("REFUSED: %s" % reason)
        print("target=%s unchanged" % args.target)
        return 1

    values, reason = approved(args.precheck_dir)
    if values is None:
        return refuse(reason)
    target_now, reason = check_approval(values, args.target, args.upstream, remote=args.remote)
    if reason:
        return refuse(reason)

    # The old tip has to be inside the new commit. A lease makes the swap safe against a concurrent move;
    # it does not make it a fast-forward, and R20's second finding was exactly a swap that dropped history.
    def contains_old(merge):
        ancestry = git("merge-base", "--is-ancestor", target_now, merge, check=False)
        return ancestry.returncode == 0

    if args.prepare:
        merge, reason = create_merge(values, args.upstream)
        if merge is None:
            return refuse(reason)
        if not contains_old(merge):
            return refuse("the merge does not contain the target's current tip %s, so landing it would "
                          "drop history" % target_now[:10])
        git("update-ref", HOLD, merge)
        print("landed-merge=%s" % merge)
        print("landed-lease=%s" % target_now)
        print("landed-target=%s" % args.target)
        print("PREPARED: %s (tree %s, first parent %s, second parent %s); the gate runs on this sha"
              % (merge, values["tree"][:10], values["candidate"][:10], args.upstream[:10]))
        return 0

    # --commit: the sha the gate judged, or nothing.
    held = git("rev-parse", HOLD, check=False)
    if held.returncode != 0:
        return refuse("no prepared merge is held; run --prepare first")
    held = held.stdout.strip()
    if held != args.commit:
        return refuse("the prepared merge is %s, this would land %s" % (held[:10], args.commit[:10]))
    held_tree = git("rev-parse", held + "^{tree}").stdout.strip()
    held_first = git("rev-parse", held + "^1").stdout.strip()
    held_second = git("rev-parse", held + "^2").stdout.strip()
    if held_tree != values["tree"] or held_first != values["candidate"] \
            or held_second != args.upstream:
        return refuse("the held merge is not the approved one (tree %s, parents %s %s)"
                      % (held_tree[:10], held_first[:10], held_second[:10]))
    if not contains_old(held):
        return refuse("the merge does not contain the target's current tip %s" % target_now[:10])
    if args.remote:
        # The compare-and-swap happens at the remote, against the value it reported a moment ago. Then the
        # readback asks the remote again: a local ref is not evidence of what the branch now is.
        pushed = git("push", "--force-with-lease=%s:%s" % (args.target, target_now), args.remote,
                     "%s:%s" % (held, args.target), check=False)
        if pushed.returncode != 0:
            return refuse("the remote refused the push: %s" % pushed.stderr.strip())
        landed, why = remote_tip(args.remote, args.target)
        if landed is None:
            return refuse(why)
        if landed != args.commit:
            return refuse("the remote is at %s, not %s" % (landed[:10], args.commit[:10]))
    else:
        updated = git("update-ref", args.target, held, target_now, check=False)
        if updated.returncode != 0:
            return refuse("the ref moved under us: %s" % updated.stderr.strip())
        landed = git("rev-parse", args.target).stdout.strip()
        if landed != args.commit:
            return refuse("the ref moved to %s, not to %s" % (landed[:10], args.commit[:10]))
    git("update-ref", "-d", HOLD, check=False)
    print("landed-merge=%s" % landed)
    print("landed-lease=%s" % target_now)
    print("LANDED: %s is now %s (was %s, tree %s)%s" % (args.target, landed, target_now,
                                                       values["tree"][:10],
                                                       " on the remote" if args.remote else ""))
    return 0


if __name__ == "__main__":
    sys.exit(main())
