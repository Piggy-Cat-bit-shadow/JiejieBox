#!/usr/bin/env python3
"""Syntax-check every shell block a workflow will run, before the runner does.

R23 found a step that never ran: an apostrophe inside a `: "${VAR:?message}"` guard made the whole block
unparseable and the step exited 2 before its first command. Nothing in this repository could see that - the
YAML was valid, the intent was clear, and only bash disagreed. `bash -n` on the block itself finds it.

It is deliberately only that. A step's environment comes from templates, `$GITHUB_ENV` writes and
step-local assignments, so a static reader that models only `env:` reports every one of those as an unbound
variable. The other shape R23 found - a variable one step sets and another step reads - is covered by the
rehearsals, which replay each step in its own shell.
"""

import argparse
import glob
import os
import re
import shutil
import subprocess
import sys
import tempfile

BLOCK = re.compile(r"^(?P<indent>\s*)run:\s*\|\s*$", re.MULTILINE)
# A step that declares `shell: pwsh` is not bash and must not be judged as bash.
SHELL = re.compile(r"^\s*shell:\s*(?P<name>\S+)\s*$", re.MULTILINE)


def blocks(path):
    """Every `run: |` block in the file, with its starting line."""
    lines = open(path, encoding="utf-8").read().split("\n")
    out = []
    index = 0
    while index < len(lines):
        match = BLOCK.match(lines[index])
        if not match:
            index += 1
            continue
        indent = len(match.group("indent"))
        body = []
        cursor = index + 1
        while cursor < len(lines):
            line = lines[cursor]
            if line.strip() and (len(line) - len(line.lstrip())) <= indent:
                break
            body.append(line[indent + 2:] if line.strip() else "")
            cursor += 1
        # which shell: the nearest `shell:` above this run, inside the same step
        shell = "bash"
        scan = index - 1
        while scan >= 0:
            line = lines[scan]
            if re.match(r"^\s*-\s+name:", line):
                break
            found = SHELL.match(line)
            if found:
                shell = found.group("name")
                break
            scan -= 1
        out.append({"line": index + 1, "body": "\n".join(body) + "\n", "shell": shell})
        index = cursor
    return out


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--workflows", default=".github/workflows")
    parser.add_argument("--only", help="check one file")
    args = parser.parse_args()

    paths = [args.only] if args.only else sorted(glob.glob(os.path.join(args.workflows, "*.yml")))
    failures = []
    checked = 0
    skipped = 0
    tmp = tempfile.mkdtemp(prefix="workflow-shell-")
    try:
        for path in paths:
            for block in blocks(path):
                checked += 1
                if "pwsh" in block["shell"] or "powershell" in block["shell"]:
                    skipped += 1
                    continue
                with open(os.path.join(tmp, "block.sh"), "w", encoding="utf-8", newline="\n") as handle:
                    handle.write(block["body"])
                result = subprocess.run(("bash", "-n", "block.sh"), capture_output=True, text=True,
                                        cwd=tmp)
                if result.returncode != 0:
                    failures.append((path, block["line"], result.stderr.strip().splitlines()[-1]))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    if failures:
        print("FAIL: %d of %d shell blocks would not start" % (len(failures), checked + skipped))
        for path, line, message in failures:
            print("  %s:%d: %s" % (path, line, message))
        return 1
    print("PASS: %d shell blocks across %d workflows: %d verified by bash, %d skipped as PowerShell"
          % (checked + skipped, len(paths), checked, skipped))
    return 0


if __name__ == "__main__":
    sys.exit(main())
