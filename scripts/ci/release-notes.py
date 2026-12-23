#!/usr/bin/env python3
"""Extract one version's reviewed release body from the candidate CHANGELOG.

The CHANGELOG section is the single source of the GitHub Release body, for the normal
candidate release and for a tagged recovery.  There is no second notes file that could
drift: the publisher runs this script on the candidate/tag tree before any tag or draft
write, and reads the same extracted text back after creating the draft and after promoting
it to public.

Usage:
    release-notes.py --changelog CHANGELOG.md --version 0.1.68 [--out FILE]
    release-notes.py --changelog CHANGELOG.md --version 0.1.68 --check FILE

Exit: 0 = the version has one non-blank section (written to --out/stdout, and --check
matches it); 1 = missing, duplicate, blank or mismatched notes.
"""
import argparse
import pathlib
import re
import sys

VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
H2 = re.compile(r"^##\s+(.*)$")
LINKED = re.compile(r"^\[v([^\]]+)\]\(")
PLAIN = re.compile(r"^v([0-9][0-9A-Za-z._+-]*)(?:\s|$)")


def section_version(heading):
    """The version a level-2 heading names, or None for a non-version heading."""
    body = H2.match(heading).group(1).strip()
    match = LINKED.match(body) or PLAIN.match(body)
    return match.group(1) if match else None


def sections(text):
    """Yield (version, heading_line_index, body_lines) for every version h2 section."""
    lines = text.splitlines()
    found = []
    fenced = False
    current = None
    for index, line in enumerate(lines):
        if line.lstrip().startswith(("```", "~~~")):
            fenced = not fenced
        if not fenced:
            heading = H2.match(line)
            if heading:
                if current is not None:
                    found.append(current)
                    current = None
                version = section_version(line)
                if version is not None:
                    current = (version, index, [])
                continue
        if current is not None:
            current[2].append(line)
    if current is not None:
        found.append(current)
    return found


def normalize(text):
    return text.replace("\r\n", "\n").replace("\r", "\n").strip()


def fail(message):
    print("release notes: FAIL: " + message, file=sys.stderr)
    raise SystemExit(1)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--changelog", default="CHANGELOG.md")
    parser.add_argument("--version", required=True)
    parser.add_argument("--out")
    parser.add_argument("--check")
    args = parser.parse_args()

    version = args.version
    if not VERSION_RE.match(version):
        fail("version %r is not x.y.z" % version)
    try:
        text = pathlib.Path(args.changelog).read_text(encoding="utf-8-sig")
    except OSError as error:
        fail("cannot read %s: %s" % (args.changelog, error))

    matches = [entry for entry in sections(text) if entry[0] == version]
    if not matches:
        fail("%s has no '## [v%s](...)' section; a release needs reviewed non-empty notes for this version"
             % (args.changelog, version))
    if len(matches) > 1:
        fail("%s has %d sections for v%s; exactly one reviewed section is required"
             % (args.changelog, len(matches), version))

    lines = matches[0][2]
    while lines and not lines[-1].strip():
        lines.pop()
    body = "\n".join(lines)
    if not body.strip():
        fail("the v%s section in %s has no body; refusing to publish an empty or whitespace-only release body"
             % (version, args.changelog))
    body = normalize(body) + "\n"

    if args.check:
        try:
            supplied = pathlib.Path(args.check).read_text(encoding="utf-8-sig")
        except OSError as error:
            fail("cannot read %s: %s" % (args.check, error))
        if normalize(supplied) != normalize(body):
            fail("%s does not match the v%s section of %s" % (args.check, version, args.changelog))

    if args.out:
        pathlib.Path(args.out).write_text(body, encoding="utf-8")
    else:
        sys.stdout.write(body)


if __name__ == "__main__":
    main()
