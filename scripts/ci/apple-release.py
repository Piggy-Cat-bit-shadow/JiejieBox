#!/usr/bin/env python3
"""Freeze an Apple release in CI and follow it on the signing Mac.

GitHub access uses gh's existing authentication. This tool never dispatches a workflow,
pushes a ref, or changes the operator's checkout. All subprocess arguments are arrays.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
import zipfile

WORKFLOW = ".github/workflows/client-apple.yml"
PENDING = {"queued", "in_progress", "waiting", "pending", "requested"}
# How the Apple source commit was selected. Recorded in the frozen identity, because
# "apple_client_branch=main" beside an override SHA was the one field that could be read as a
# claim the run did not make: this build did NOT follow main to that commit.
SOURCE_MODES = {"latest-main", "explicit-input", "explicit-ref", "explicit-sha"}
# A TestFlight candidate is deliberately narrower than the formal Release source. It consumes
# one successful iOS-only producer run of this workflow from the trusted maintenance line, by
# exact run id/attempt, kernel commit and Apple client commit. Nothing here looks at a tag,
# Release, or a moving branch tip.
CANDIDATE_REQUIRED_JOBS = ("libbox", "ios")
CANDIDATE_PLATFORM = "ios"
# Trusted producer branches for candidate TestFlight sources. This is the repository's real
# maintenance/default branch, and the branch of the legitimate old producer run 51278894703.
# A feature branch is never trusted merely because run.head_branch equals the caller's input.
CANDIDATE_TRUSTED_REFS = frozenset({"testing"})


def run(*args, cwd=None, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()


def api(repo, suffix):
    return json.loads(run("gh", "api", f"repos/{repo}/{suffix}"))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def write_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")
    temporary.replace(path)


def read_json(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def file_sha256(path):
    digest = hashlib.sha256()
    with Path(path).open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def validate_apple_source(c):
    """Validate the record of WHICH revision selected the Apple commit.

    The defect this exists to prevent: a run built from an explicit commit recorded
    `apple_client_branch=main` because that is the refs file's branch, so the manifest said
    "main" and a SHA that main was not at. The record now names the source kind and value:

        apple_client_source       "branch-tip" | "override"
        apple_client_source_mode  "latest-main" | "explicit-input" | "explicit-ref" | "explicit-sha"
        apple_client_ref          the revision that selected the commit, "" for a raw SHA
        apple_client_branch       the branch ONLY when the commit is that branch's tip, else ""

    Historical v1 identities, written before these fields existed, still validate: their
    `apple_client_branch` is required to be a branch name and the new fields stay absent.
    """
    source = c.get("apple_client_source")
    branch = c.get("apple_client_branch", "")
    if source is None:
        require(re.fullmatch(r"[A-Za-z0-9_./-]+", branch or ""), "invalid Apple branch")
        return
    require(source in ("branch-tip", "override"), "invalid apple_client_source")
    mode = c.get("apple_client_source_mode")
    require(mode in SOURCE_MODES, "invalid apple_client_source_mode")
    ref = c.get("apple_client_ref", "")
    require(isinstance(ref, str) and re.fullmatch(r"[A-Za-z0-9_./-]*", ref),
            "invalid apple_client_ref")
    if source == "branch-tip":
        require(mode == "latest-main", "a branch-tip source must record the latest-main mode")
        require(ref, "a branch-tip source must record the branch it followed")
        require(branch == ref, "a branch-tip source must record the same branch in both fields")
    else:
        require(branch == "", "an override must not claim a branch")
        if mode == "explicit-ref":
            require(ref, "an explicit-ref source must record the ref it used")
        else:
            require(ref == "", f"a {mode} source is a raw SHA and records no ref")


def validate_candidate(c):
    require(isinstance(c, dict) and c.get("schema_version") == 1, "unsupported Apple release identity")
    for key in ("parent_sha", "apple_client_sha"):
        require(re.fullmatch(r"[0-9a-f]{40}", c.get(key, "")), f"invalid {key}")
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", c.get("jj_version", "")), "invalid App release version")
    require(c.get("release_tag") == "v" + c["jj_version"], "release tag/version mismatch")
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", c.get("repository", "")), "invalid repository")
    require(re.fullmatch(r"https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:\.git)?",
                         c.get("apple_client_repository", "")), "invalid Apple repository")
    validate_apple_source(c)
    for key in ("run_id", "run_attempt"):
        require(type(c.get(key)) is int and c[key] > 0, f"invalid {key}")
    for key in ("build_ios", "build_macos"):
        require(type(c.get(key)) is bool, f"invalid {key}")
    require(c["build_ios"] or c["build_macos"], "no Apple platform selected")
    return c


def candidate(args):
    version = Path("release/JIEJIE_VERSION").read_text().strip()
    # Only a branch tip may claim a branch. An override is recorded as what it is - a ref or a
    # raw commit - so a later reader cannot mistake the refs file's branch for the source.
    branch = args.apple_ref if args.apple_source == "branch-tip" else ""
    c = validate_candidate(dict(
        schema_version=1, repository=os.environ["GITHUB_REPOSITORY"],
        run_id=int(os.environ["GITHUB_RUN_ID"]), run_attempt=int(os.environ["GITHUB_RUN_ATTEMPT"]),
        parent_sha=run("git", "rev-parse", "HEAD"), jj_version=version, release_tag="v" + version,
        apple_client_sha=args.apple_sha, apple_client_repository=args.apple_repository,
        apple_client_source=args.apple_source, apple_client_source_mode=args.apple_source_mode,
        apple_client_ref=args.apple_ref, apple_client_branch=branch,
        build_ios=args.build_ios == "true", build_macos=args.build_macos == "true"))
    write_json(args.out, c)


def check_run(repo, run_id, attempt=None, sha=None):
    r = api(repo, f"actions/runs/{run_id}")
    require(r.get("path") == WORKFLOW and r.get("event") == "workflow_dispatch",
            "the selected run is not a manually dispatched Apple client workflow")
    require(r.get("head_repository", {}).get("full_name", "").lower() == repo.lower(),
            "the run builds a different repository")
    require(r.get("id") == int(run_id), "GitHub returned a different run")
    if attempt is not None:
        require(r.get("run_attempt") == int(attempt),
                "the Apple run was re-run; its artifact identity changed. Start a new follow operation")
    if sha is not None:
        require(r.get("head_sha") == sha, "the Apple run builds a different core commit")
    return r


def check_jobs(jobs, required, terminal=False):
    """Return False while required jobs are pending; failures never become waits."""
    ready = True
    for name in required:
        matches = [j for j in jobs if j.get("name") == name or j.get("name", "").startswith(name + " ")]
        require(len(matches) <= 1, f"ambiguous {name} jobs")
        if not matches:
            require(not terminal, f"required {name} job is absent")
            ready = False
            continue
        j = matches[0]
        if j.get("status") != "completed":
            require(not terminal, f"required {name} job did not complete")
            ready = False
        else:
            require(j.get("conclusion") == "success", f"required {name} job: {j.get('conclusion')}")
    return ready


def jobs_for(repo, run_id, attempt):
    p = api(repo, f"actions/runs/{run_id}/attempts/{attempt}/jobs?per_page=100")
    require(p.get("total_count", 0) <= 100, "unexpectedly large Apple job list")
    return p["jobs"]


def artifact(repo, run_id, name):
    p = api(repo, f"actions/runs/{run_id}/artifacts?per_page=100")
    require(p.get("total_count", 0) <= 100, "unexpectedly large Apple artifact list")
    matches = [a for a in p["artifacts"] if a["name"] == name]
    require(len(matches) <= 1, f"ambiguous artifact {name}")
    if not matches:
        return None
    require(not matches[0].get("expired"), f"artifact {name} expired")
    return matches[0]


def download(repo, item, target):
    # Download by immutable artifact ID, rather than reselecting by name after the check.
    target = Path(target)
    target.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryFile() as archive:
        subprocess.run(["gh", "api", f"repos/{repo}/actions/artifacts/{item['id']}/zip"], stdout=archive, check=True)
        archive.seek(0)
        with zipfile.ZipFile(archive) as bundle:
            for entry in bundle.infolist():
                require(not entry.is_dir() and Path(entry.filename).name == entry.filename
                        and "\\" not in entry.filename and entry.filename not in (".", ".."),
                        "unexpected nested path in Apple artifact")
                with bundle.open(entry) as source, (target / entry.filename).open("wb") as destination:
                    shutil.copyfileobj(source, destination)


def wait_for(label, poll, timeout, interval):
    deadline = time.monotonic() + timeout
    print(label, flush=True)
    while True:
        result = poll()
        if result:
            return result
        require(time.monotonic() < deadline, f"timed out: {label}")
        print(f"  waiting; checking again in {interval}s", flush=True)
        time.sleep(interval)


def bind(args):
    c = validate_candidate(read_json(args.candidate))
    m = read_json(args.manifest)
    verify_manifest(m, c)
    m["apple_release"] = c
    write_json(args.manifest, m)


def build_version(args):
    c = validate_candidate(read_json(args.candidate))
    require(c["parent_sha"] == run("git", "rev-parse", "HEAD"),
            "frozen Libbox version belongs to a different core commit")
    require(c["jj_version"] == Path("release/JIEJIE_VERSION").read_text().strip(),
            "frozen Libbox version differs from the checkout's release version")
    print(c["jj_version"])


def verify_release(args):
    m = read_json(args.manifest)
    c = m.get("apple_release")
    # Historical releases have no early-publish identity. A caller pinning a run
    # must never accept a historical artifact as proof of that pin.
    if c is None:
        require(not args.run_id, "pinned Apple release has no frozen identity; build it with the current workflow")
        return
    validate_candidate(c)
    verify_manifest(m, c)
    require(args.run_id and args.attempt, "this Apple artifact requires apple_run_id and apple_run_attempt in the Release inputs")
    require(str(c["run_id"]) == args.run_id and str(c["run_attempt"]) == args.attempt,
            "Release selected a different Apple run/attempt from the TestFlight build")
    require(c["repository"].lower() == args.repo.lower(), "Apple artifact belongs to a different repository")


def archive_version(args):
    app = Path(args.app)
    bundles = [app] + sorted(app.rglob("*.appex"))
    for bundle in bundles:
        info = bundle / "Contents/Info.plist"
        if not info.exists():
            info = bundle / "Info.plist"
        with info.open("rb") as source:
            data = plistlib.load(source)
        require(data.get("CFBundleShortVersionString") == args.version,
                f"{bundle.name}: archived version differs from {args.version}")
        require(data.get("CFBundleVersion") == args.build_number,
                f"{bundle.name}: archived build number differs from {args.build_number}")


def client_sha(args):
    m = read_json(args.manifest)
    c = validate_candidate(m["apple_release"])
    verify_manifest(m, c)
    require(c["parent_sha"] == args.sha and c["jj_version"] == args.version,
            "Apple identity does not match the local release")
    require(c["repository"].lower() == args.repo.lower() and c["apple_client_repository"] == args.apple_repository,
            "Apple identity names a different core or client repository")
    print(c["apple_client_sha"])


def verify_manifest(m, c):
    for key in ("parent_sha", "jj_version"):
        require(m.get(key) == c[key], f"Libbox {key} differs from the frozen release")
    for key in ("run_id", "run_attempt"):
        require(str(m.get(key)) == str(c[key]), f"Libbox {key} differs from the frozen release")


def candidate_identity_matches(c, *, repo, run_id, attempt, kernel_sha, apple_client_sha,
                               apple_repository=""):
    """Validate the frozen Apple identity against the candidate's explicit inputs."""
    validate_candidate(c)
    require(c["repository"].lower() == repo.lower(),
            "frozen identity names a different repository")
    require(c["run_id"] == run_id and c["run_attempt"] == attempt,
            "frozen identity belongs to a different run/attempt")
    require(c["parent_sha"] == kernel_sha,
            "frozen identity names a different kernel commit")
    require(c["apple_client_sha"] == apple_client_sha,
            "Apple client SHA differs from the frozen identity")
    require(c["build_ios"] is True and c["build_macos"] is False,
            "candidate TestFlight source requires an iOS-only Apple producer run "
            f"(build_ios={c.get('build_ios')}, build_macos={c.get('build_macos')})")
    if apple_repository:
        require(c["apple_client_repository"] == apple_repository,
                "frozen identity names a different Apple client repository")
    return c


def candidate_manifest_matches(m, c, libbox_dir):
    """Validate the downloaded Libbox manifest and the bytes it names."""
    require(m.get("schema_version") == 2, "Libbox manifest is not schema 2")
    verify_manifest(m, c)
    require(m.get("apple_release") == c,
            "Libbox manifest carries a different frozen Apple identity from the run")
    name = m.get("artifact")
    require(isinstance(name, str) and name and Path(name).name == name
            and name not in (".", ".."), "Libbox manifest names an unsafe artifact member")
    tarball = Path(libbox_dir) / name
    require(tarball.is_file(), f"Libbox manifest names {name} but the artifact is missing")
    require(file_sha256(tarball) == m.get("artifact_sha256"),
            "Libbox bytes do not match manifest.artifact_sha256")
    return m


def check_trusted_candidate_ref(repo, ref):
    """Require an allowlisted producer branch that really is a branch of this repository."""
    require(ref in CANDIDATE_TRUSTED_REFS,
            f"producer ref {ref!r} is not a trusted candidate producer ref "
            f"(allowed: {', '.join(sorted(CANDIDATE_TRUSTED_REFS))})")
    try:
        data = api(repo, f"git/ref/heads/{ref}")
    except subprocess.CalledProcessError as error:
        raise ValueError(f"producer ref {ref!r} is not an existing branch of {repo}") from error
    require(isinstance(data, dict) and data.get("ref") == f"refs/heads/{ref}",
            f"repository {repo} did not confirm branch {ref!r}")
    obj = data.get("object") or {}
    require(obj.get("type") == "commit"
            and re.fullmatch(r"[0-9a-f]{40}", obj.get("sha") or "") is not None,
            f"producer ref {ref!r} does not resolve to a commit")
    return ref


def _run_timestamp(value):
    if not value:
        return dt.datetime.min.replace(tzinfo=dt.timezone.utc)
    return dt.datetime.fromisoformat(value.replace("Z", "+00:00"))


def candidate_runs(repo, kernel_sha):
    """All workflow_dispatch client-apple runs at this kernel commit (fail closed if too many)."""
    page = api(repo, f"actions/workflows/client-apple.yml/runs?head_sha={kernel_sha}&per_page=100")
    require(isinstance(page, dict), "GitHub returned no client-apple run list")
    require(page.get("total_count", 0) <= 100,
            "unexpectedly large client-apple run list; refusing to guess the latest attempt")
    runs = page.get("workflow_runs") or []
    require(len(runs) <= 100, "unexpectedly large client-apple run list")
    return [r for r in runs
            if r.get("head_sha") == kernel_sha and r.get("path") == WORKFLOW
            and r.get("event") == "workflow_dispatch"]


def latest_candidate_run(runs):
    """Order like E09's latest_run_row: updated time, start time, number, attempt, id."""
    return max(runs, key=lambda r: (
        _run_timestamp(r.get("updated_at")),
        max(_run_timestamp(r.get("run_started_at")), _run_timestamp(r.get("created_at"))),
        int(r.get("run_number") or 0), int(r.get("run_attempt") or 0), int(r.get("id") or 0)))


def candidate_evidence(args):
    """Prove the pinned producer run/attempt is still the latest client-apple evidence at the SHA.

    A hand-picked older successful run is not enough: if a later run or attempt at the same kernel
    commit failed, was cancelled, is in flight, or succeeded with a different attempt identity, the
    pinned tuple is stale and this command fails closed. This never validates artifact bytes; the
    full artifact verification remains in verify-candidate.
    """
    repo = args.repo or ""
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo) is not None,
            "invalid repository")
    kernel = args.kernel_sha or ""
    require(re.fullmatch(r"[0-9a-f]{40}", kernel) is not None,
            "kernel SHA must be a full lowercase 40-hex commit")
    require(type(args.run_id) is int and args.run_id > 0, "run id must be a positive integer")
    require(type(args.attempt) is int and args.attempt > 0,
            "run attempt must be a positive integer")
    ref = args.ref or ""
    require(re.fullmatch(r"[A-Za-z0-9_.-][A-Za-z0-9_./-]*", ref) is not None,
            "producer ref is empty or malformed")
    apple = args.apple_client_sha or ""
    require(re.fullmatch(r"[0-9a-f]{40}", apple) is not None,
            "Apple client SHA must be a full lowercase 40-hex commit")
    check_trusted_candidate_ref(repo, ref)

    runs = candidate_runs(repo, kernel)
    require(runs, f"no client-apple workflow_dispatch run exists at kernel commit {kernel}")
    latest = latest_candidate_run(runs)
    latest_id, latest_attempt = int(latest["id"]), int(latest.get("run_attempt") or 0)
    require(latest.get("status") == "completed" and latest.get("conclusion") == "success",
            f"latest client-apple run at {kernel} is run {latest_id} attempt {latest_attempt} "
            f"with status={latest.get('status')} conclusion={latest.get('conclusion')}; "
            "a later failure/cancelled/in-flight run revokes the pinned success")
    require(latest_id == args.run_id and latest_attempt == args.attempt,
            f"the pinned client-apple run {args.run_id} attempt {args.attempt} is stale: the latest "
            f"run at {kernel} is run {latest_id} attempt {latest_attempt}")

    run = check_run(repo, args.run_id, args.attempt, kernel)
    require(run.get("head_branch") == ref,
            f"run {args.run_id} was dispatched from ref {run.get('head_branch')!r}, not {ref!r}")
    jobs = jobs_for(repo, args.run_id, args.attempt)
    candidate_job_gate(jobs)
    check_jobs(jobs, CANDIDATE_REQUIRED_JOBS, terminal=True)
    evidence = {
        "schema_version": 1, "kind": "testflight-candidate-evidence",
        "checked_at": dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "repository": repo, "kernel_sha": kernel, "run_id": args.run_id,
        "run_attempt": args.attempt, "head_branch": ref, "status": "completed",
        "conclusion": "success", "latest_at_kernel": True, "apple_client_sha": apple,
        "jobs": [{"id": j.get("id"), "name": j.get("name"), "status": j.get("status"),
                  "conclusion": j.get("conclusion")} for j in jobs],
    }
    write_json(args.out, evidence)
    print(f"PASS: client-apple run {args.run_id} attempt {args.attempt} is the latest successful "
          f"run at kernel {kernel} (libbox + ios jobs completed/success)")
    return evidence


def candidate_job_gate(jobs):
    """Run the shared target job gate for the candidate's iOS-only target set.

    apple-ci-job-gate.py owns the completed/success/skipped decision; default callers still
    require libbox+ios+macos, while a candidate explicitly requires libbox+ios.
    """
    gate = Path(__file__).resolve().with_name("apple-ci-job-gate.py")
    result = subprocess.run(
        [sys.executable, str(gate), "--require", ",".join(CANDIDATE_REQUIRED_JOBS)],
        input=json.dumps({"jobs": jobs}), text=True, encoding="utf-8", capture_output=True)
    if result.returncode != 0:
        detail = (result.stderr or result.stdout or "").strip()
        raise ValueError(f"candidate producer run failed the iOS target job gate: {detail}")


def verify_candidate(args):
    """Validate one frozen TestFlight candidate and stage its identity + Libbox bytes.

    This is the pure verification entry: it reads GitHub Actions metadata and the two artifacts
    the producer uploaded, then fails closed on every mismatch. It never dispatches a workflow,
    never signs, never uploads, and never writes outside --download-dir.
    """
    repo = args.repo or ""
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo) is not None,
            "invalid repository")
    kernel = args.kernel_sha or ""
    apple = args.apple_client_sha or ""
    require(re.fullmatch(r"[0-9a-f]{40}", kernel) is not None,
            "kernel SHA must be a full lowercase 40-hex commit")
    require(re.fullmatch(r"[0-9a-f]{40}", apple) is not None,
            "Apple client SHA must be a full lowercase 40-hex commit")
    require(type(args.run_id) is int and args.run_id > 0, "run id must be a positive integer")
    require(type(args.attempt) is int and args.attempt > 0,
            "run attempt must be a positive integer")
    ref = args.ref or ""
    require(re.fullmatch(r"[A-Za-z0-9_.-][A-Za-z0-9_./-]*", ref) is not None,
            "producer ref is empty or malformed")
    require(args.platform == CANDIDATE_PLATFORM,
            "the candidate TestFlight source is iOS-only; platform must be ios "
            f"(got {args.platform!r})")
    check_trusted_candidate_ref(repo, ref)

    run = check_run(repo, args.run_id, args.attempt, kernel)
    require(run.get("head_branch") == ref,
            f"run {args.run_id} was dispatched from ref {run.get('head_branch')!r}, not {ref!r}")
    require(run.get("status") == "completed",
            f"run {args.run_id} is {run.get('status')}, not completed")
    require(run.get("conclusion") == "success",
            f"run {args.run_id} concluded {run.get('conclusion')}, not success")

    jobs = jobs_for(repo, args.run_id, args.attempt)
    candidate_job_gate(jobs)
    check_jobs(jobs, CANDIDATE_REQUIRED_JOBS, terminal=True)

    identity_name = f"jiejiebox-apple-release-{kernel}"
    libbox_name = f"jiejiebox-libbox-{kernel}"
    identity_item = artifact(repo, args.run_id, identity_name)
    require(identity_item is not None,
            f"run {args.run_id} has no {identity_name} artifact; the frozen identity is missing")
    libbox_item = artifact(repo, args.run_id, libbox_name)
    require(libbox_item is not None,
            f"run {args.run_id} has no {libbox_name} artifact; the Libbox is missing")
    for item in (identity_item, libbox_item):
        # Artifact metadata has no run_attempt field. The attempt is bound by the content that
        # the producer wrote inside the artifact (identity.run_attempt and the manifest's
        # apple_release.run_attempt), checked below. These workflow_run fields are an extra
        # consistency check when GitHub supplies them.
        workflow_run = item.get("workflow_run") or {}
        if workflow_run:
            require(workflow_run.get("id") == args.run_id
                    and workflow_run.get("head_sha") == kernel,
                    f"artifact {item.get('name')} belongs to a different run/commit")

    target = Path(args.download_dir)
    identity_dir = target / "identity"
    libbox_dir = target / "libbox"
    target.mkdir(parents=True, exist_ok=True)
    for directory in (identity_dir, libbox_dir):
        if directory.exists():
            shutil.rmtree(directory)
        directory.mkdir(parents=True)
    download(repo, identity_item, identity_dir)
    download(repo, libbox_item, libbox_dir)

    c = candidate_identity_matches(
        read_json(identity_dir / "apple-release.json"),
        repo=repo, run_id=args.run_id, attempt=args.attempt, kernel_sha=kernel,
        apple_client_sha=apple, apple_repository=args.apple_repository or "")
    m = candidate_manifest_matches(read_json(libbox_dir / "manifest.json"), c, libbox_dir)

    context = dict(
        schema_version=1, repository=repo, run_id=args.run_id, run_attempt=args.attempt,
        kernel_sha=kernel, producer_ref=ref, platform=CANDIDATE_PLATFORM,
        apple_client_sha=c["apple_client_sha"], apple_client_repository=c["apple_client_repository"],
        jj_version=c["jj_version"], artifact_sha256=m["artifact_sha256"],
        identity_artifact_id=identity_item.get("id"), libbox_artifact_id=libbox_item.get("id"))
    write_json(target / "candidate.json", context)
    print(f"PASS: frozen candidate {repo} run {args.run_id} attempt {args.attempt}")
    print(f"  kernel:        {kernel}")
    print(f"  Apple client:  {c['apple_client_sha']} ({c['apple_client_repository']})")
    print(f"  producer ref:  {ref}")
    print(f"  version:       {c['jj_version']}")
    print(f"  Libbox sha256: {m['artifact_sha256']}")
    print("  target:        iOS-only (libbox + ios jobs completed success)")
    return context


def tag_matches(root, c):
    tag = c["release_tag"]
    rows = run("git", "ls-remote", "--tags", "origin", f"refs/tags/{tag}", f"refs/tags/{tag}^{{}}", cwd=root)
    refs = dict(line.split()[::-1] for line in rows.splitlines())
    sha = refs.get(f"refs/tags/{tag}^{{}}", refs.get(f"refs/tags/{tag}"))
    if not sha:
        return False
    require(sha == c["parent_sha"], f"{tag} points to a different commit; refusing TestFlight upload")
    return True


def verify_local(root, c, platforms):
    require(run("git", "rev-parse", "HEAD", cwd=root) == c["parent_sha"], "local core commit changed")
    require((Path(root) / "release/JIEJIE_VERSION").read_text().strip() == c["jj_version"],
            "local release version changed")
    state = Path(root) / "build/apple-client-source.env"
    fields = dict(line.split("=", 1) for line in state.read_text().splitlines() if "=" in line and not line.startswith("#"))
    require(fields.get("APPLE_CLIENT_SHA") == c["apple_client_sha"], "Apple source resolution changed")
    require(fields.get("APPLE_CLIENT_REPOSITORY") == c["apple_client_repository"], "Apple source repository changed")
    for platform in platforms:
        directory = run("bash", "scripts/ci/apple-client-source.sh", "dir", platform, cwd=root)
        require(run("git", "-C", directory, "rev-parse", "HEAD", cwd=root) == c["apple_client_sha"],
                f"{platform} source commit changed")


def upload_gate(args):
    context = read_json(args.context)
    c = validate_candidate(context["candidate"])
    require(args.platform in context["platforms"], "platform is not part of this follow operation")
    require(os.environ.get("APPLE_BUILD_NUMBER") == context["build_number"], "TestFlight build number changed")
    root = Path.cwd()
    verify_local(root, c, context["platforms"])
    lib = root / "build/apple-follow-libbox"
    m = read_json(lib / "manifest.json")
    require(m.get("apple_release") == c, "Libbox release identity changed")
    digest = file_sha256(lib / "Libbox.tar.gz")
    require(digest == context["artifact_sha256"] == m["artifact_sha256"], "Libbox bytes changed")

    def ready():
        r = check_run(c["repository"], c["run_id"], c["run_attempt"], c["parent_sha"])
        producer = "libbox" if c["build_ios"] else "macos"
        required = list(dict.fromkeys((producer, args.platform)))
        jobs_ready = check_jobs(jobs_for(c["repository"], c["run_id"], c["run_attempt"]), required,
                                r["status"] == "completed")
        # Still read the tag while CI is pending: a conflicting tag is an immediate failure.
        tagged = tag_matches(root, c)
        return jobs_ready and tagged

    wait_for(f"Before {args.platform} upload: waiting for {c['release_tag']} and platform CI",
             ready, context["timeout"], context["interval"])
    # The archive and local selection must still match after a possibly long wait.
    verify_local(root, c, context["platforms"])
    print(f"PASS: {c['release_tag']} / core {c['parent_sha']} / Apple {c['apple_client_sha']}", flush=True)


def follow(args):
    require(sys.platform == "darwin", "--follow-run must be executed on the signing Mac")
    controller = Path(run("git", "rev-parse", "--show-toplevel")).resolve()
    # gh's default repository can be upstream in a fork with both remotes.
    # Resolve origin explicitly, including GitHub's old-name redirects.
    repo = args.repo or run("gh", "repo", "view", run("git", "remote", "get-url", "origin"),
                            "--json", "nameWithOwner", "-q", ".nameWithOwner")
    r = check_run(repo, args.run_id)
    attempt, sha = r["run_attempt"], r["head_sha"]
    base = controller / "build/apple-follow"
    base.mkdir(parents=True, exist_ok=True)
    lock = base / f"{args.run_id}-{attempt}.lock"
    try:
        lock.mkdir()
    except FileExistsError:
        raise ValueError(f"this run is already being followed: {lock}; remove a stale lock only after its process has stopped")
    try:
        session = Path(tempfile.mkdtemp(prefix=f"{args.run_id}-{attempt}-", dir=base))

        def metadata_ready():
            latest = check_run(repo, args.run_id, attempt, sha)
            item = artifact(repo, args.run_id, f"jiejiebox-apple-release-{sha}")
            if item:
                return item
            require(latest["status"] != "completed", "the run finished without frozen release metadata; use a new Apple build")
            return None

        item = wait_for("Waiting for frozen Apple release metadata", metadata_ready, args.timeout, args.interval)
        download(repo, item, session / "metadata")
        c = validate_candidate(read_json(session / "metadata/apple-release.json"))
        require(c["repository"].lower() == repo.lower() and c["run_id"] == int(args.run_id)
                and c["run_attempt"] == attempt and c["parent_sha"] == sha, "metadata belongs to a different run/attempt/commit")
        platforms = ["ios", "macos"] if args.platform == "both" else [args.platform]
        require(all(c["build_" + p] for p in platforms), "the selected run did not enable every requested platform")
        root = session / "source"
        run("git", "fetch", "origin", sha, cwd=controller)
        run("git", "worktree", "add", "--detach", str(root), sha, cwd=controller)
        require((root / "release/JIEJIE_VERSION").read_text().strip() == c["jj_version"], "candidate version differs from its commit")
        tag_matches(root, c)  # A missing tag may wait; a conflicting tag must fail now.
        # Signing settings stay on this Mac and are never included in CI metadata.
        local_env = controller / ".env.apple.local"
        if local_env.exists():
            run("git", "check-ignore", "-q", ".env.apple.local", cwd=root)
            shutil.copyfile(local_env, root / ".env.apple.local")
            (root / ".env.apple.local").chmod(0o600)
        env = os.environ.copy()
        env.update(APPLE_CLIENT_REF=c["apple_client_sha"], APPLE_CLIENT_SHA=c["apple_client_sha"],
                   APPLE_BUILD_NUMBER=os.environ.get("APPLE_BUILD_NUMBER") or dt.datetime.now(dt.timezone.utc).strftime("%Y%m%d%H%M"),
                   APPLE_CLIENT_STATE="build/apple-client-source.env", APPLE_SIGNING_MODE="testflight")
        (root / "build").mkdir(exist_ok=True)
        state = root / "build/apple-client-source.env"
        state.write_text(f"APPLE_CLIENT_SHA={c['apple_client_sha']}\nAPPLE_CLIENT_REPOSITORY={c['apple_client_repository']}\n"
                         f"APPLE_CLIENT_BRANCH={c['apple_client_branch']}\n", encoding="utf-8")
        # The historical follow entry signs and uploads. It is not a door around the protected
        # approval/live-evidence gate: run the same write gate at the exact frozen kernel commit
        # and selected platforms before building, and again after the upload.
        gate = Path(__file__).resolve().with_name("apple-tf-gate.py")
        auth_dir = root / "build/apple-follow-authorization"
        subprocess.run([sys.executable, str(gate), "authorize",
                        "--repo", repo, "--source", "release",
                        "--version", c["jj_version"], "--candidate-sha", c["parent_sha"],
                        "--platform", args.platform, "--out", str(auth_dir / "pre")],
                       cwd=root, env=env, check=True)
        receipt_helper = Path(__file__).resolve().with_name("apple-tf-receipt.py")
        receipt = root / "build/apple-follow-receipt.json"
        intent = root / "build/apple-follow-receipt.intent.json"
        decision_file = root / "build/apple-follow-receipt-decision.json"
        identity_args = ["--repo", repo, "--source", "release", "--version", c["jj_version"],
                         "--build-number", env["APPLE_BUILD_NUMBER"],
                         "--kernel-sha", c["parent_sha"], "--kernel-tag", c["release_tag"],
                         "--platform", args.platform]
        subprocess.run([sys.executable, str(receipt_helper), "prepare"] + identity_args + [
            "--auth-dir", str(auth_dir),
            "--receipt", str(receipt), "--base-out", str(intent),
            "--state-out", str(decision_file)], cwd=root, env=env, check=True)
        receipt_action = read_json(decision_file)["decision"]["action"]
        if receipt_action == "skip":
            print("Nothing to upload: the durable receipt already records every requested platform "
                  "as accepted/done for this exact release and build.", flush=True)
            write_json(session / "published.json", {"skipped": True, "receipt": str(receipt),
                                                     "candidate": c})
            return
        require(receipt_action == "sign",
                f"unexpected receipt action {receipt_action!r} for the follow upload")
        env.update(APPLE_TF_RECEIPT=str(receipt), APPLE_TF_AUTH_DIR=str(auth_dir),
                   APPLE_TF_RECEIPT_PREPARED="1")
        if "ios" in platforms:
            subprocess.run(["git", "submodule", "update", "--init", "clients/apple"],
                           cwd=root, env=env, check=True)
        for platform in platforms:
            subprocess.run(["bash", "scripts/ci/apple-client-source.sh", "checkout", platform],
                           cwd=root, env=env, check=True)

        def libbox_ready():
            latest = check_run(repo, args.run_id, attempt, sha)
            producer = "libbox" if c["build_ios"] else "macos"
            ready = check_jobs(jobs_for(repo, args.run_id, attempt), [producer], latest["status"] == "completed")
            item = artifact(repo, args.run_id, f"jiejiebox-libbox-{sha}")
            require(latest["status"] != "completed" or item is not None, "the run finished without Libbox")
            # In macOS-only mode the producer and GUI share a runner. Its
            # uploaded library may be archived locally while GUI CI continues.
            return item if ready or (producer == "macos" and latest["status"] != "completed") else None

        libitem = wait_for(f"{c['release_tag']}: waiting for Libbox; source preparation can proceed independently of the Release page",
                           libbox_ready, args.timeout, args.interval)
        lib = root / "build/apple-follow-libbox"
        download(repo, libitem, lib)
        m = read_json(lib / "manifest.json")
        verify_manifest(m, c)
        require(m.get("apple_release") == c, "Libbox and early metadata disagree")
        subprocess.run(["bash", "scripts/ci/apple-libbox-artifact.sh", "validate", str(lib), "--parent-sha", sha,
                        "--jj-version", c["jj_version"]], cwd=root, env=env, check=True)
        for platform in platforms:
            directory = run("bash", "scripts/ci/apple-client-source.sh", "dir", platform, cwd=root, env=env)
            subprocess.run(["bash", "scripts/ci/apple-libbox-artifact.sh", "install", str(lib), directory], cwd=root, env=env, check=True)
        context_path = root / "build/apple-follow-context.json"
        write_json(context_path, dict(candidate=c, platforms=platforms, build_number=env["APPLE_BUILD_NUMBER"],
                                     artifact_sha256=m["artifact_sha256"], artifact_id=libitem["id"],
                                     interval=args.interval, timeout=args.timeout))
        env.update(APPLE_RELEASE_CONTEXT=str(context_path), APPLE_USE_PREBUILT_LIBBOX="1")
        print(f"Mac workspace: {root}\nTestFlight: {c['jj_version']} ({env['APPLE_BUILD_NUMBER']})\n"
              f"Formal Release must use: apple_run_id={c['run_id']} apple_run_attempt={attempt}", flush=True)
        target = "testflight" if args.platform == "both" else "testflight-" + args.platform
        finish_args = ([sys.executable, str(receipt_helper), "finish"] + identity_args + [
            "--receipt", str(receipt), "--base-receipt", str(intent),
            "--auth-dir", str(auth_dir), "--workflow-run", "", "--attempt", ""])
        try:
            subprocess.run(["bash", "scripts/release-apple.sh", target], cwd=root, env=env, check=True)
        except subprocess.CalledProcessError:
            subprocess.run(finish_args + ["--sign-outcome", "failure"], cwd=root, env=env, check=False)
            raise
        subprocess.run([sys.executable, str(gate), "authorize",
                        "--repo", repo, "--source", "release",
                        "--version", c["jj_version"], "--candidate-sha", c["parent_sha"],
                        "--platform", args.platform, "--out", str(auth_dir / "post")],
                       cwd=root, env=env, check=True)
        subprocess.run(finish_args + ["--sign-outcome", "success"], cwd=root, env=env, check=True)
        write_json(session / "published.json", read_json(context_path))
    finally:
        lock.rmdir()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    sub = p.add_subparsers(dest="command", required=True)
    c = sub.add_parser("candidate")
    for name in ("apple-sha", "apple-repository", "apple-source", "apple-source-mode",
                 "apple-ref", "out"):
        c.add_argument("--" + name, required=True)
    for name in ("build-ios", "build-macos"):
        c.add_argument("--" + name, choices=("true", "false"), required=True)
    c.set_defaults(func=candidate)
    b = sub.add_parser("bind")
    b.add_argument("--candidate", required=True)
    b.add_argument("--manifest", required=True)
    b.set_defaults(func=bind)
    bv = sub.add_parser("build-version")
    bv.add_argument("--candidate", required=True)
    bv.set_defaults(func=build_version)
    v = sub.add_parser("verify-release")
    v.add_argument("--manifest", required=True)
    v.add_argument("--repo", required=True)
    v.add_argument("--run-id", default="")
    v.add_argument("--attempt", default="")
    v.set_defaults(func=verify_release)
    a = sub.add_parser("archive-version")
    a.add_argument("--app", required=True)
    a.add_argument("--version", required=True)
    a.add_argument("--build-number", required=True)
    a.set_defaults(func=archive_version)
    s = sub.add_parser("client-sha")
    for name in ("manifest", "sha", "version", "repo", "apple-repository"):
        s.add_argument("--" + name, required=True)
    s.set_defaults(func=client_sha)
    f = sub.add_parser("follow")
    f.add_argument("--follow-run", dest="run_id", type=int, required=True)
    f.add_argument("--repo")
    f.add_argument("--platform", choices=("ios", "macos", "both"), default="ios")
    f.add_argument("--interval", type=int, default=30)
    f.add_argument("--timeout", type=int, default=5400)
    f.set_defaults(func=follow)
    g = sub.add_parser("upload-gate")
    g.add_argument("--context", required=True)
    g.add_argument("--platform", choices=("ios", "macos"), required=True)
    g.set_defaults(func=upload_gate)
    vc = sub.add_parser("verify-candidate")
    vc.add_argument("--repo", required=True)
    vc.add_argument("--run-id", type=int, required=True)
    vc.add_argument("--attempt", type=int, required=True)
    vc.add_argument("--kernel-sha", required=True)
    vc.add_argument("--apple-client-sha", required=True)
    vc.add_argument("--ref", required=True)
    vc.add_argument("--platform", choices=(CANDIDATE_PLATFORM,), default=CANDIDATE_PLATFORM)
    vc.add_argument("--apple-repository", default="")
    vc.add_argument("--download-dir", required=True)
    vc.set_defaults(func=verify_candidate)
    ce = sub.add_parser("candidate-evidence")
    ce.add_argument("--repo", required=True)
    ce.add_argument("--kernel-sha", required=True)
    ce.add_argument("--run-id", type=int, required=True)
    ce.add_argument("--attempt", type=int, required=True)
    ce.add_argument("--apple-client-sha", required=True)
    ce.add_argument("--ref", required=True)
    ce.add_argument("--out", required=True)
    ce.set_defaults(func=candidate_evidence)
    args = p.parse_args()
    if args.command == "follow":
        if min(args.run_id, args.interval, args.timeout) <= 0:
            p.error("run ID and wait settings must be positive")
    try:
        args.func(args)
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, zipfile.BadZipFile) as e:
        print(f"apple-release: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
