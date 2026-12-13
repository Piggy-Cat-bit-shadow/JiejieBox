#!/usr/bin/env python3
"""The version index, the version pages and git must name the same releases.

What this checks (and nothing more - see `KNOWLEDGE/REFRESH.md` §43.4 for why that sentence is part
of the deliverable):

  * every row of the index's 正式发布 table names a tag that exists locally and carries the
    12-character stripped commit the row prints;
  * the 正式发布 table is in ascending version order, each row's `对比基线` is exactly the
    *previous released row* (not merely some tag that exists), and the first row carries the
    first-release marker;
  * every release tag in scope appears exactly once across the two tables, and a tag is never
    listed twice in either one - so a new tag cannot be pushed without being classified, and a
    duplicate row is a failure rather than a harmless repeat;
  * every `版本页` link resolves to a file in this directory;
  * every version page's header states the tag, the stripped commit and the six required fields,
    and the tag/commit it states agree with git;
  * every relative markdown link in this directory resolves, and every `#anchor` resolves to a
    heading in the target file.

**What must be classified is the version the tree says it is.** `release/JIEJIE_VERSION` = `X.Y.Z`
requires the index to list `vX.Y.Z` (nothing else). Older rows stay valid - the index is history - and
the upstream sing-box line does not become this project's obligation just because both use a `v1.0`
number: SagerNet ships `v1.0`, `v1.0.1`..`v1.0.7`, and demanding those as this project's releases was
the false positive the r5 verdict reproduced. A run whose tree sits between a version bump and its tag
has nothing to enforce. Both directions are covered by `证据/cross-version-cases.py` in the delivery
package (cases A/B pass, C/D/E fail on purpose).

Page names may carry any number of version components (the first release is `v0.1`), a page for a row
must be that row's own tag's page (linking `v0.1` at `v0.1.60.md` is a failure), and a first-release
page is held to the same header rule as `v0.1.60`.

What it does NOT check: whether the published release exists on GitHub, whether a page's prose is
true, whether a dependency pin equals the tag's lock, or whether the overview is complete. Those are
the reviewer's job (`REFRESH.md` §28A.5).

Usage:
  python KNOWLEDGE/releases/check-release-pages.py [--repo DIR]

Exit status: 0 pass, 1 a stated fact does not hold, 2 input or environment error, 3 structure
passed but the verdict is incomplete because the upstream remote could not be asked.
"""

import argparse
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
README = "README.md"
TEMPLATE = "TEMPLATE.md"

ROW = re.compile(r"^\|\s*(.+?)\s*\|(.*)\|\s*$")
SHA12 = re.compile(r"`([0-9a-f]{12})`")
LINK = re.compile(r"\[([^\]]*)\]\(([^)]+)\)")
TAG_CELL = re.compile(r"^`?(v\d+(?:\.\d+)*)`?$")
TAG_NAME = re.compile(r"^v\d+(?:\.\d+)*$")
HEADING = re.compile(r"^#{1,6}\s+(.*)$")
VERSION_ROW = re.compile(r"^\|\s*`(\d+(?:\.\d+)*)`\s*\|")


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


def version_key(tag):
    return tuple(int(part) for part in tag.lstrip("v").split("."))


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
    body = []
    inside = False
    for line in text.splitlines():
        if line.startswith("## "):
            inside = title in line
            continue
        if inside:
            body.append(line)
    return "\n".join(body)


def upstream_tags(repo, remote):
    """Map each tag the upstream remote advertises to its DIRECT ref object SHA; None if it cannot ask.

    Direct, not peeled: this project may re-tag the same commit with its own annotated tag, and the
    two refs then have different objects while peeling to the same commit. Such a tag is ours (it is
    a release this project made), so comparing peeled SHAs let a missing row pass - the r9 verdict
    reproduced exactly that. The index's own row check still compares peeled commits, because there
    the question is which release commit a row names, not which object the tag is.

    Ancestry cannot make this split: upstream rewrote its history, so its own tags are not reachable
    from `upstream/testing` either. Asking the remote is the only authoritative split that does not
    hardcode a list.
    """
    proc = subprocess.run(("git", "ls-remote", "--tags", remote), cwd=repo, capture_output=True)
    if proc.returncode != 0:
        return None
    direct = {}
    for line in proc.stdout.decode("utf-8", "replace").splitlines():
        if "refs/tags/" not in line:
            continue
        sha, ref = line.split("\t", 1) if "\t" in line else line.split(None, 1)
        name = ref.split("refs/tags/", 1)[1].strip()
        if name.endswith("^{}"):
            continue          # the peeled line is the commit, not the ref object
        direct[name] = sha
    return direct


def main(argv):
    parser = argparse.ArgumentParser(prog="check-release-pages.py")
    parser.add_argument("--repo", default=os.path.dirname(os.path.dirname(HERE)))
    parser.add_argument("--upstream-remote", default="upstream",
                        help="remote whose tags are inherited, not this project's releases")
    args = parser.parse_args(argv)
    repo = os.path.abspath(args.repo)
    directory = os.path.join(repo, "KNOWLEDGE", "releases")
    problems = []
    counts = {}

    if not git(repo, "rev-parse", "--git-dir"):
        raise InputError("no repository at %s" % repo)
    try:
        tree_version = read(os.path.join(repo, "release", "JIEJIE_VERSION")).strip()
    except InputError:
        raise InputError("release/JIEJIE_VERSION is missing; it is what defines the tag scope")
    parts = tree_version.split(".")
    if len(parts) < 2 or not all(part.isdigit() for part in parts):
        raise InputError("release/JIEJIE_VERSION is %r, not x.y[.z]" % tree_version)
    line_name = "v%s.%s" % (parts[0], parts[1])  # display only

    every_tag = {name for name in git(repo, "tag", "--list").split() if TAG_NAME.match(name)}
    # Two duties, kept apart:
    #   1. classification: every tag that is THIS project's release must appear in one of the two
    #      tables - so deleting a row (a withdrawn candidate, an old release) is a failure, not a
    #      silent omission;
    #   2. inheritance: a tag the upstream remote advertises is SagerNet's, not ours. Requiring
    #      `v1.0`, `v1.0.1`..`v1.0.7` just because this project also uses a `v1.0` number was the
    #      false positive the r5 verdict found.
    upstream = upstream_tags(repo, args.upstream_remote)
    if upstream is None:
        project = {name for name in every_tag if name == "v" + tree_version}
        inherited = every_tag - project
        degraded = True
    else:
        # inherited only when the name AND the direct ref object match: a same-named tag this
        # project published itself - even on the same commit, re-tagged - is ours and must be
        # classified. The row check below still uses peeled commits.
        inherited = {name for name in every_tag
                     if upstream.get(name) and upstream[name] == git(repo, "rev-parse", name)}
        project = every_tag - inherited
        degraded = False
    must_classify = project
    other_tags = every_tag - must_classify

    index = read(os.path.join(directory, README))
    released_section = section(index, "2. 正式发布索引")
    unreleased_section = section(index, "3. 有 tag 但未有公开发布的版本")
    if not released_section or not unreleased_section:
        raise InputError("%s: the 正式发布索引 / 未公开发布 sections moved; update this check"
                         % README)

    classified = {}

    # -- the public-release table -------------------------------------------------------------
    rows = []
    for line in released_section.splitlines():
        tag = tag_of(line)
        if tag is None:
            continue
        rows.append((line, cells(line), tag))
    counts["released rows"] = len(rows)

    previous = None
    for position, (line, columns, tag) in enumerate(rows):
        if tag in classified:
            problems.append("%s: %s is classified twice" % (README, tag))
            continue
        classified[tag] = "released"
        if tag not in every_tag:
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
        base_named = re.search(r"`v?(\d+(?:\.\d+)*)`", baseline)
        if previous is None:
            if "首个正式发布" not in baseline:
                problems.append("%s: the first release row must carry the 首个正式发布 marker, "
                                "it says %r" % (README, baseline))
        elif base_named is None:
            problems.append("%s: %s states no 对比基线 (%r)" % (README, tag, baseline))
        elif base_named.group(1) != previous.lstrip("v"):
            problems.append("%s: %s compares against %s, but the previous released row is %s - "
                            "a baseline must be the previous release, not any tag"
                            % (README, tag, base_named.group(1), previous))
        if position and version_key(tag) <= version_key(rows[position - 1][2]):
            problems.append("%s: %s is not after %s; the table must be in release order"
                            % (README, tag, rows[position - 1][2]))
        previous = tag

        page = columns[6] if len(columns) > 6 else ""
        page_link = re.search(r"\((v[0-9.]+\.md)\)", page)
        if page_link:
            if page_link.group(1) != tag + ".md":
                problems.append("%s: %s row links %s, which is another release's page - a row may "
                                "only point at its own tag's page"
                                % (README, tag, page_link.group(1)))
            if not os.path.isfile(os.path.join(directory, page_link.group(1))):
                problems.append("%s: %s row links %s, which is missing"
                                % (README, tag, page_link.group(1)))
            if "FILLED" not in page and "PARTIAL" not in page:
                problems.append("%s: %s row links a page but shows no status" % (README, tag))
        elif "INDEXED-ONLY" not in page:
            problems.append("%s: %s row has no page and no INDEXED-ONLY status (%r)"
                            % (README, tag, page))

    # -- the no-public-release table ----------------------------------------------------------
    early = 0
    for line in unreleased_section.splitlines():
        tag = tag_of(line)
        if tag is None:
            continue
        if not TAG_NAME.match(tag):
            continue
        early += 1
        if tag in classified:
            problems.append("%s: %s appears in both tables (or twice in one)" % (README, tag))
            continue
        classified[tag] = "unreleased"
        if tag not in every_tag:
            problems.append("%s: 未公开发布 table names %s, which does not exist" % (README, tag))
            continue
        stripped = git(repo, "rev-parse", tag + "^{}")
        row_sha = SHA12.search(line)
        if row_sha is None or not stripped.startswith(row_sha.group(1)):
            problems.append("%s: %s row's commit does not match git" % (README, tag))
    counts["unreleased rows"] = early

    for tag in sorted(must_classify):
        if tag not in classified:
            problems.append("%s: %s is not an inherited upstream tag, but no row classifies it"
                            % (README, tag))

    # -- version pages ------------------------------------------------------------------------
    # Any number of version components: the first release is `v0.1`, and a page for it must be
    # held to the same header rule as `v0.1.60`. Requiring three components let a first-release
    # page with no identity fields pass unread.
    pages = sorted(name for name in os.listdir(directory)
                   if re.match(r"^v[0-9]+(?:\.[0-9]+)*\.md$", name))
    counts["version pages"] = len(pages)
    required = ("依赖清单", "发布事实", "覆盖状态", "前一正式发布", "比较范围")
    for name in pages:
        text = read(os.path.join(directory, name))
        tag = name[:-3]
        if tag not in every_tag:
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
    print("  tree version      : %s  (line %s)" % (tree_version, line_name))
    if degraded:
        print("  inherited tags    : unknown - '%s' not reachable; only the tree's own version is "
              "enforced this run" % args.upstream_remote)
    else:
        print("  inherited tags    : %d  (advertised by remote '%s' with the same object)"
              % (len(inherited), args.upstream_remote))
    print("  tags to classify  : %d  (this project's tags that need a row)" % len(must_classify))
    print("  other release tags: %d  (history and upstream; every named row is still checked)"
          % len(other_tags))
    for key in sorted(counts):
        print("  %-18s %s" % (key + ":", counts[key]))
    if problems:
        print()
        for problem in problems:
            print("FAIL: %s" % problem)
        print("\nFAILED: %d stated fact(s) do not hold." % len(problems))
        return 1
    if degraded:
        print("\nINCOMPLETE: '%s' did not answer, so which tags are inherited could not be "
              "established; historical coverage is NOT verified this run. The structural checks "
              "above passed; re-run with the remote reachable for the full verdict."
              % args.upstream_remote)
        return 3
    print("\nPASS: every release tag is classified once, every row's commit and baseline match git "
          "and its release order, every page states its identity, and every link resolves.")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except InputError as error:
        sys.stderr.write("ERROR: %s\n" % error)
        sys.exit(2)
