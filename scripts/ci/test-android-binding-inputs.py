#!/usr/bin/env python3
"""The build-input fingerprint must cover both workflows that compose an ABI's build.

R6's second hardening note: the selector covered `.github/workflows/android-core-arm64.yml` only, so a
change to `.github/workflows/android-core-x86_64.yml` left the x86_64 AAR's fingerprint unchanged. The
note also said this was harmless in that batch because the file had not moved - which is exactly the
shape of a hole: nothing fails until the day the file does move.

The case below fails against the old selector and passes against the current one. It builds a real
repository rather than mocking the selection, because the defect was in `is_build_input` and
`input_digest` reading a real `git ls-tree`; a fixture that stubbed either would not have caught it.

Usage:
    python scripts/ci/test-android-binding-inputs.py
"""
import hashlib
import importlib.util
import os
import subprocess
import sys
import tempfile


def load_binding_module(root):
    path = os.path.join(root, "scripts", "ci", "android-libbox-binding.py")
    spec = importlib.util.spec_from_file_location("android_libbox_binding", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git(root, *args):
    result = subprocess.run(("git", "-C", root) + args, capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    if result.returncode != 0:
        raise AssertionError("git %s: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


def commit_all(root, message):
    git(root, "add", "-A")
    subprocess.run(("git", "-C", root, "-c", "user.name=test", "-c", "user.email=test@example.com",
                    "commit", "-q", "-m", message), check=True, capture_output=True)


def main():
    root = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    binding = load_binding_module(root)

    failures = []

    def check(label, condition, detail=""):
        if condition:
            print("PASS %s" % label)
        else:
            print("FAIL %s %s" % (label, detail))
            failures.append(label)

    # Both compositions are inputs; another workflow is not.
    check("the arm64 workflow is an input", binding.is_build_input(binding.WORKFLOW_PATH))
    check("the x86_64 workflow is an input", binding.is_build_input(binding.ADDITIONAL_WORKFLOW_PATH))
    check("an unrelated workflow is not an input",
          not binding.is_build_input(".github/workflows/verify.yml"))

    with tempfile.TemporaryDirectory() as work:
        git(work, "init", "-q")
        write(os.path.join(work, "go.mod"), "module example\n\ngo 1.27\n")
        write(os.path.join(work, "go.sum"), "")
        write(os.path.join(work, "release", "JIEJIE_VERSION"), "0.0.1\n")
        arm64 = os.path.join(work, binding.WORKFLOW_PATH)
        x86 = os.path.join(work, binding.ADDITIONAL_WORKFLOW_PATH)
        write(arm64, "name: arm64\non: push\njobs: {}\n")
        write(x86, "name: x86_64\non: push\njobs: {}\n")
        commit_all(work, "two compositions")

        base, _ = binding.input_digest(work, "HEAD")
        check("the fixture's digest resolves", bool(base), base)

        # The case the note is about: the x86_64 composition moves, nothing else does.
        write(x86, "name: x86_64\non: push\nenv:\n  ABI: x86_64\njobs: {}\n")
        commit_all(work, "x86_64 composition moves")
        moved, _ = binding.input_digest(work, "HEAD")
        check("a change to the x86_64 workflow changes the digest", moved != base,
              "digest unchanged: %s" % base)

        # The arm64 composition was already covered; keep the control so a future selector change that
        # drops it is caught by the same file.
        previous = moved
        write(arm64, "name: arm64\non: push\nenv:\n  ABI: arm64\njobs: {}\n")
        commit_all(work, "arm64 composition moves")
        moved_arm, _ = binding.input_digest(work, "HEAD")
        check("a change to the arm64 workflow changes the digest", moved_arm != previous,
              "digest unchanged: %s" % previous)

        # A control that must NOT move: a workflow that composes neither build.
        previous = moved_arm
        write(os.path.join(work, ".github", "workflows", "verify.yml"), "name: verify\non: push\njobs: {}\n")
        commit_all(work, "an unrelated workflow moves")
        unrelated, _ = binding.input_digest(work, "HEAD")
        check("an unrelated workflow does not change the digest", unrelated == previous,
              "digest moved to %s" % unrelated)

    print()
    if failures:
        print("REFUSED: %d case(s) failed" % len(failures))
        return 1
    print("PASS: the fingerprint covers both compositions and nothing else")
    return 0


if __name__ == "__main__":
    sys.exit(main())
