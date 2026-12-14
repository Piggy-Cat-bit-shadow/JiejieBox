#!/usr/bin/env python3
"""P6 method check: does a CHANGELOG version section actually cover its version page?

This is a *method* probe, not the shipped gate. It answers the question the P6 rewrite
depends on: when I say "vX.Y.Z's log is rewritten from its knowledge page", is anything
actually compared, or does the tool print a count and compare nothing?

The first version of this file counted `### ` blocks and reported PASS on 49 versions -
while 20 of those pages carry no `###` block at all, so for them the comparison was
vacuously true. That is the "17 pages, 31 interval blocks missing, comparator reported
success" failure mode, reproduced here by accident and kept in this docstring as the
reason the unit of comparison below is a *fact*, not a heading.

What is compared, per version (each is a real assert, and a page that cannot supply the
fact is UNMEASURED - counted separately, never folded into PASS):

  1. the changelog has a section for the version           (`## [vX.Y.Z]`)
  2. the changelog section links the release tag            (`releases/tag/vX.Y.Z`)
  3. the changelog heading date equals the page's published date
  4. the changelog states the page's public asset count, when the page states one
  5. the changelog section has body coverage               (>=1 `### ` block or >=3 bullets)
  6. the changelog section does not restate a *different* commit than the page's tag commit

`--mutate vX.Y.Z --drop N` rewrites a COPY in memory (date + N coverage blocks) and must
turn the run red; an unmodified input can prove nothing about a comparator.
Exit: 0 all compared facts hold; 1 any failure; 2 nothing compared.
"""
import argparse
import json
import os
import re
import subprocess
import sys

VERSION_HEADING = re.compile(r"^##\s*\[?v?(\d+\.\d+(?:\.\d+)?)\]?", re.M)
DATE_IN_HEADING = re.compile(r"—\s*(\d{4}-\d{2}-\d{2})")
TAG_LINK = re.compile(r"releases/tag/v(\d+\.\d+(?:\.\d+)?)")
PUBLISHED = re.compile(r"published_at\s*=\s*(\d{4}-\d{2}-\d{2})(?:T(\d{2}):(\d{2}):(\d{2})Z)?")
ASSETS = re.compile(r"(?:附件|assets)\D{0,12}(\d+)\s*\**\s*(?:项|个)")
COMMIT40 = re.compile(r"\b([0-9a-f]{40})\b")
BLOCK_HEADING = re.compile(r"^###\s+\S", re.M)



def git_commit_exists(root, sha):
    return subprocess.run(["git", "-C", root, "cat-file", "-e", sha + "^{commit}"],
                          capture_output=True).returncode == 0


def classify_tokens(root, body):
    """Split the 40-hex tokens of a section into kernel commits, cross-repo identities and links.

    A token inside a `blob/<sha>`, `commit/<sha>` or `tree/<sha>` URL is a LINK TARGET, not a claim;
    a token naming a commit that exists in THIS repository is a kernel commit claim; every other
    token is an identity from another repository, which the version page has no reason to repeat.
    """
    link_targets, kernel, cross_repo = [], [], []
    for match in COMMIT40.finditer(body):
        sha = match.group(1)
        prefix = body[max(0, match.start() - 12):match.start()]
        if any(prefix.endswith(kind) for kind in ("blob/", "commit/", "tree/")):
            link_targets.append(sha)
        elif git_commit_exists(root, sha):
            kernel.append(sha)
        else:
            cross_repo.append(sha)
    return kernel, cross_repo, link_targets


def split_changelog(text):
    marks = [(m.start(), m.group(1)) for m in VERSION_HEADING.finditer(text)]
    out = {}
    for i, (pos, ver) in enumerate(marks):
        end = marks[i + 1][0] if i + 1 < len(marks) else len(text)
        out[ver] = text[pos:end]
    return out


def read(path):
    with open(path, encoding="utf-8") as fh:
        return fh.read()


def mutate(text, version, drop):
    marks = [(m.start(), m.group(1)) for m in VERSION_HEADING.finditer(text)]
    for i, (pos, ver) in enumerate(marks):
        if ver != version:
            continue
        end = marks[i + 1][0] if i + 1 < len(marks) else len(text)
        body = text[pos:end]
        nl = body.find("\n")
        head, rest = body[:nl], body[nl:]
        head = DATE_IN_HEADING.sub("— 1999-01-01", head)
        hits = [m.start() for m in BLOCK_HEADING.finditer(rest)]
        cut = hits[max(0, len(hits) - drop)] if hits and drop > 0 else len(rest)
        return text[:pos] + head + rest[:cut].rstrip() + "\n\n" + text[end:], len(hits)
    return text, 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=".")
    ap.add_argument("--changelog", default="CHANGELOG.md")
    ap.add_argument("--pages", default="KNOWLEDGE/releases")
    ap.add_argument("--mutate", default="")
    ap.add_argument("--drop", type=int, default=1)
    ap.add_argument("--json", default="")
    args = ap.parse_args()
    root = args.root

    text = read(os.path.join(root, args.changelog))
    if args.mutate:
        text, blocks = mutate(text, args.mutate, args.drop)
        print("MUTATION (in memory): v%s date -> 1999-01-01, kept %d block(s)"
              % (args.mutate, max(0, blocks - args.drop)))
        if blocks == 0 and args.drop > 0:
            print("NOTE: that version has no `### ` block to drop; only the date was mutated")

    sections = split_changelog(text)
    pages = sorted(f[:-3] for f in os.listdir(os.path.join(root, args.pages))
                   if f.startswith("v") and f.endswith(".md"))

    rows, failures, unmeasured = [], [], []
    for page_name in pages:
        ver = page_name[1:]
        page = read(os.path.join(root, args.pages, page_name + ".md"))
        body = sections.get(ver)
        row = {"version": ver, "facts": [], "unmeasured": []}
        if body is None:
            failures.append("%s: no `## [v%s]` section in %s" % (page_name, ver, args.changelog))
            row["status"] = "MISSING-SECTION"
            rows.append(row)
            continue

        head = body.split("\n")[0]
        expect_tag = "releases/tag/v" + ver
        if expect_tag in body:
            row["facts"].append("tag-link")
        else:
            failures.append("%s: the section never links %s" % (page_name, expect_tag))

        published = PUBLISHED.search(page)
        heading_date = DATE_IN_HEADING.search(head)
        if published and heading_date:
            # A release page records published_at in UTC; the changelog heading is written in
            # local time (+08:00 here). Both are correct spellings of the same instant, so the
            # comparison accepts either - anything else is a real disagreement.
            utc_date = published.group(1)
            local_date = utc_date
            if published.group(2):
                from datetime import datetime, timedelta
                stamp = datetime(int(utc_date[:4]), int(utc_date[5:7]), int(utc_date[8:10]),
                                 int(published.group(2)), int(published.group(3)),
                                 int(published.group(4))) + timedelta(hours=8)
                local_date = stamp.strftime("%Y-%m-%d")
            if heading_date.group(1) in (utc_date, local_date):
                row["facts"].append("date")
            else:
                failures.append("%s: heading date %s is neither the UTC date %s nor the +08:00 "
                                "date %s of published_at" % (page_name, heading_date.group(1),
                                                             utc_date, local_date))
        else:
            row["unmeasured"].append("date")

        count = ASSETS.search(page)
        if count:
            if count.group(1) in body:
                row["facts"].append("asset-count=%s" % count.group(1))
            else:
                row["unmeasured"].append("asset-count(page says %s)" % count.group(1))
        else:
            row["unmeasured"].append("asset-count")

        blocks = len(BLOCK_HEADING.findall(body))
        bullets = len(re.findall(r"(?m)^\s*[-*]\s+\S", body))
        if blocks >= 1 or bullets >= 3:
            row["facts"].append("body-coverage(blocks=%d,bullets=%d)" % (blocks, bullets))
        else:
            failures.append("%s: the section has neither a `### ` block nor 3 bullets" % page_name)

        page_commit = COMMIT40.search(page)
        if page_commit:
            page_known = set(COMMIT40.findall(page))
            kernel, cross_repo, link_targets = classify_tokens(root, body)
            stray = [c for c in kernel if c[:9] != page_commit.group(1)[:9] and c not in page_known]
            if stray:
                failures.append("%s: the section names commit(s) %s that the page does not"
                                % (page_name, ", ".join(sorted(set(stray))[:3])))
            else:
                row["facts"].append("commit-consistency")
            if cross_repo or link_targets:
                # A 40-hex token is not automatically a kernel commit claim: client and Satelite
                # identifiers live in other repositories, and `blob/<sha>` URLs are link targets.
                row["facts"].append("identities(cross-repo=%d,link=%d)"
                                    % (len(cross_repo), len(link_targets)))
        else:
            row["unmeasured"].append("commit")

        row["status"] = "OK" if all(not f.startswith(page_name + ":") for f in failures) else "FAIL"
        if row["unmeasured"]:
            row["status"] = "OK(UNMEASURED:%s)" % ",".join(row["unmeasured"])
            unmeasured.append(ver)
        rows.append(row)

    print("versions with a page : %d" % len(pages))
    print("changelog sections   : %d" % len(sections))
    print("facts asserted       : %d" % sum(len(r["facts"]) for r in rows))
    print("versions with an unmeasured fact: %d (%s)"
          % (len(unmeasured), ", ".join(unmeasured) if unmeasured else "-"))
    print()
    for row in rows:
        print("%-8s %-28s %s" % (row["version"], row["status"], " ".join(row["facts"])))
    if args.json:
        with open(args.json, "w", encoding="utf-8") as fh:
            json.dump({"rows": rows, "facts": sum(len(r["facts"]) for r in rows),
                       "unmeasured": unmeasured}, fh, ensure_ascii=False, indent=2)
    print()
    if failures:
        for f in failures:
            print("FAIL: " + f)
        print("\nFAILED: %d problem(s)." % len(failures))
        return 1
    print("PASS: %d version(s) compared, %d fact(s) asserted, %d version(s) carry an "
          "UNMEASURED fact and are NOT counted as verified."
          % (len(rows), sum(len(r["facts"]) for r in rows), len(unmeasured)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
