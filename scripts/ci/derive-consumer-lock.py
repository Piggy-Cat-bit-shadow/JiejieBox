#!/usr/bin/env python3
"""Derive `consumer.lock_sha256` from the frozen consumer commit's lock-file bytes.

# Why this exists

R6's third hardening note: the field was hand-maintained. A hand-typed digest is right until the
lock file changes by one byte, and the failure mode is not a wrong number - it is a number nobody
re-derived, compared against a lock that has moved. The frozen consumer commit is the authority, so
the digest is computed from the blob at that commit, and this script is the only thing that should
ever write the field.

The bytes are taken from `git cat-file` exactly as stored. Reading the file through a shell or an
editor can add a byte order mark or rewrite the line endings, and both change the digest: for the
current consumer, the raw blob hashes to the recorded value while the same content round-tripped
through a UTF-8-with-BOM writer does not.

# Usage

    python scripts/ci/derive-consumer-lock.py            # check: exit 0 when the field is derived correctly
    python scripts/ci/derive-consumer-lock.py --write    # write the derived value into the binding
    python scripts/ci/derive-consumer-lock.py --commit <sha>   # negative control: derive from another commit

Only `lock_sha256` is written, and it is written by replacing that one line, so `--write` on a correct
binding is a no-op on disk and the file keeps its hand-written layout.
"""
import argparse
import hashlib
import json
import os
import re
import subprocess
import sys


def git(root, *args, binary=False):
    result = subprocess.run(("git", "-C", root) + args, capture_output=True)
    if result.returncode != 0:
        raise SystemExit("git %s failed: %s" % (" ".join(args), result.stderr.decode("utf-8", "replace").strip()))
    return result.stdout if binary else result.stdout.decode("utf-8", "replace")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", default=".")
    parser.add_argument("--binding", default=os.path.join("release", "android-libbox-binding.json"))
    parser.add_argument("--commit", default=None,
                        help="read the lock at this commit instead of the binding's frozen consumer "
                             "(the negative control: a different consumer must derive a different digest)")
    parser.add_argument("--write", action="store_true",
                        help="replace consumer.lock_sha256 with the derived value")
    args = parser.parse_args()

    binding_path = args.binding if os.path.isabs(args.binding) else os.path.join(args.root, args.binding)
    with open(binding_path, encoding="utf-8") as handle:
        binding = json.load(handle)
    consumer = binding.get("consumer") or {}
    for field in ("path", "commit", "lock", "lock_sha256"):
        if not consumer.get(field):
            raise SystemExit("consumer.%s is missing from %s" % (field, binding_path))

    tree = os.path.join(args.root, consumer["path"])
    if not os.path.isdir(tree):
        raise SystemExit("%s is not a checkout; the frozen consumer's bytes are not reachable" % tree)
    commit = args.commit or consumer["commit"]
    if args.commit:
        # The negative control names a commit; it must still be a commit this checkout has.
        git(tree, "cat-file", "-e", commit + "^{commit}")
    raw = git(tree, "cat-file", "blob", "%s:%s" % (commit, consumer["lock"]), binary=True)
    derived = hashlib.sha256(raw).hexdigest()

    recorded = str(consumer["lock_sha256"]).lower()
    print("consumer  %s@%s" % (consumer["commit"], consumer["path"]))
    print("lock      %s (%d bytes at %s)" % (consumer["lock"], len(raw), commit[:10]))
    print("derived   %s" % derived)
    print("recorded  %s" % recorded)

    if args.commit:
        if derived == recorded:
            print("REFUSED: a different commit derived the same digest, so this control proves nothing")
            return 1
        print("control ok: deriving from %s does not reproduce the recorded digest" % commit[:10])
        return 0

    if derived == recorded:
        print("OK: the recorded digest is the frozen consumer lock's own bytes")
        return 0
    if not args.write:
        print("MISMATCH: the recorded digest is not derivable from the frozen consumer; re-run with --write")
        return 1

    # Replace the one line: rewriting the whole document would reflow a hand-written file.
    with open(binding_path, encoding="utf-8") as handle:
        text = handle.read()
    pattern = re.compile(r'("lock_sha256"\s*:\s*")[0-9a-fA-F]{64}(")')
    if not pattern.search(text):
        raise SystemExit("no lock_sha256 line to replace in %s" % binding_path)
    with open(binding_path, "w", encoding="utf-8", newline="") as handle:
        handle.write(pattern.sub(lambda match: match.group(1) + derived + match.group(2), text, count=1))
    print("WROTE %s" % derived)
    return 0


if __name__ == "__main__":
    sys.exit(main())
