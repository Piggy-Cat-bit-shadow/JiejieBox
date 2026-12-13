#!/usr/bin/env python3
"""Decide whether a push changed the Android AAR's build inputs.

TRIG-01 shipped a guard that compared the digest of HEAD with the producer recorded in
`release/android-libbox-binding.json`. That answers "is HEAD the frozen producer's input set", not
"did this push change the inputs", and the recorded value was `build_inputs.digest` - a composite
that includes the client's NDK pin. `inputs` cannot produce that value without a client checkout,
so the two sides were different quantities and could never compare equal: every push that matched
`push.paths` built, including the three confirmed waste runs.

This decides from the push itself:

  digest(github.event.before) == digest(HEAD)  -> the push changed no input, skip the build

That also covers "the source moved since the producer but this push did not touch it", which the
producer comparison could not express. A `before` that cannot be trusted (new branch, first push,
force push, a checkout that does not contain it) falls back to the binding's `source_digest` - the
same source-scoped value `inputs` prints - and says so in the reason. The composite
`build_inputs.digest` is deliberately never used here: it is the value this guard mis-compared
against, and it is not reproducible in this job.

Usage:
    python scripts/ci/android-core-guard.py decide --root . --head "$GITHUB_SHA" --before "$BEFORE"

Exit status is 0 for a decision, 2 when a digest cannot be computed (the workflow then fails the
job instead of silently building or skipping).
"""
import argparse
import importlib.util
import json
import os
import re
import subprocess
import sys

ZERO_SHA = "0" * 40
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
DEFAULT_BINDING = os.path.join("release", "android-libbox-binding.json")
DEFAULT_BINDING_SCRIPT = os.path.join("scripts", "ci", "android-libbox-binding.py")


class GuardError(Exception):
    pass


def load_binding_module(root, script=None):
    path = script or os.path.join(root, DEFAULT_BINDING_SCRIPT)
    if not os.path.isfile(path):
        raise GuardError("the binding module is missing: %s" % path)
    spec = importlib.util.spec_from_file_location("android_libbox_binding", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git(root, *args):
    return subprocess.run(("git", "-C", root) + args, capture_output=True, text=True,
                          encoding="utf-8", errors="replace")


def head_sha(root, rev):
    result = git(root, "rev-parse", rev)
    if result.returncode != 0:
        raise GuardError("cannot resolve %s: %s" % (rev, result.stderr.strip()))
    return result.stdout.strip()


def digest(root, rev, binding_module=None):
    """The source-scoped build-input digest at `rev` (the value `inputs` prints)."""
    binding = binding_module or load_binding_module(root)
    try:
        return binding.input_digest(root, rev)[0]
    except Exception as exc:  # Failure is not importable without the script's sys.path setup
        raise GuardError("cannot compute the input digest at %s: %s" % (rev, exc)) from exc


def before_is_trustworthy(root, before, head):
    """Whether digest(before) answers "what did this push change?".

    A missing/zero `before` is a new branch or the first push; an object the checkout does not have
    is a force push (the old tip is no longer reachable) or a shallow fetch; a `before` that is not
    an ancestor is a history rewrite. All three fall back to the binding.
    """
    if not before:
        return False, "no before commit (new branch or first push)"
    if not SHA_RE.fullmatch(before):
        return False, "before is not a full commit SHA"
    if before == ZERO_SHA:
        return False, "before is the all-zero SHA (new branch)"
    if git(root, "cat-file", "-e", before + "^{commit}").returncode != 0:
        return False, "before is not in this checkout (force push or shallow fetch)"
    if git(root, "merge-base", "--is-ancestor", before, head).returncode != 0:
        return False, "before is not an ancestor of HEAD (force push)"
    return True, "push"


def decide(root, head, before, recorded_inputs, binding_module=None):
    """Return (unchanged, reason) for one push.

    `recorded_inputs` is the binding's `build_inputs` mapping. Only `source_digest` may be used: the
    composite `digest` names the NDK pin of a client checkout this job does not have.
    """
    head = head_sha(root, head)
    head_digest = digest(root, head, binding_module)
    usable, why = before_is_trustworthy(root, before, head)
    if usable:
        before_digest = digest(root, before, binding_module)
        return before_digest == head_digest, "push:%s..%s" % (before[:12], head[:12])
    recorded = recorded_inputs.get("source_digest") if isinstance(recorded_inputs, dict) else None
    if not recorded:
        raise GuardError("the binding records no build_inputs.source_digest for the fallback")
    return head_digest == recorded, "fallback:%s" % why


def load_recorded(root, binding_path):
    path = binding_path if os.path.isabs(binding_path) else os.path.join(root, binding_path)
    with open(path, encoding="utf-8") as handle:
        binding = json.load(handle)
    inputs = binding.get("build_inputs")
    if not isinstance(inputs, dict):
        raise GuardError("%s has no build_inputs object" % path)
    return inputs


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)
    decide_parser = sub.add_parser("decide", help="print unchanged=true|false for one push")
    decide_parser.add_argument("--root", default=".")
    decide_parser.add_argument("--head", default="HEAD")
    decide_parser.add_argument("--before", default="")
    decide_parser.add_argument("--binding", default=DEFAULT_BINDING)
    decide_parser.add_argument("--binding-script", default=None,
                               help="override scripts/ci/android-libbox-binding.py (self-tests)")
    args = parser.parse_args(argv)

    try:
        head = head_sha(args.root, args.head)
        recorded = load_recorded(args.root, args.binding)
        unchanged, reason = decide(args.root, head, args.before, recorded,
                                   load_binding_module(args.root, args.binding_script))
        head_digest = digest(args.root, head, load_binding_module(args.root, args.binding_script))
    except GuardError as exc:
        print("FAIL: %s" % exc, file=sys.stderr)
        return 2

    print("unchanged=%s" % ("true" if unchanged else "false"))
    print("reason=%s" % reason)
    print("head=%s" % head_digest)
    print("before=%s" % (args.before if SHA_RE.fullmatch(args.before or "") else "unavailable"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
