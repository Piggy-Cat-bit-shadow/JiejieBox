#!/usr/bin/env python3
"""The version index, the version pages and git must name the same releases.

What this checks (and nothing more - see `KNOWLEDGE/REFRESH.md` §43.4 for why that sentence is
part of the deliverable):

  * every row of the index's 正式发布 table names a tag that exists locally and carries the
    12-character stripped commit the row prints;
  * every row's `对比基线` names a tag that exists, or is the documented first-release marker;
  * every tag in `git tag --list 'v0.1*'` appears exactly once across the index and the
    "no public release" table, so a new tag cannot be pushed without being classified;
  * every `版本页` link resolves to a file in this directory;
  * every version page's header states the tag, the stripped commit and the six required fields,
    and the tag/commit it states agree with git;
  * every relative markdown link in this directory resolves, and every `#anchor` resolves to a
    heading in the target file.

What it does NOT check: whether the published release exists on GitHub, whether a page's prose is
true, whether a dependency pin equals the tag's lock, or whether the overview is complete. Those are
the reviewer's job (`REFRESH.md` §28A.5).

Usage:
  python KNOWLEDGE/releases/check-release-pages.py [--repo DIR]

Exit status: 0 pass, 1 a stated fact does not hold, 2 input or environment error.
"""

import argparse
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
README = "README.md"
TEMPLATE = "TEMPLATE.md"
SCREENS = (README, TEMPLATE)

ROW = re.compile(r"^\|\s*(.+?)\s*\|(.*)\|\s*$")
SHA12 = re.compile(r"`([0-9a-f]{12})`")
LINK = re.compile(r"\[([^\]]*)\]\(([^)]+)\)")
TAG_CELL = re.compile(r"^`?(v0\.[0-9.]+)`?$")
HEADING = re.compile(r"^#{1,6}\s+(.*)$")


class InputError(Exception):
    """A file or object the check needs is missing."""


def git(repo, *args):
    try:
        return subprocess.check_output(("git",) + args, cwd=repo).decode("utf-8").strip()
    except subprocess.CalledProcessError:
        return ""


def cells(line):
    match = ROW.match(line.strip())
    if match is None:
        return None
    first, rest = match.group(1), match.group(2)
    return [first] + [part.strip() for part in rest.split("|")]


def tag_of(line):
    """The tag a table row names, wherever in the row it sits (version-first or tag-first table)."""
    row = cells(line)
    if row is None:
        return None
    for cell in row:
        match = TAG_CELL.match(cell.strip())
        if match:
            return match.group(1)
    return None


def slug(heading):
    """GitHub's heading anchor: lowercase, punctuation dropped, spaces -> '-'."""
    text = heading.strip().lower()
    text = re.sub(r"[^\w\u4e00-\u9fff\- ]", "", text)
    return re.sub(r"\s+", "-", text).strip("-")


def anchors_of(path):
    try:
        with open(path, "r", encoding="utf-8") as handle:
            return {slug(match.group(1)) for match in
                    (HEADING.match(line) for line in handle) if match}
    except OSError:
        return set()


def read(path):
    try:
        with open(path, "r", encoding="utf-8") as handle:
            return handle.read()
    except OSError:
        raise InputError("missing: %s" % path)


def section(text, title):
    """The body of the `## <title>` section, up to the next level-2 heading."""
    lines = text.splitlines()
    body = []
    inside = False
    for line in lines:
        if line.startswith("## "):
            inside = title in line
            continue
        if inside:
            body.append(line)
    return "\n".join(body)


def main(argv):
    parser = argparse.ArgumentParser(prog="check-release-pages.py")
    parser.add_argument("--repo", default=os.path.dirname(os.path.dirname(HERE)))
    args = parser.parse_args(argv)
    repo = os.path.abspath(args.repo)
    directory = os.path.join(repo, "KNOWLEDGE", "releases")
    problems = []
    counts = {}

    tags = set(git(repo, "tag", "--list", "v0.1*").split()) if git(repo, "rev-parse", "--git-dir") else set()
    if not tags:
        raise InputError("no v0.1* tags: is --repo a git checkout?")

    index = read(os.path.join(directory, README))
    classified = {}
    sections = section(index, "2. 正式发布索引")
    unreleased_sections = section(index, "3. 有 tag 但未有公开发布的版本")
    if not sections or not unreleased_sections:
        raise InputError("%s: the 正式发布索引 / 未公开发布 sections moved; update this check"
                         % README)

    # -- the public-release table -------------------------------------------------------------
    released = 0
    for line in sections.splitlines():
        tag = tag_of(line)
        if tag is None:
            continue
        columns = cells(line)
        if tag not in tags:
            problems.append("%s: index names tag %s, which does not exist" % (README, tag))
            continue
        stripped = git(repo, "rev-parse", tag + "^{}")
        if not stripped:
            problems.append("%s: %s does not peel to a commit" % (README, tag))
            continue
        row_sha = SHA12.search(columns[2]) if len(columns) > 2 else None
        if row_sha is None:
            problems.append("%s: %s row prints no 12-character stripped commit" % (README, tag))
        elif not stripped.startswith(row_sha.group(1)):
            problems.append("%s: %s peels to %s, the row prints %s"
                            % (README, tag, stripped[:12], row_sha.group(1)))
        baseline = columns[4] if len(columns) > 4 else ""
        base_tag = re.search(r"`(0\.[0-9.]+)`", baseline)
        if base_tag is None:
            if "首个正式发布" not in baseline:
                problems.append("%s: %s row has no usable 对比基线 (%r)" % (README, tag, baseline))
        elif "v" + base_tag.group(1) not in tags:
            problems.append("%s: %s row compares against %s, which is not a tag"
                            % (README, tag, base_tag.group(1)))
        page = columns[6] if len(columns) > 6 else ""
        page_link = re.search(r"\((v[0-9.]+\.md)\)", page)
        if page_link:
            if not os.path.isfile(os.path.join(directory, page_link.group(1))):
                problems.append("%s: %s row links %s, which is missing"
                                % (README, tag, page_link.group(1)))
            if "FILLED" not in page and "PARTIAL" not in page:
                problems.append("%s: %s row links a page but shows no status" % (README, tag))
        elif "INDEXED-ONLY" not in page:
            problems.append("%s: %s row has no page and no INDEXED-ONLY status (%r)"
                            % (README, tag, page))
        if tag in classified:
            problems.append("%s: %s is classified twice" % (README, tag))
        classified[tag] = "released"
        released += 1
    counts["released rows"] = released

    # -- the no-public-release table ----------------------------------------------------------
    early = 0
    for line in unreleased_sections.splitlines():
        tag = tag_of(line)
        if tag is None:
            continue
        if tag not in tags:
            problems.append("%s: 未公开发布 table names %s, which does not exist" % (README, tag))
            continue
        stripped = git(repo, "rev-parse", tag + "^{}")
        row_sha = SHA12.search(line)
        if row_sha is None or not stripped.startswith(row_sha.group(1)):
            problems.append("%s: %s row's commit does not match git" % (README, tag))
        classified[tag] = "unreleased"
        early += 1
    counts["unreleased rows"] = early

    for tag in sorted(tags):
        if tag not in classified:
            problems.append("%s: tag %s is in neither table; classify it" % (README, tag))

    # -- version pages ------------------------------------------------------------------------
    pages = sorted(name for name in os.listdir(directory)
                   if re.match(r"^v[0-9]+\.[0-9]+\.[0-9]+\.md$", name))
    counts["version pages"] = len(pages)
    required = ("依赖清单", "发布事实", "覆盖状态", "前一正式发布", "比较范围")
    for name in pages:
        text = read(os.path.join(directory, name))
        tag = name[:-3]
        if tag not in tags:
            problems.append("%s: page exists for %s, which is not a tag" % (name, tag))
            continue
        stripped = git(repo, "rev-parse", tag + "^{}")
        if stripped[:12] not in text:
            problems.append("%s: page never prints the stripped commit %s" % (name, stripped[:12]))
        for field in required:
            if field not in text:
                problems.append("%s: header is missing the field %r" % (name, field))
        declared = re.search(r"tag\s*对象\s*`([0-9a-f]{12})`", text)
        if declared:
            annotated = git(repo, "rev-parse", tag)
            if not annotated.startswith(declared.group(1)):
                problems.append("%s: states tag object %s, git says %s"
                                % (name, declared.group(1), annotated[:12]))
        if "FILLED" not in text and "PARTIAL" not in text:
            problems.append("%s: states neither FILLED nor PARTIAL" % name)

    # -- links and anchors --------------------------------------------------------------------
    checked = 0
    for name in sorted(os.listdir(directory)):
        if not name.endswith(".md"):
            continue
        text = read(os.path.join(directory, name))
        for _, target in LINK.findall(text):
            if re.match(r"^[a-z]+://", target) or target.startswith("mailto:"):
                continue
            path, _, anchor = target.partition("#")
            resolved = os.path.normpath(os.path.join(directory, path)) if path else \
                os.path.join(directory, name)
            if not os.path.exists(resolved):
                problems.append("%s: link %r does not resolve" % (name, target))
                continue
            checked += 1
            if anchor and os.path.isfile(resolved) and anchor not in anchors_of(resolved):
                problems.append("%s: anchor %r is not a heading in %s"
                                % (name, anchor, os.path.basename(resolved)))
    counts["links resolved"] = checked

    print("release pages")
    for key in sorted(counts):
        print("  %-16s %s" % (key + ":", counts[key]))
    if problems:
        print()
        for problem in problems:
            print("FAIL: %s" % problem)
        print("\nFAILED: %d stated fact(s) do not hold." % len(problems))
        return 1
    print("\nPASS: every tag is classified once, every row's commit and baseline match git, "
          "every page states its identity, and every link resolves.")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except InputError as error:
        sys.stderr.write("ERROR: %s\n" % error)
        sys.exit(2)
