#!/usr/bin/env python3
"""Extract one version's reviewed release body for the GitHub Release.

The CHANGELOG section is the single source of the Release body for every new candidate. The same
section is used by a tagged recovery when the tag tree contains it. A small number of historical
tags were cut before their own version section was written to CHANGELOG; for those ONLY, an
approved tagged recovery may use the controlled historical note in scripts/ci/historical-release-notes,
after checking the tag name, its peeled commit SHA and the body SHA256 recorded in the manifest.
A new candidate can never fall back to historical notes.

Usage:
    release-notes.py --changelog CHANGELOG.md --version 0.1.68 [--out FILE]
    release-notes.py --changelog CHANGELOG.md --version 0.1.68 --check FILE
    release-notes.py --changelog CHANGELOG.md --version 0.1.67 --recovery \
        --history-dir scripts/ci/historical-release-notes \
        --tag v0.1.67 --tag-sha <40-hex peeled commit> [--out FILE]

Exit: 0 = one reviewed, non-blank body was resolved (written to --out/stdout, and --check
matches it); 1 = missing, duplicate, blank, mismatched or unbound notes.
"""
import argparse
import hashlib
import json
import pathlib
import re
import sys

VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
FILE_RE = re.compile(r"^[A-Za-z0-9._+-]+$")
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


def historical_body(history_dir, tag, tag_sha, version):
    """Resolve an approved historical tag's reviewed body, bound by tag, commit and SHA256."""
    if tag != "v" + version:
        fail("--tag %r does not name version %s" % (tag, version))
    if not SHA_RE.match(tag_sha):
        fail("--tag-sha %r is not a full lowercase commit id" % tag_sha)
    manifest_path = pathlib.Path(history_dir) / "manifest.json"
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8-sig"))
    except (OSError, ValueError) as error:
        fail("cannot read the historical notes manifest %s: %s" % (manifest_path, error))
    if manifest.get("schema") != 1 or not isinstance(manifest.get("notes"), dict):
        fail("%s is not a schema 1 historical notes manifest" % manifest_path)
    entry = manifest["notes"].get(tag)
    if entry is None:
        fail("no reviewed historical notes entry for tag %s in %s; this tag's own CHANGELOG has no "
             "v%s section, so its body is not approved" % (tag, manifest_path, version))
    if not isinstance(entry, dict):
        fail("the historical notes entry for %s is not an object" % tag)
    if entry.get("version") != version or entry.get("tag") != tag:
        fail("the historical notes entry for %s names version %r tag %r"
             % (tag, entry.get("version"), entry.get("tag")))
    if entry.get("tag_sha") != tag_sha:
        fail("the historical notes for %s bind peeled commit %s, not the candidate %s"
             % (tag, entry.get("tag_sha"), tag_sha))
    name = entry.get("file")
    if not isinstance(name, str) or not FILE_RE.match(name):
        fail("the historical notes entry for %s names an unsafe or missing file %r" % (tag, name))
    digest = entry.get("body_sha256")
    if not isinstance(digest, str) or not SHA256_RE.match(digest):
        fail("the historical notes entry for %s has no sha256 body binding" % tag)
    try:
        raw = (pathlib.Path(history_dir) / name).read_text(encoding="utf-8-sig")
    except OSError as error:
        fail("cannot read the historical notes file for %s: %s" % (tag, error))
    text = normalize(raw) + "\n"
    if not text.strip():
        fail("the historical notes file for %s is empty or whitespace-only" % tag)
    actual = hashlib.sha256(text.encode("utf-8")).hexdigest()
    if actual != digest:
        fail("the historical notes file for %s has sha256 %s, but the manifest binds %s"
             % (tag, actual, digest))
    print("release notes: using reviewed historical notes for %s (%s)" % (tag, name), file=sys.stderr)
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--changelog", default="CHANGELOG.md")
    parser.add_argument("--version", required=True)
    parser.add_argument("--out")
    parser.add_argument("--check")
    parser.add_argument("--recovery", action="store_true",
                        help="tagged recovery: after an absent CHANGELOG section, accept a manifest-bound historical note")
    parser.add_argument("--history-dir")
    parser.add_argument("--tag")
    parser.add_argument("--tag-sha")
    args = parser.parse_args()

    version = args.version
    if not VERSION_RE.match(version):
        fail("version %r is not x.y.z" % version)

    history_args = bool(args.history_dir or args.tag or args.tag_sha)
    if history_args and not args.recovery:
        fail("historical release notes are only accepted with --recovery for an approved tagged recovery; "
             "a new candidate must use its own reviewed CHANGELOG section")

    try:
        text = pathlib.Path(args.changelog).read_text(encoding="utf-8-sig")
    except OSError as error:
        fail("cannot read %s: %s" % (args.changelog, error))

    matches = [entry for entry in sections(text) if entry[0] == version]
    if len(matches) > 1:
        fail("%s has %d sections for v%s; exactly one reviewed section is required"
             % (args.changelog, len(matches), version))

    source = args.changelog
    if matches:
        lines = matches[0][2]
        while lines and not lines[-1].strip():
            lines.pop()
        body = "\n".join(lines)
        if not body.strip():
            fail("the v%s section in %s has no body; refusing to publish an empty or whitespace-only release body"
                 % (version, args.changelog))
        body = normalize(body) + "\n"
    elif not args.recovery:
        fail("%s has no '## [v%s](...)' section; a release needs reviewed non-empty notes for this version"
             % (args.changelog, version))
    else:
        if not (args.history_dir and args.tag and args.tag_sha):
            fail("%s has no '## [v%s](...)' section and no historical notes binding was supplied "
                 "(--history-dir/--tag/--tag-sha are all required for a recovery)"
                 % (args.changelog, version))
        body = historical_body(args.history_dir, args.tag, args.tag_sha, version)
        source = "historical notes manifest for %s" % args.tag

    if args.check:
        try:
            supplied = pathlib.Path(args.check).read_text(encoding="utf-8-sig")
        except OSError as error:
            fail("cannot read %s: %s" % (args.check, error))
        if normalize(supplied) != normalize(body):
            fail("%s does not match the reviewed v%s notes (%s)" % (args.check, version, source))

    if args.out:
        pathlib.Path(args.out).write_text(body, encoding="utf-8")
    else:
        sys.stdout.write(body)


if __name__ == "__main__":
    main()
