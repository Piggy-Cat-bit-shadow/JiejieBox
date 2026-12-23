#!/usr/bin/env python3
"""Compose one read-only preparation plan from the existing freeze/evidence facts.

This helper does not resolve branches, apply pins, commit, tag, call GitHub, or claim evidence. It
only joins inputs that the release-preparation workflow already collected:

* an optional real candidate SHA (never a guessed future commit);
* the before/after source-lock files and the actual changed-file list;
* the JSON written by `release-artifacts.sh evidence-state`;
* the result of the existing E04 strict pin-coverage gate.

The output is a fixed-schema report. `ready` means the real candidate's exact-SHA Verify and
Release-contract evidence passed and E04's strict pin coverage passed. Missing or in-flight evidence
is pending-verification, a never-produced candidate is pending-production, and real failed evidence,
wrong candidate/SHA/version or malformed input is failed. Pending is never represented as a pass.
"""

from __future__ import annotations

import argparse
import json
import pathlib
import re
import sys

SCHEMA = 1
KIND = "release-preparation-plan"
WORKFLOWS = ("verify.yml", "release-contract-verify.yml")
STATES = {"passed", "pending", "failed", "missing"}


def load_json(path: str):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def read_changed_files(path: str):
    if not path:
        return []
    files = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            name = line.strip()
            if not name:
                continue
            # `git status --porcelain` has a two-column status and one space before the path.
            # Callers normally pass `git diff --name-only`; tolerate the status form too.
            if len(name) > 3 and name[2] == " " and name[:2].strip() != "":
                name = name[3:].strip()
            if name:
                files.append(name)
    return sorted(set(files))


def lock_pins(lock):
    """Flatten the lock's pin-bearing fields into stable comparable identities."""
    pins = {}
    for row in lock.get("go_modules") or []:
        name = row.get("module") or ""
        pins["go_module:" + name] = {
            key: row.get(key)
            for key in ("pinned", "version", "target", "test_pinned", "test_version")
            if row.get(key) is not None
        }
    for row in lock.get("clients") or []:
        pins["client:" + (row.get("path") or "")] = {"pinned": row.get("pinned")}
    for row in lock.get("nested") or []:
        name = "%s:%s" % (row.get("parent") or "", row.get("path") or "")
        pins["nested:" + name] = {"pinned": row.get("pinned")}
    if isinstance(lock.get("cronet_native"), dict):
        pins["cronet_native:generation"] = {
            key: lock["cronet_native"].get(key) for key in ("shas", "module_shas")
        }
    return pins


def pin_changes(before, after):
    old, new = lock_pins(before or {}), lock_pins(after or {})
    changes = []
    for identity in sorted(set(old) | set(new)):
        if old.get(identity) == new.get(identity):
            continue
        kind, _, name = identity.partition(":")
        changes.append({
            "kind": kind,
            "name": name,
            "from": old.get(identity),
            "to": new.get(identity),
        })
    return changes


def evidence_next(workflow, decision, candidate_sha):
    if decision == "passed":
        return "reuse completed %s evidence for %s; do not rerun it" % (workflow, candidate_sha)
    if decision == "pending":
        return "wait for the latest %s attempt to finish; do not borrow an older green" % workflow
    if decision == "failed":
        return "resolve the failed %s evidence (including any skipped/cancelled job) before reuse" % workflow
    return "run %s at %s, then re-read this plan" % (workflow, candidate_sha or "<candidate-not-produced>")


def needed_evidence(evidence, candidate_sha, problems):
    rows = {}
    if evidence is not None:
        if not isinstance(evidence, dict) or evidence.get("kind") != "live-evidence-state":
            problems.append("evidence-state input is not a live-evidence-state document")
        elif evidence.get("head_sha") != candidate_sha:
            problems.append(
                "evidence-state is for %r, not candidate %r"
                % (evidence.get("head_sha"), candidate_sha)
            )
        else:
            for row in evidence.get("workflows") or []:
                if isinstance(row, dict) and row.get("workflow"):
                    rows[row["workflow"]] = row
    result = []
    for workflow in WORKFLOWS:
        row = rows.get(workflow)
        if row is None:
            decision = "missing"
            result.append({
                "workflow": workflow,
                "decision": decision,
                "run_id": None,
                "run_attempt": None,
                "run_status": "missing",
                "run_conclusion": None,
                "problem": "no live evidence-state row for this required gate",
                "next": evidence_next(workflow, decision, candidate_sha),
            })
            continue
        raw = row.get("decision")
        decision = raw if raw in STATES else "failed"
        if raw not in STATES:
            problems.append("%s evidence-state decision %r is unknown" % (workflow, raw))
        result.append({
            "workflow": workflow,
            "decision": decision,
            "run_id": row.get("run_id"),
            "run_attempt": row.get("run_attempt"),
            "run_status": row.get("status"),
            "run_conclusion": row.get("conclusion"),
            "problem": row.get("problem") or "",
            "next": evidence_next(workflow, decision, candidate_sha),
        })
    return result


def build_plan(args):
    problems = []
    candidate = (args.candidate_sha or "").strip()
    if candidate and re.fullmatch(r"[0-9a-f]{40}", candidate) is None:
        problems.append("candidate_sha must be a full lowercase 40-hex commit")
    version = args.version.strip()
    if re.fullmatch(r"[0-9]+[.][0-9]+[.][0-9]+", version) is None:
        problems.append("version must be x.y.z")
    dry_run = args.dry_run.strip().lower()
    if dry_run not in ("true", "false"):
        raise ValueError("dry-run must be true or false")
    dry_run = dry_run == "true"

    try:
        lock_after = load_json(args.lock_after)
    except (OSError, ValueError) as exc:
        problems.append("cannot read the frozen source lock: %s" % exc)
        lock_after = None
    if isinstance(lock_after, dict) and lock_after.get("release_version") != version:
        problems.append(
            "source lock release_version %r does not match the requested version %r"
            % (lock_after.get("release_version"), version)
        )

    lock_before = {}
    if args.lock_before:
        try:
            lock_before = load_json(args.lock_before)
        except (OSError, ValueError) as exc:
            problems.append("cannot read the previous source lock: %s" % exc)
    pins = pin_changes(lock_before, lock_after or {}) if args.lock_before else []
    try:
        files = read_changed_files(args.changed_files)
    except OSError as exc:
        problems.append("cannot read changed-files input: %s" % exc)
        files = []

    evidence = None
    if args.evidence_state:
        try:
            evidence = load_json(args.evidence_state)
        except (OSError, ValueError) as exc:
            problems.append("cannot read evidence-state input: %s" % exc)
    if evidence is not None and not candidate:
        problems.append("evidence-state was supplied without a real candidate SHA")

    needed = needed_evidence(evidence, candidate, problems) if candidate else [
        {
            "workflow": workflow,
            "decision": "missing",
            "run_id": None,
            "run_attempt": None,
            "run_status": "missing",
            "run_conclusion": None,
            "problem": "no prepared candidate exists yet" if not problems else "candidate is invalid",
            "next": "produce and push the frozen candidate, then read its exact-SHA evidence",
        }
        for workflow in WORKFLOWS
    ]

    coverage = None
    if args.pin_coverage:
        try:
            coverage = load_json(args.pin_coverage)
        except (OSError, ValueError) as exc:
            problems.append("cannot read pin-coverage input: %s" % exc)
    if not isinstance(coverage, dict):
        coverage = {}
    coverage_decision = coverage.get("decision")
    if coverage_decision not in ("passed", "failed", "pending", "not-evaluated"):
        coverage_decision = "not-evaluated"
    strict_pin = {
        "decision": coverage_decision,
        "run_id": (next((item["run_id"] for item in needed if item["workflow"] == "verify.yml"), None)),
        "run_attempt": (next((item["run_attempt"] for item in needed if item["workflow"] == "verify.yml"), None)),
        "problem": coverage.get("problem") or "",
        "next": {
            "passed": "E04 strict pin coverage is satisfied; keep this exact-SHA evidence with the candidate",
            "failed": "fix the pinned-source coverage failure; old evidence cannot satisfy E04",
            "pending": "wait for the E04 strict evidence check to finish",
        }.get(coverage_decision, "run the existing E04 strict pin coverage gate for this candidate"),
    }

    upstream = {"observed": False, "behind_updates": [], "release_blockers": []}
    if args.upstream_report:
        try:
            upstream_doc = load_json(args.upstream_report)
        except (OSError, ValueError) as exc:
            problems.append("cannot read upstream observation report: %s" % exc)
        else:
            if not isinstance(upstream_doc, dict):
                problems.append("upstream observation report is not an object")
            else:
                upstream = {
                    "observed": True,
                    "behind_updates": list(upstream_doc.get("behind_updates") or []),
                    "release_blockers": list(upstream_doc.get("release_blockers") or []),
                }

    validation = {
        "decision": "not-evaluated",
        "check": "",
        "problem": "no candidate validation result was supplied",
    }
    if args.candidate_validation:
        try:
            validation_doc = load_json(args.candidate_validation)
        except (OSError, ValueError) as exc:
            problems.append("cannot read candidate validation: %s" % exc)
        else:
            if not isinstance(validation_doc, dict):
                problems.append("candidate validation is not an object")
            else:
                validation = {
                    "decision": validation_doc.get("decision") or "not-evaluated",
                    "check": validation_doc.get("check") or "",
                    "problem": validation_doc.get("problem") or "",
                }
                if validation["decision"] != "passed":
                    problems.append("candidate validation is %s: %s" % (
                        validation["decision"], validation["problem"] or "no passing validation result"))
    elif candidate:
        problems.append("candidate exists but no candidate validation result was supplied")

    flow_status = (args.flow_status or "success").strip()
    if flow_status != "success":
        problems.append("workflow job status is %s" % flow_status)

    if problems:
        state = "failed"
    elif not candidate:
        state = "pending-production"
    else:
        decisions = [item["decision"] for item in needed]
        if "failed" in decisions:
            state = "failed"
        elif any(value != "passed" for value in decisions):
            state = "pending-verification"
        elif coverage_decision == "passed":
            state = "ready"
        elif coverage_decision == "failed":
            state = "failed"
        else:
            state = "pending-verification"

    if state == "failed":
        first = problems[0] if problems else next(
            (item["next"] for item in needed if item["decision"] == "failed"), strict_pin["next"])
        next_text = first
        next_action = "fix-blocking-failure"
    elif state == "pending-production":
        next_text = ("review this would-be freeze, then run release-prepare with dry_run=false "
                     "to commit and push a candidate") if dry_run else (
                     "commit and push the frozen candidate, then read back its exact SHA")
        next_action = "produce-candidate"
    elif state == "pending-verification":
        first = next((item for item in needed if item["decision"] != "passed"), None)
        next_text = first["next"] if first else strict_pin["next"]
        next_action = "obtain-verification"
    else:
        next_text = ("candidate is ready for protected release approval; "
                     "release-prepare does not tag or publish")
        if upstream["behind_updates"]:
            next_text += (" Upstream-behind note: %d update target(s) moved after this freeze "
                          "and were NOT applied to this pinned candidate."
                          % len(upstream["behind_updates"]))
        next_action = "request-release-approval"

    document = {
        "schema": SCHEMA,
        "kind": KIND,
        "candidate_sha": candidate or None,
        "candidate_exists": bool(candidate),
        "pinned": bool(args.pinned),
        "dry_run": dry_run,
        "version": version,
        "tag": args.tag,
        "changed": {"pins": pins, "files": files, "any": bool(pins or files)},
        "needed_evidence": needed,
        "strict_pin_coverage": strict_pin,
        "candidate_validation": validation,
        "flow_status": flow_status,
        "upstream_observation": upstream,
        "overall_state": state,
        "next": next_text,
        "next_action": next_action,
        "problems": problems,
    }
    return document


def marker_matches(message, version, lock_blob):
    """True only for the exact trailer pair written when release-prepare commits a freeze."""
    found = {}
    for line in message.splitlines():
        if line.startswith("Release-Prepared-Candidate: v"):
            found["version"] = line[len("Release-Prepared-Candidate: v"):].strip()
        elif line.startswith("Release-Prepared-Lock: "):
            found["lock"] = line[len("Release-Prepared-Lock: "):].strip()
    return (found.get("version") == version
            and bool(lock_blob)
            and found.get("lock") == lock_blob)


def check_marker(argv):
    parser = argparse.ArgumentParser(prog="release-prepare-plan.py check-marker")
    parser.add_argument("--version", required=True)
    parser.add_argument("--lock-blob", required=True)
    args = parser.parse_args(argv)
    return 0 if marker_matches(sys.stdin.read(), args.version, args.lock_blob) else 1


def check_checkout(argv):
    """Validate the trusted dispatch checkout and an optional detached candidate worktree.

    The workflow always keeps the trusted tools on a normal `testing` dispatch checkout. An
    explicit old candidate is materialized in a separate detached worktree for data only.
    """
    parser = argparse.ArgumentParser(prog="release-prepare-plan.py check-checkout")
    parser.add_argument("--dispatch-ref", required=True)
    parser.add_argument("--dispatch-sha", required=True)
    parser.add_argument("--candidate", default="")
    parser.add_argument("--head", required=True)
    parser.add_argument("--head-branch", default="")
    parser.add_argument("--candidate-head", default="")
    parser.add_argument("--candidate-branch", default="")
    args = parser.parse_args(argv)
    errors = []
    if args.dispatch_ref != "refs/heads/testing":
        errors.append("workflow dispatch must originate from refs/heads/testing, got %r"
                      % args.dispatch_ref)
    if re.fullmatch(r"[0-9a-f]{40}", args.dispatch_sha) is None:
        errors.append("dispatch SHA is not a full lowercase commit id")
    if re.fullmatch(r"[0-9a-f]{40}", args.head) is None:
        errors.append("checked-out HEAD is not a full lowercase commit id")
    if args.head != args.dispatch_sha:
        errors.append("trusted checkout HEAD %s is not the dispatched testing SHA %s"
                      % (args.head, args.dispatch_sha))
    if args.head_branch != "testing":
        errors.append("trusted checkout must stay on branch testing; got %r"
                      % (args.head_branch or "detached HEAD"))
    if args.candidate:
        if re.fullmatch(r"[0-9a-f]{40}", args.candidate) is None:
            errors.append("candidate_sha is not a full lowercase commit id")
        if args.candidate_head != args.candidate:
            errors.append("candidate worktree HEAD %r is not candidate %s"
                          % (args.candidate_head, args.candidate))
        if args.candidate_branch:
            errors.append("candidate worktree must be detached; HEAD is on %r"
                          % args.candidate_branch)
    for error in errors:
        print("FAIL: %s" % error, file=sys.stderr)
    return 1 if errors else 0


def main(argv=None):
    if argv is None:
        argv = sys.argv[1:]
    if argv and argv[0] == "check-marker":
        return check_marker(argv[1:])
    if argv and argv[0] == "check-checkout":
        return check_checkout(argv[1:])
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--dry-run", default="true")
    parser.add_argument("--pinned", action="store_true")
    parser.add_argument("--candidate-sha", default="")
    parser.add_argument("--changed-files", default="")
    parser.add_argument("--lock-before", default="")
    parser.add_argument("--lock-after", required=True)
    parser.add_argument("--evidence-state", default="")
    parser.add_argument("--pin-coverage", default="")
    parser.add_argument("--upstream-report", default="")
    parser.add_argument("--candidate-validation", default="")
    parser.add_argument("--flow-status", default="success")
    parser.add_argument("--out", required=True)
    args = parser.parse_args(argv)
    try:
        document = build_plan(args)
    except (OSError, ValueError) as exc:
        print("release-prepare-plan: %s" % exc, file=sys.stderr)
        return 2
    out = pathlib.Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(json.dumps(document, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print("release-prepare-plan: %s candidate=%s changed_pins=%d files=%d"
          % (document["overall_state"], document["candidate_sha"] or "-",
             len(document["changed"]["pins"]), len(document["changed"]["files"])))
    for item in document["needed_evidence"]:
        print("  %-32s %-7s run %s attempt %s next=%s"
              % (item["workflow"], item["decision"], item["run_id"] or "-",
                 item["run_attempt"] or "-", item["next"]))
    return 1 if document["overall_state"] == "failed" else 0


if __name__ == "__main__":
    raise SystemExit(main())
