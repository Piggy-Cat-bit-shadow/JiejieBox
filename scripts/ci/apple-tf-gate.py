#!/usr/bin/env python3
"""TestFlight authorization and source verification shared by CI and the manual Mac fallback.

Two commands are deliberately separate:

    verify-release  read-only source validation: public stable Release, exact tag/version,
                    non-empty body, and the complete public asset contract. No approval, secret or
                    signing access is needed.
    authorize       the write gate: a protected release-approval record covering this exact
                    candidate, version, source-lock and apple-testflight.yml; its client_plan must
                    cover every selected platform; and the E09 latest-attempt evidence-state must
                    still be green at the same commit. A candidate also proves that the pinned
                    Apple producer run/attempt is still the newest run at the kernel commit.

`authorize` changes nothing. It is called by the hosted preflight job, again from
scripts/publish-apple-beta.sh immediately before the signing exit (so the manual Mac fallback
cannot bypass it), and once more after a successful upload. A later same-SHA failure revokes the
authority before the next signing or upload step; the record itself is never rewritten.

The approval reader (release-approval.sh) remains the offline record-integrity contract. The live
evidence-state reader is scripts/ci/release-artifacts.sh; this helper never uses
`--allow-not-ready`, never filters for an older green run, and never decides that a missing,
pending, failed or superseded attempt is good.
"""
from __future__ import annotations

import argparse
import datetime as dt
import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
APPROVAL = Path("scripts/ci/release-approval.sh")
ARTIFACTS = Path("scripts/ci/release-artifacts.sh")
APPLE_RELEASE = Path("scripts/ci/apple-release.py")
WORKFLOW = "apple-testflight.yml"
SOURCE_GATES = ("verify.yml", "release-contract-verify.yml", "native-macos.yml")
PLATFORMS = ("ios", "macos")
CLIENT_PLAN = {"ios": "ios_testflight", "macos": "macos_testflight"}
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
TAG_RE = re.compile(r"^v[0-9]+\.[0-9]+\.[0-9]+$")
ALL_PLATFORMS = ("both", "ios", "macos")


class GateError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise GateError(message)


def utcnow():
    return dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def write_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    temporary.replace(path)


def selected_platforms(spec):
    require(spec in ALL_PLATFORMS, f"platform must be one of {', '.join(ALL_PLATFORMS)} (got {spec!r})")
    return ["ios", "macos"] if spec == "both" else [spec]


def validate_request(source, platform):
    require(source in ("release", "candidate"), f"unknown source {source!r}")
    if source == "candidate":
        require(platform == "ios",
                "the candidate TestFlight source is iOS-only; platform must be ios")
    return selected_platforms(platform)


def _run(args, cwd=None, env=None):
    return subprocess.run(args, cwd=cwd, env=env, text=True, encoding="utf-8", capture_output=True)


def _detail(result):
    return (result.stderr or result.stdout or "").strip()


def _git(root, *args):
    result = _run(["git", *args], cwd=root)
    require(result.returncode == 0, f"git {' '.join(args)} failed: {_detail(result)}")
    return result.stdout.strip()


def validate_approval_plan(record, version, candidate_sha, platforms):
    """Require the protected approval's static plan to cover every selected platform.

    release-approval.sh has already checked the record's shape, verdict, candidate, lock blob and
    required workflow scope. This is the surface-specific part: `apple-testflight.yml` in
    `workflows` alone is not permission to publish a platform the client plan does not name.
    """
    require(isinstance(record, dict), "the approval record is not a JSON object")
    require(record.get("version") == version,
            f"the approval is for version {record.get('version')!r}, not {version!r}")
    require(record.get("candidate_sha") == candidate_sha,
            f"the approval is for candidate {record.get('candidate_sha')!r}, not {candidate_sha!r}")
    workflows = record.get("workflows") or []
    require(WORKFLOW in workflows,
            f"the approval's workflows do not cover {WORKFLOW} (covers {workflows!r})")
    plan = record.get("client_plan")
    require(isinstance(plan, dict) and plan,
            "the approval record carries no client_plan")
    for platform in platforms:
        surface = CLIENT_PLAN[platform]
        require(plan.get(surface) == version,
                f"the approval client_plan does not cover {surface} at version {version} "
                f"(client_plan[{surface!r}] = {plan.get(surface)!r})")
    return {"workflows": workflows, "client_plan": plan}


def validate_evidence_state(document, candidate_sha, required=SOURCE_GATES):
    """Validate the strict E09 evidence-state document at this exact SHA."""
    require(isinstance(document, dict), "evidence-state is not a JSON object")
    require(document.get("kind") == "live-evidence-state",
            "evidence-state kind is not live-evidence-state")
    require(document.get("head_sha") == candidate_sha,
            f"evidence-state is for {document.get('head_sha')!r}, not {candidate_sha!r}")
    problems = "; ".join(document.get("problems") or []) or "unknown"
    require(document.get("state") == "passed", f"live evidence is not passed: {problems}")
    rows = {row.get("workflow"): row for row in document.get("workflows") or []}
    for workflow in required:
        row = rows.get(workflow)
        require(row is not None, f"evidence-state has no row for {workflow}")
        require(row.get("decision") == "passed",
                f"latest {workflow} attempt is {row.get('decision')!r} at "
                f"run {row.get('run_id')} attempt {row.get('run_attempt')}: {row.get('problem')}")
        require(isinstance(row.get("run_id"), int) and row["run_id"] > 0
                and isinstance(row.get("run_attempt"), int) and row["run_attempt"] > 0,
                f"{workflow} evidence has no concrete run/attempt")
        require(row.get("head_sha") == candidate_sha,
                f"{workflow} evidence is for a different commit")
    return {"state": "passed", "checked_at": document.get("checked_at"),
            "workflows": [{"workflow": w, "run_id": rows[w].get("run_id"),
                           "run_attempt": rows[w].get("run_attempt"),
                           "decision": rows[w].get("decision")} for w in required]}


def parse_release_document(document, tag, version):
    require(isinstance(document, dict), "the GitHub Release response is not a JSON object")
    require(document.get("tagName") == tag,
            f"Release tagName is {document.get('tagName')!r}, not {tag!r}")
    require(document.get("isDraft") is False, "the Release is a draft")
    require(document.get("isPrerelease") is False, "the Release is a prerelease")
    require(bool(document.get("publishedAt")),
            "the Release has no publishedAt; a published stable Release is required")
    body = document.get("body") or ""
    require(isinstance(body, str) and body.strip(),
            "the public Release body is empty; write the release notes before TestFlight")
    assets = document.get("assets")
    require(isinstance(assets, list), "the Release response carries no assets list")
    names = [asset.get("name") for asset in assets if isinstance(asset, dict)]
    require(len(names) == len(assets) and all(isinstance(n, str) and n for n in names),
            "the Release carries a malformed asset entry")
    require(len(set(names)) == len(names), "the Release carries duplicate asset names")
    return {"tagName": tag, "version": version, "body_chars": len(body), "assets": sorted(names)}


def validate_release_asset_contract(document, tag, version, expected_asset_names):
    summary = parse_release_document(document, tag, version)
    expected = sorted(expected_asset_names)
    require(expected, "the public asset contract returned no asset names")
    require(f"jiejie-libbox-apple-{version}.tar.gz" in expected,
            "the public asset contract does not name the Apple Libbox bundle")
    actual = summary["assets"]
    missing = sorted(set(expected) - set(actual))
    extra = sorted(set(actual) - set(expected))
    require(not missing and not extra,
            "the public Release asset set does not match the contract"
            f" (missing: {missing or '<none>'}; unexpected: {extra or '<none>'})")
    return summary


def expected_asset_names(root, tag, version, env=None):
    run_env = os.environ.copy()
    if env:
        run_env.update(env)
    # The TF entry validates the CURRENT public contract, which includes every platform family.
    # The canonical derivation still lives only in release-artifacts.sh; no asset name is
    # restated here.
    run_env.update(RELEASE_EXTRA_PLATFORMS="true", RELEASE_SELF_SIGN_IPA="true",
                   RELEASE_SFA_APK="true")
    result = _run(["bash", str(ARTIFACTS), "expected-assets", "--tag", tag,
                   "--version", version], cwd=root, env=run_env)
    require(result.returncode == 0, f"could not derive the public asset contract: {_detail(result)}")
    names = [line.strip() for line in result.stdout.splitlines() if line.strip()]
    require(len(names) == len(set(names)), "the public asset contract repeats an asset name")
    return names


def verify_release(repo, tag, version, candidate_sha, root=ROOT, env=None):
    """Read-only formal source validation; used by CI before signing and by the manual script."""
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo or "") is not None,
            "invalid repository")
    require(TAG_RE.fullmatch(tag or "") is not None, f"invalid release tag {tag!r}")
    require(VERSION_RE.fullmatch(version or "") is not None, f"invalid release version {version!r}")
    require(tag == "v" + version, f"tag {tag!r} does not name version {version!r}")
    require(SHA_RE.fullmatch(candidate_sha or "") is not None,
            "candidate SHA must be a full lowercase 40-hex commit")
    root = Path(root)
    local_tag = _run(["git", "rev-parse", "--verify", "--quiet",
                      f"refs/tags/{tag}^{{commit}}"], cwd=root)
    if local_tag.returncode == 0:
        require(local_tag.stdout.strip() == candidate_sha,
                f"local tag {tag} peels to {local_tag.stdout.strip()}, not {candidate_sha}")
    else:
        # The hosted job fetches the tag explicitly. The manual Mac fallback may be at a detached
        # checkout of the same commit after resolving the tag from origin; the publish script has
        # already required the remote peeled tag to equal HEAD, so accept HEAD as the local anchor.
        require(_git(root, "rev-parse", "HEAD") == candidate_sha,
                f"no local tag {tag}, and HEAD is not the candidate commit {candidate_sha}")
    require(_git(root, "show", f"{candidate_sha}:release/JIEJIE_VERSION").strip() == version,
            f"release/JIEJIE_VERSION at {candidate_sha} is not {version}")

    run_env = os.environ.copy()
    if env:
        run_env.update(env)
    result = _run(["gh", "release", "view", tag, "--repo", repo, "--json",
                   "tagName,isDraft,isPrerelease,publishedAt,body,assets,url,name"],
                  cwd=root, env=run_env)
    require(result.returncode == 0, f"could not read the public Release {tag}: {_detail(result)}")
    try:
        document = json.loads(result.stdout)
    except json.JSONDecodeError as error:
        raise GateError(f"the GitHub Release response for {tag} is not JSON: {error}") from error
    expected = expected_asset_names(root, tag, version, env=env)
    summary = validate_release_asset_contract(document, tag, version, expected)
    print(f"PASS: public Release {tag} is stable, has a non-empty body, and carries the exact "
          f"{len(expected)}-asset public contract")
    return summary


def _approval_record(repo, version, root, env):
    ref = f"refs/tags/release-approval/v{version}"
    listed = _run(["git", "ls-remote", "--exit-code", "--refs", "origin", ref],
                  cwd=root, env=env)
    require(listed.returncode == 0 and listed.stdout.split(),
            f"could not resolve approval record {ref}: {_detail(listed)}")
    object_sha = listed.stdout.split()[0]
    fetched = _run(["gh", "api", f"repos/{repo}/git/tags/{object_sha}"], cwd=root, env=env)
    require(fetched.returncode == 0,
            f"could not read approval record {ref} ({object_sha}): {_detail(fetched)}")
    try:
        message = json.loads(fetched.stdout).get("message", "")
        return json.loads(message)
    except (json.JSONDecodeError, AttributeError) as error:
        raise GateError(f"the approval record message is not JSON: {error}") from error


def _check_approval(repo, candidate_sha, version, root, env):
    result = _run(["bash", str(APPROVAL), "check", "--candidate", candidate_sha,
                   "--version", version, "--workflow", WORKFLOW], cwd=root, env=env)
    require(result.returncode == 0,
            f"protected approval is missing or does not cover this TestFlight write: {_detail(result)}")
    if result.stdout.strip():
        print(result.stdout.strip())
    return _approval_record(repo, version, root, env)


def _check_evidence(repo, candidate_sha, out, root, env):
    out = Path(out)
    out.parent.mkdir(parents=True, exist_ok=True)
    args = ["bash", str(ARTIFACTS), "evidence-state", "--repo", repo, "--sha", candidate_sha,
            "--out", str(out)]
    for workflow in SOURCE_GATES:
        args += ["--workflow", workflow]
    result = _run(args, cwd=root, env=env)
    if result.stdout.strip():
        print(result.stdout.rstrip())
    if result.returncode != 0:
        raise GateError("live source evidence is not passed at this exact commit: " + _detail(result))
    try:
        document = json.loads(out.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise GateError(f"could not read the evidence-state output: {error}") from error
    return validate_evidence_state(document, candidate_sha)


def _check_candidate_evidence(repo, candidate_sha, run_id, attempt, apple_client_sha, producer_ref,
                              out, root, env):
    result = _run([sys.executable, str(APPLE_RELEASE), "candidate-evidence",
                   "--repo", repo, "--kernel-sha", candidate_sha,
                   "--run-id", str(run_id), "--attempt", str(attempt),
                   "--apple-client-sha", apple_client_sha, "--ref", producer_ref,
                   "--out", str(out)], cwd=root, env=env)
    if result.stdout.strip():
        print(result.stdout.rstrip())
    require(result.returncode == 0,
            "the pinned Apple producer run is not the newest successful iOS-only candidate "
            f"evidence at this kernel commit: {_detail(result)}")
    try:
        document = json.loads(Path(out).read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise GateError(f"could not read candidate-evidence output: {error}") from error
    require(document.get("kind") == "testflight-candidate-evidence",
            "candidate-evidence output has the wrong kind")
    require(document.get("kernel_sha") == candidate_sha,
            "candidate-evidence is for a different kernel commit")
    require(document.get("run_id") == run_id and document.get("run_attempt") == attempt,
            "candidate-evidence is not for the pinned run/attempt")
    require(document.get("apple_client_sha") == apple_client_sha,
            "candidate-evidence is for a different frozen Apple client SHA")
    require(document.get("latest_at_kernel") is True,
            "candidate-evidence does not prove the pinned run is the latest attempt at the commit")
    return {"run_id": run_id, "run_attempt": attempt, "conclusion": document.get("conclusion"),
            "latest_at_kernel": True, "checked_at": document.get("checked_at")}


def authorize(repo, source, version, candidate_sha, platform, out, *,
              apple_run_id=None, apple_run_attempt=None, apple_client_sha="", producer_ref="",
              root=ROOT, env=None):
    """Run approval + strict live evidence and write an auditable authorization document.

    Always writes authorization.json, including a failed decision, so the receipt artifact records
    why signing was refused. Raises GateError for every non-passed fact.
    """
    platforms = validate_request(source, platform)
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo or "") is not None,
            "invalid repository")
    require(VERSION_RE.fullmatch(version or "") is not None, f"invalid version {version!r}")
    require(SHA_RE.fullmatch(candidate_sha or "") is not None,
            "candidate SHA must be a full lowercase 40-hex commit")
    root = Path(root)
    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    record = {
        "schema": 1, "kind": "testflight-authorization", "repo": repo, "source": source,
        "version": version, "candidate_sha": candidate_sha, "platforms": platforms,
        "checked_at": utcnow(), "state": "failed", "checks": {}, "error": "",
    }
    run_env = os.environ.copy()
    if env:
        run_env.update(env)

    try:
        require(_git(root, "show", f"{candidate_sha}:release/JIEJIE_VERSION").strip() == version,
                f"release/JIEJIE_VERSION at {candidate_sha} is not {version}")
        if source == "candidate":
            require(re.fullmatch(r"[1-9][0-9]*", str(apple_run_id or "")) is not None
                    and re.fullmatch(r"[1-9][0-9]*", str(apple_run_attempt or "")) is not None,
                    "a candidate authorization needs the exact producer run id and attempt")
            require(SHA_RE.fullmatch(apple_client_sha or "") is not None,
                    "a candidate authorization needs the frozen Apple client SHA")
            require(bool(producer_ref), "a candidate authorization needs the producer ref")
            record["candidate"] = {
                "apple_run_id": int(apple_run_id), "apple_run_attempt": int(apple_run_attempt),
                "apple_client_sha": apple_client_sha, "producer_ref": producer_ref,
            }
            record["checks"]["approval"] = {"state": "pending"}
            print("== protected release approval ==")
            approval = _check_approval(repo, candidate_sha, version, root, run_env)
            record["checks"]["approval"] = dict(validate_approval_plan(approval, version, candidate_sha, platforms),
                                                state="passed",
                                                workflow=WORKFLOW)
            print("== live source evidence (Verify, release contract, native macOS) ==")
            record["checks"]["evidence"] = _check_evidence(
                repo, candidate_sha, out / "evidence-state.json", root, run_env)
            print("== candidate producer evidence is still the latest attempt at the kernel commit ==")
            record["checks"]["candidate_evidence"] = _check_candidate_evidence(
                repo, candidate_sha, int(apple_run_id), int(apple_run_attempt), apple_client_sha,
                producer_ref, out / "candidate-evidence.json", root, run_env)
        else:
            print("== protected release approval ==")
            approval = _check_approval(repo, candidate_sha, version, root, run_env)
            record["checks"]["approval"] = dict(validate_approval_plan(approval, version, candidate_sha, platforms),
                                                state="passed",
                                                workflow=WORKFLOW)
            print("== live source evidence (Verify, release contract, native macOS) ==")
            record["checks"]["evidence"] = _check_evidence(
                repo, candidate_sha, out / "evidence-state.json", root, run_env)
        record["state"] = "passed"
        record["checked_at"] = utcnow()
        write_json(out / "authorization.json", record)
        print(f"PASS: TestFlight {source} write authorized for v{version} at {candidate_sha} "
              f"({', '.join(platforms)})")
        return record
    except GateError as error:
        record["error"] = str(error)
        record["checked_at"] = utcnow()
        write_json(out / "authorization.json", record)
        print(f"FAIL: {error}", file=sys.stderr)
        raise


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    p = sub.add_parser("verify-release")
    p.add_argument("--repo", required=True)
    p.add_argument("--tag", required=True)
    p.add_argument("--version", required=True)
    p.add_argument("--candidate-sha", required=True)

    a = sub.add_parser("authorize")
    a.add_argument("--repo", required=True)
    a.add_argument("--source", choices=("release", "candidate"), required=True)
    a.add_argument("--version", required=True)
    a.add_argument("--candidate-sha", required=True)
    a.add_argument("--platform", choices=ALL_PLATFORMS, required=True)
    a.add_argument("--out", required=True)
    a.add_argument("--apple-run-id")
    a.add_argument("--apple-run-attempt")
    a.add_argument("--apple-client-sha", default="")
    a.add_argument("--producer-ref", default="")

    args = parser.parse_args(argv)
    try:
        if args.command == "verify-release":
            verify_release(args.repo, args.tag, args.version, args.candidate_sha)
        else:
            authorize(args.repo, args.source, args.version, args.candidate_sha, args.platform,
                      args.out, apple_run_id=args.apple_run_id,
                      apple_run_attempt=args.apple_run_attempt,
                      apple_client_sha=args.apple_client_sha, producer_ref=args.producer_ref)
        return 0
    except GateError as error:
        print(f"apple-tf-gate: {error}", file=sys.stderr)
        return 1
    except (OSError, subprocess.SubprocessError) as error:
        print(f"apple-tf-gate: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
