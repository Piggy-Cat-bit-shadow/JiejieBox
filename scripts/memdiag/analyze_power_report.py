#!/usr/bin/env python3
"""JJB-MEM-DIAG-04 read-only input verifier and metric extractor.

Reads Power Report/OOM ZIPs without extracting them. Output contains only archive
metadata, counts, raw byte values and timing/identity relations. It does not emit
configuration, domain names, addresses, process paths or other raw payload text.
Missing keys stay None. The two report generations are parsed by distinct rules.

Usage:
  python recalc_reports.py --out summary.json [--self-test] ZIP [ZIP ...]
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
import tempfile
import zipfile
from datetime import datetime
from pathlib import Path
from typing import Any

MIB = 1024.0 * 1024.0


def read_member(archive: zipfile.ZipFile, name: str) -> bytes:
    matches = [key for key in archive.namelist() if key.split("/")[-1] == name]
    if len(matches) != 1:
        raise ValueError(f"expected one member named {name!r}, got {len(matches)}")
    return archive.read(matches[0])


def read_jsonl(archive: zipfile.ZipFile, name: str) -> list[dict[str, Any]]:
    data = read_member(archive, name)
    rows: list[dict[str, Any]] = []
    for line_number, raw in enumerate(data.splitlines(), 1):
        if not raw.strip():
            continue
        try:
            row = json.loads(raw)
        except Exception as exc:
            raise ValueError(f"{name}:{line_number}: invalid JSON: {exc}") from exc
        if not isinstance(row, dict):
            raise ValueError(f"{name}:{line_number}: row is not an object")
        rows.append(row)
    return rows


def read_jsonl_audit(archive: zipfile.ZipFile, name: str, allow_incomplete: bool,
                     allow_missing: bool = False) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    """Read JSONL records, retaining only the complete prefix for an EXPLICIT incomplete draft.

    Normal/legacy archives keep the strict all-or-nothing contract. A draft carrying report.status.json
    with an incomplete state may end mid-record: parse up to the first malformed line, report its
    line/offset and discard the rest instead of failing the whole package or emitting a partial row.
    An early-stopped draft may also not have created one of the two JSONL files at all (the first
    urgent flush has events.jsonl but no timeline.jsonl yet). Only that explicitly marked
    incomplete draft may omit exactly one JSONL member; a draft missing both is rejected and
    normally absent/malformed members still raise.
    Callers must label this result as a trusted prefix only, never a normal complete report.
    """
    members = [key for key in archive.namelist() if key.split("/")[-1] == name]
    if not members and allow_incomplete and allow_missing:
        return [], {
            "file": name, "bytes": 0, "valid": False, "missing": True,
            "lastValidLine": 0, "trustedPrefixBytes": 0,
            "gaps": [f"{name}: member is absent from an explicitly marked incomplete draft; "
                     "the records it would have held are unknown, not zero"],
        }
    data = read_member(archive, name)
    rows: list[dict[str, Any]] = []
    audit: dict[str, Any] = {"file": name, "bytes": len(data), "valid": True,
                             "lastValidLine": 0, "trustedPrefixBytes": 0, "gaps": []}
    consumed = 0
    for line_number, raw in enumerate(data.splitlines(keepends=True), 1):
        if not raw.strip():
            consumed += len(raw)
            continue
        try:
            value = json.loads(raw)
            if not isinstance(value, dict):
                raise ValueError("row is not an object")
        except Exception as exc:
            if not allow_incomplete:
                raise ValueError(f"{name}:{line_number}: invalid JSON: {exc}") from exc
            audit.update({"valid": False, "invalidLine": line_number,
                          "invalidError": str(exc), "lastValidLine": line_number - 1,
                          "trustedPrefixBytes": consumed,
                          "gaps": [f"{name}: incomplete/malformed record at line {line_number}; "
                                   "stopped after the last complete valid prefix record"]})
            return rows, audit
        rows.append(value)
        consumed += len(raw)
        audit["lastValidLine"] = line_number
    audit["trustedPrefixBytes"] = consumed
    return rows, audit


def read_metadata(archive: zipfile.ZipFile) -> dict[str, Any]:
    value = json.loads(read_member(archive, "metadata.json"))
    if not isinstance(value, dict):
        raise ValueError("metadata.json is not an object")
    return value


def parse_utc(value: str) -> datetime:
    if not isinstance(value, str) or not value:
        raise ValueError("missing timestamp")
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def nonnegative_int(value: Any, *, required: bool = True) -> int | None:
    if value is None:
        if required:
            raise ValueError("required integer is missing/null")
        return None
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        raise ValueError(f"not a non-negative integer: {value!r}")
    return value


def mib(value: int | None) -> float | None:
    return None if value is None else round(value / MIB, 4)


def go_view(snapshot: Any) -> dict[str, Any] | None:
    """Copy only numeric/typed fields of the Go account; never pass unknown raw blobs."""
    if not isinstance(snapshot, dict):
        return None
    raw_go = snapshot.get("go")
    if not isinstance(raw_go, dict):
        return {"status": snapshot.get("goStatus"), "unsupported": snapshot.get("goUnsupported"), "go": None}
    fields = (
        "objects", "free", "released", "unused", "stacks", "osStacks",
        "mcacheInuse", "mcacheFree", "mspanInuse", "mspanFree",
        "metadataOther", "other", "profilingBuckets", "total", "live",
    )
    return {
        "status": snapshot.get("goStatus"),
        "unsupported": snapshot.get("goUnsupported"),
        "go": {field: raw_go[field] if field in raw_go else None for field in fields
               if field in raw_go or field == "objects"},
    }


def process_view(snapshot: Any) -> dict[str, Any] | None:
    if not isinstance(snapshot, dict):
        return None
    proc = snapshot.get("process")
    if not isinstance(proc, dict):
        return {"status": snapshot.get("processStatus"), "footprint": None}
    fields = ("measurement", "totalBytes", "footprint", "workingSetBytes", "privateCommitBytes",
              "handleCount", "threadCount", "processId")
    return {"status": snapshot.get("processStatus"),
            **{field: proc.get(field) for field in fields if field in proc},
            "unavailable": snapshot.get("processUnavailable")}


def valid_power_v2_rows(rows: list[dict[str, Any]]) -> list[dict[str, Any]]:
    valid = []
    for row in rows:
        snapshot = row.get("memoryV2")
        if not isinstance(snapshot, dict) or snapshot.get("processStatus") not in ("ok", "partial"):
            continue
        process = snapshot.get("process")
        if not isinstance(process, dict) or row.get("footprintUnavailable"):
            continue
        total = process.get("totalBytes", process.get("footprint"))
        if isinstance(total, int) and not isinstance(total, bool) and total > 0 and row.get("memoryBytes") == total:
            valid.append(row)
    return valid


def resource_snapshot_summary(snapshot: dict[str, Any]) -> dict[str, Any]:
    data = snapshot.get("data") if isinstance(snapshot.get("data"), dict) else {}
    summary: dict[str, Any] = {
        "sampleSeq": snapshot.get("sampleSeq"), "provider": snapshot.get("provider"),
        "generation": snapshot.get("generation"),
        "observedAt": snapshot.get("observedAt"), "observedMonoMS": snapshot.get("observedMonoMS"),
        "capturedToSampleMs": snapshot.get("capturedToSampleMs"),
        "completeness": snapshot.get("completeness"), "missing": snapshot.get("missing"),
        "dataKeys": sorted(data.keys()) if isinstance(data, dict) else [],
    }
    box = data.get("box") if isinstance(data, dict) else None
    if isinstance(box, dict):
        summary["boxKeys"] = sorted(box.keys())
        summary["boxCapturedAt"] = box.get("CapturedAt")
        connection = box.get("Connection") if isinstance(box.get("Connection"), dict) else {}
        copy = connection.get("CopyBufferStats") if isinstance(connection.get("CopyBufferStats"), dict) else {}
        disposal = connection.get("ConnectionDisposalStats") if isinstance(connection.get("ConnectionDisposalStats"), dict) else {}
        summary["copyBuffer"] = {key: copy.get(key) for key in
                                 ("TrackedFlows", "ActiveCopies", "AttachedCopies", "DetachedCopies",
                                  "CompletedCopies", "InUseEstimateBytes", "PeakDetachedEstimateBytes",
                                  "ActualCapacityObserved", "CopyOwnersObserved", "EstimateBasis",
                                  "ObservedCapacity", "DrainingCapacity") if key in copy}
        summary["disposal"] = {key: disposal.get(key) for key in
                               ("Pending", "Queue", "InFlight", "Condemned", "Syncing", "Admitted",
                                "Backlog", "CloseReturnedTotal", "WorkerRunning") if key in disposal}
        dns = box.get("DNS") if isinstance(box.get("DNS"), dict) else {}
        summary["dns"] = {"cacheAvailable": dns.get("CacheAvailable"),
                          "historyAvailable": dns.get("HistoryAvailable"),
                          "cache": dns.get("Cache"), "history": dns.get("History"),
                          "reverseMapping": dns.get("ReverseMapping"),
                          "cacheBytesAreEstimated": dns.get("CacheBytesAreEstimated"),
                          "historyBytesAreEstimated": dns.get("HistoryBytesAreEstimated")}
        tun = box.get("TUN") if isinstance(box.get("TUN"), dict) else {}
        holders = tun.get("Holders") if isinstance(tun.get("Holders"), list) else None
        summary["tun"] = {"holdersKnown": holders is not None, "holderCount": None if holders is None else len(holders)}
        summary["xhttpUpload"] = box.get("XHTTPUpload")
        summary["datagramUpload"] = box.get("DatagramUpload")
        summary["catalog"] = box.get("Catalog")
        summary["residencyOwners"] = box.get("ResidencyOwners")
        summary["residencyObjects"] = box.get("ResidencyObjects")
        summary["carrierLeases"] = box.get("CarrierLeases")
    packet_flow = data.get("packetFlow") if isinstance(data, dict) else None
    if isinstance(packet_flow, dict):
        summary["packetFlow"] = {key: packet_flow.get(key) for key in
                                 ("available", "reason", "generation", "pendingPackets", "pendingBytes",
                                  "retainedPendingFrames", "retainedPendingBytes",
                                  "pendingArrayCapacityFrames", "pendingArrayCapacityBytes",
                                  "receiveBufferBytes", "inFlightReadCallbacks") if key in packet_flow}
    return summary


def closest_readings(rows: list[dict[str, Any]], key: str, moment: datetime) -> tuple[dict[str, Any] | None, dict[str, Any] | None]:
    before = [row for row in rows if parse_utc(row[key]) <= moment]
    after = [row for row in rows if parse_utc(row[key]) > moment]
    return (max(before, key=lambda r: parse_utc(r[key])) if before else None,
            min(after, key=lambda r: parse_utc(r[key])) if after else None)


def base_timing(rows: list[dict[str, Any]], key: str) -> dict[str, Any]:
    times = [parse_utc(row[key]) for row in rows if row.get(key)]
    return {
        "timestampCount": len(times),
        "earliestUTC": min(times).isoformat() if times else None,
        "latestUTC": max(times).isoformat() if times else None,
        "spanSeconds": round((max(times) - min(times)).total_seconds(), 3) if times else None,
        "strictlyIncreasing": all(a < b for a, b in zip(times, times[1:])) if len(times) > 1 else None,
        "nondecreasing": all(a <= b for a, b in zip(times, times[1:])) if len(times) > 1 else None,
        "equalAdjacentTimestamps": sum(a == b for a, b in zip(times, times[1:])),
    }


def diagnostic_conditions(values: Any) -> list[dict[str, Any]]:
    if not isinstance(values, list):
        return []
    return [{key: item.get(key) for key in ("name", "evaluated", "blocked", "detail") if key in item}
            for item in values if isinstance(item, dict)]


def producer_diagnostic_view(event: dict[str, Any]) -> dict[str, Any] | None:
    """Whitelist the frozen oom.* payload. Never pass unknown/free-form fields through."""
    diag = event.get("memoryDiagnostics")
    if not isinstance(diag, dict) or not str(diag.get("kind", "")).startswith("oom."):
        return None
    payload = diag.get("payload") if isinstance(diag.get("payload"), dict) else {}
    view: dict[str, Any] = {
        "eventId": event.get("eventId"), "kind": diag.get("kind"),
        "actionId": diag.get("actionId"), "observationSeq": diag.get("observationSeq"),
        "generation": diag.get("generation"), "observedAt": diag.get("observedAt"),
        "recordedAt": diag.get("recordedAt"), "freshnessMs": diag.get("freshnessMs"),
        "completeness": diag.get("completeness"), "missing": diag.get("missing"),
        "budgetGeneration": payload.get("generation"), "instanceId": payload.get("instanceId"),
        "observerDroppedPending": payload.get("observerDroppedPending"),
    }
    if diag.get("observationSeq") is not None:
        view["observationSeqNamespace"] = "oomkiller.poll"
    kind = diag.get("kind")
    if kind == "oom.offer":
        offer = payload.get("offer") if isinstance(payload.get("offer"), dict) else {}
        keys = ("observationSequence", "generation", "known", "footprintBytes", "connections",
                "policyMode", "state", "triggered", "reachedGate", "candidatesBuilt", "offered",
                "decisionKind", "decisionReason", "decisionSequence", "actionId", "outcome",
                "receiptApplied", "creditedBytes", "remainingEstimateBytes", "pendingActionId",
                "waitUntil", "deadlineSignal", "ignoredReceipts", "ignoredReason")
        value = {key: offer.get(key) for key in keys if key in offer}
        value["preconditions"] = diagnostic_conditions(offer.get("preconditions"))
        value["gateAttempts"] = []
        for attempt in offer.get("gateAttempts") or []:
            if not isinstance(attempt, dict):
                continue
            gate_view = {key: attempt.get(key) for key in
                         ("allowReceiptContinuation", "allowed", "blockedBy", "cooldownExceptionChecked",
                          "sameCrisisCooldown", "crisisRebound", "receiptContinuation") if key in attempt}
            gate_view["conditions"] = diagnostic_conditions(attempt.get("conditions"))
            value["gateAttempts"].append(gate_view)
        value["rejected"] = [item for item in offer.get("rejected") or [] if isinstance(item, dict)]
        for key in ("retest", "lateReceipts"):
            if key in offer:
                value[key] = offer[key]
        view["offer"] = value
    elif kind == "oom.gc-gate":
        gate = payload.get("gcGate") if isinstance(payload.get("gcGate"), dict) else {}
        keys = ("trigger", "gate", "shouldRun", "reason", "sampleKnown", "sampleUsageBytes",
                "atArmed", "armedCheckEvaluated", "reclaimableEvaluated", "reclaimableKnown",
                "reclaimableBytes", "benefitFloorBytes", "limited", "consumedBytes",
                "missingRetryPendingBefore", "missingRetryUsedThisCall", "missingRetryLimit",
                "noYieldBefore", "noYieldLimit", "pressureGateBefore", "pressureGateAfter")
        value = {key: gate.get(key) for key in keys if key in gate}
        value["conditions"] = diagnostic_conditions(gate.get("conditions"))
        view["gcGate"] = value
    elif kind == "oom.gc-run":
        run = payload.get("gcRun") if isinstance(payload.get("gcRun"), dict) else {}
        keys = ("trigger", "mode", "executed", "runtimeBefore", "runtimeAfter",
                "automaticGCCyclesDelta", "forcedGCCyclesDelta", "totalGCCyclesDelta",
                "pressureGateBefore", "pressureGateAfter")
        view["gcRun"] = {key: run.get(key) for key in keys if key in run}
    elif kind == "oom.reclaim":
        reclaim = payload.get("reclaim") if isinstance(payload.get("reclaim"), dict) else {}
        keys = ("kind", "variant", "stage", "beforeBytes", "afterBytes", "gainBytes", "measured",
                "lowYield", "belowBenefitFloor", "cacheEntriesRemoved", "cacheEntriesKnown", "mode",
                "actionId", "source", "gcTrigger", "gcMode", "outcome", "stopReason")
        value = {key: reclaim.get(key) for key in keys if key in reclaim}
        value["steps"] = [
            {key: step.get(key) for key in
             ("name", "executed", "outcome", "reason", "beforeBytes", "afterBytes", "measured",
              "cacheEntriesRemoved", "cacheEntriesKnown") if key in step}
            for step in reclaim.get("steps") or [] if isinstance(step, dict)
        ]
        for key in ("gcGate", "gcRun"):
            if key in reclaim:
                value[key] = reclaim[key]
        view["reclaim"] = value
    elif kind == "oom.rebound":
        rebound = payload.get("rebound") if isinstance(payload.get("rebound"), dict) else {}
        keys = ("source", "event", "baseSource", "actionId", "observationSeq", "generation",
                "sampleAt", "baseObservationSeq", "baseFootprintBytes", "footprintBytes",
                "deltaBytes", "completedSeq", "sinceCompletionNs", "firstReboundSeq",
                "firstReboundFootprintBytes", "maxFootprintBytes", "samplesAfterBase",
                "closed", "closeReason")
        view["rebound"] = {key: rebound.get(key) for key in keys if key in rebound}
    return view


def diagnostic_action_groups(views: list[dict[str, Any]]) -> list[dict[str, Any]]:
    grouped: dict[str, list[dict[str, Any]]] = {}
    for view in views:
        action_id = view.get("actionId")
        if not action_id and isinstance(view.get("rebound"), dict):
            action_id = view["rebound"].get("actionId")
        if action_id:
            grouped.setdefault(action_id, []).append(view)
    groups = []
    for action_id, members in grouped.items():
        groups.append({
            "actionId": action_id, "eventIds": [item.get("eventId") for item in members],
            "kinds": [item.get("kind") for item in members],
            "outerGenerations": sorted({item.get("generation") for item in members if item.get("generation")}),
            "observationSequences": sorted({item.get("observationSeq") for item in members
                                             if isinstance(item.get("observationSeq"), int)}),
        })
    return groups


def parse_legacy(metadata: dict[str, Any], timeline: list[dict[str, Any]], events: list[dict[str, Any]]) -> dict[str, Any]:
    """0.1.67 OOM archive: typed-ish timeline fields and metadata.memoryReclaim."""
    reclaim = metadata.get("memoryReclaim")
    if not isinstance(reclaim, dict) or not isinstance(reclaim.get("recent"), list):
        raise ValueError("legacy archive lacks metadata.memoryReclaim.recent")
    readable = [row for row in timeline if row.get("footprintUnavailable") is not True
                and isinstance(row.get("memoryBytes"), int) and row["memoryBytes"] > 0]
    peak_row = max(readable, key=lambda r: r["memoryBytes"]) if readable else None
    crisis = [a for a in reclaim["recent"] if isinstance(a, dict) and a.get("kind") == "crisis"]
    actions: list[dict[str, Any]] = []
    for action in crisis:
        at = parse_utc(action["at"])
        before, after = closest_readings(timeline, "at", at)
        before_bytes = nonnegative_int(action.get("beforeBytes"))
        after_bytes = nonnegative_int(action.get("afterBytes"))
        gain = nonnegative_int(action.get("gainBytes"), required=False)
        actions.append({
            "at": action["at"],
            "beforeBytes": before_bytes,
            "afterBytes": after_bytes,
            "gainBytes": gain,
            "beforeMiB": mib(before_bytes),
            "afterMiB": mib(after_bytes),
            "gainMiB": mib(gain),
            "gainMatchesRawDifference": gain == before_bytes - after_bytes,
            "previousTimeline": None if before is None else {
                "at": before.get("at"), "memoryBytes": before.get("memoryBytes"),
                "connectionsPresent": "connections" in before, "connections": before.get("connections"),
            },
            "nextTimeline": None if after is None else {
                "at": after.get("at"), "memoryBytes": after.get("memoryBytes"),
                "connectionsPresent": "connections" in after, "connections": after.get("connections"),
                "goHeapLiveBytes": after.get("goHeapLiveBytes"),
                "goMemoryBytes": after.get("goMemoryBytes"),
            },
            "nextMinusAfterBytes": None if after is None else after.get("memoryBytes") - after_bytes,
        })
    return {
        "schema": "legacy-memoryV1-timeline",
        "schemaVersion": metadata.get("schemaVersion"),
        "versions": {key: metadata.get(key) for key in
                     ("appMarketingVersion", "appVersion", "coreVersion", "goVersion", "startedAt")},
        "firstTimelineEqualsMetadataStartSecond": bool(timeline) and timeline[0].get("at") == metadata.get("startedAt"),
        "firstTimelineMonoMS": timeline[0].get("monoMS") if timeline else None,
        "timeline": base_timing(timeline, "at"),
        "validMemoryRows": len(readable),
        "peakBytes": peak_row.get("memoryBytes") if peak_row else None,
        "peakMiB": mib(peak_row.get("memoryBytes")) if peak_row else None,
        "peakAt": peak_row.get("at") if peak_row else None,
        "missingConnectionsRows": sum("connections" not in row for row in timeline),
        "missingMemoryRows": len(timeline) - len(readable),
        "statesPresent": sorted({str(row["state"]) for row in timeline if "state" in row}),
        "first": {key: timeline[0].get(key) for key in ("at", "memoryBytes", "connections", "goMemoryBytes", "goHeapLiveBytes", "goroutines")} if timeline else None,
        "last": {key: timeline[-1].get(key) for key in ("at", "memoryBytes", "connections", "goMemoryBytes", "goHeapLiveBytes", "goroutines")} if timeline else None,
        "actionHistoryKeys": sorted(reclaim.keys()),
        "actionHistoryIsBounded": len(reclaim["recent"]) <= 8,
        "crisisActions": actions,
        "eventsCount": len(events),
        "eventsSchemaNote": "legacy event list has no eventId/monoMS/operationId fields in this generation; sequence correlation cannot be reconstructed from event ids",
        "answers": [
            "timeline memory samples, peak, sampled connection count and selected Go classes",
            "the bounded recent action journal, including crisis before/after and credited gain",
            "the nearest timeline samples before and after a crisis record",
        ],
        "cannotAnswer": [
            "per-layer execution and cancellation; stage is only the last layer",
            "ownership of a byte or why a later rise occurred; no per-owner capture at action end",
            "missing connection count in a row; absence is not zero",
            "sub-second event ordering from timestamp-only legacy rows",
            "startup-ready and first idle checkpoint; first timeline row is only the first periodic sample",
        ],
    }


def parse_v2(metadata: dict[str, Any], timeline: list[dict[str, Any]], events: list[dict[str, Any]],
             allow_incomplete: bool = False) -> dict[str, Any]:
    if metadata.get("schemaVersion") != 2:
        raise ValueError("memoryV2 timeline without schemaVersion 2")
    if any("memoryV2" in row and not isinstance(row["memoryV2"], dict) for row in timeline):
        raise ValueError("memoryV2 present but not an object")
    readable = valid_power_v2_rows(timeline)
    if not readable and not allow_incomplete:
        raise ValueError("v2 report has no valid process footprint rows")
    peak_row = max(readable, key=lambda r: r["memoryBytes"]) if readable else None

    def view(row: dict[str, Any] | None) -> dict[str, Any] | None:
        if row is None:
            return None
        return {
            "monoMS": row.get("monoMS"), "at": row.get("to"), "memoryBytes": row.get("memoryBytes"),
            "memoryMiB": mib(row.get("memoryBytes")),
            "trackedActiveConnections": row.get("trackedActiveConnections", None),
            "connectionGeneration": row.get("connectionGeneration"),
            "go": go_view(row["memoryV2"]), "process": process_view(row["memoryV2"]),
        }

    event_ids = [event.get("eventId") for event in events if event.get("eventId") is not None]
    operation_groups: dict[str, list[dict[str, Any]]] = {}
    for event in events:
        op = event.get("operationId")
        if isinstance(op, str) and op:
            operation_groups.setdefault(op, []).append(event)
    groups = []
    diagnosticKinds: dict[str, int] = {}
    for event in events:
        diag = event.get("memoryDiagnostics")
        if isinstance(diag, dict) and diag.get("kind", "").startswith("oom."):
            kind = diag["kind"]
            diagnosticKinds[kind] = diagnosticKinds.get(kind, 0) + 1
    for op, members in operation_groups.items():
        ordered = sorted(members, key=lambda e: (e.get("eventId", 0), e.get("monoMS", -1)))
        first_event_mono = min(e.get("monoMS", 0) for e in ordered)
        next_rows = [row for row in readable if row.get("monoMS", -1) > first_event_mono]
        next_row = min(next_rows, key=lambda r: r["monoMS"]) if next_rows else None
        groups.append({
            "operationId": op,
            "members": [{k: e.get(k) for k in ("eventId", "t", "kind", "stage", "monoMS", "at", "connectionsBefore", "connectionsAfter", "reclaimAccepted", "beforeBytes", "afterBytes", "gainBytes") if k in e} for e in ordered],
            "elapsedFromRequestToTraversalMS": (next((e for e in ordered if e.get("t") == "close-all-traversal"), {}).get("monoMS", 0) - ordered[0].get("monoMS", 0)),
            "nextTimelineForComparison": None if next_row is None else {
                "monoMS": next_row.get("monoMS"), "memoryBytes": next_row.get("memoryBytes"),
                "trackedActiveConnections": next_row.get("trackedActiveConnections", None),
                "notActionEndReading": True,
            },
        })
    producer_views = [value for event in events
                      if (value := producer_diagnostic_view(event)) is not None]
    checkpoint_views = [{
        "eventId": event.get("eventId"), "checkpoint": event["memoryDiagnostics"].get("checkpoint"),
        "generation": event["memoryDiagnostics"].get("generation"),
        "observationSeq": event["memoryDiagnostics"].get("observationSeq"),
        "observedMonoMS": event["memoryDiagnostics"].get("observedMonoMS"),
        "memorySampleSeq": (event["memoryDiagnostics"].get("memory") or {}).get("sampleSeq"),
        "completeness": event["memoryDiagnostics"].get("completeness"),
    } for event in events if isinstance(event.get("memoryDiagnostics"), dict)
        and event["memoryDiagnostics"].get("kind") == "memory-checkpoint"]
    observation_views = [{
        "eventId": event.get("eventId"), "name": event["memoryDiagnostics"].get("checkpoint"),
        "generation": event["memoryDiagnostics"].get("generation"),
        "observationSeq": event["memoryDiagnostics"].get("observationSeq"),
        # first-known-idle is emitted by the recorder and names the periodic recorder sample
        # whose tracker view was empty. Other recorder observations currently carry no outer
        # observationSeq; a non-zero caller-supplied value is labelled rather than guessed.
        "observationSeqNamespace": (
            None if event["memoryDiagnostics"].get("observationSeq") is None
            else "recorder.sampleSeq" if event["memoryDiagnostics"].get("checkpoint") == "first-known-idle"
            else "producer-supplied"),
        "operationIdPresent": bool(event["memoryDiagnostics"].get("operationId")),
        "memorySampleSeq": (event["memoryDiagnostics"].get("memory") or {}).get("sampleSeq"),
    } for event in events if isinstance(event.get("memoryDiagnostics"), dict)
        and event["memoryDiagnostics"].get("kind") == "memory-observation"]
    resource_views = [resource_snapshot_summary(row["resourceSnapshot"])
                      for row in timeline if isinstance(row.get("resourceSnapshot"), dict)]
    enhanced = bool(checkpoint_views or observation_views or producer_views or resource_views
                    or metadata.get("memoryDiagnostics"))
    answers = [
        "exact byte readings, sample start/monotonic offsets, Go status and classes, process footprint",
        "close-all request/traversal/reclaim correlation by operationId and eventId",
        "tracked connection count when key is present; missing stays missing",
        "sampling plan/statistics and intentional burst windows",
    ]
    cannot_answer = [
        "whether a missing connection count means zero; absent key is not evidence",
        "whether every useful reclaim event survived before an abrupt process death",
    ]
    if enhanced:
        if checkpoint_views or observation_views:
            answers.append("startup, first-known-idle, service-ready, close-all and closure checkpoints with recorded identity")
        if producer_views:
            answers.append("per-kind oom.* offer/gate/GC/reclaim/rebound evidence, including actual reclaim.steps and closed reasons")
        if any(item.get("kind") == "oom.rebound" for item in producer_views):
            answers.append("measured rebound source, frozen base, observation sequence and delta; absent/closed results are not rises")
        if resource_views:
            answers.append("owner-ledger snapshots and explicit unavailable/estimated fields when provider data is present")
        cannot_answer.extend([
            "causal attribution is not proof: new fields correlate action, sequence and readings but simultaneous owners require their own evidence",
            "actual buffer capacity, pool retention, kernel splice or protocol queues unless their explicit observed flags are true and values are present",
            "an empty/skipped/closed diagnostic record does not mean an action succeeded or a nonzero byte delta occurred",
        ])
        if any((item.get("reclaim") or {}).get("stage", "").endswith("(unmeasured)") for item in producer_views):
            cannot_answer.append("an unmeasured stage reports execution/outcome but not a measured delta; never read its bytes as a gain")
    else:
        cannot_answer = [
            "per-layer execution; legacy reclaim.stage is only the final layer",
            "causal attribution of a footprint rise to an owner without resource checkpoint/rebound records",
            "whether a missing connection count means zero; absent key is not evidence",
            "whether every useful reclaim event survived before an abrupt process death",
            "a first baseline equal to recorder Start; the first periodic row is already delayed and is not that checkpoint",
        ]
    continuation_of = (metadata.get("memoryDiagnostics") or {}).get("continuationOf")
    if continuation_of:
        answers.append(
            "this report is a continuation segment: continuationOf names the previous reportId; "
            "the interval between the previous report.complete timestamp and this report-start "
            "observedAt is unobserved; samplingStats.draftBudgetReached marks a segment sealed by the draft budget"
        )
    return {
        "schema": "powerreport-v2-memoryV2",
        "schemaVersion": metadata.get("schemaVersion"),
        "versions": {key: metadata.get(key) for key in
                     ("appMarketingVersion", "appVersion", "coreVersion", "goVersion", "startedAt")},
        "firstTimelineEqualsMetadataStartSecond": bool(timeline) and timeline[0].get("to") == metadata.get("startedAt"),
        "firstTimelineMonoMS": timeline[0].get("monoMS") if timeline else None,
        "timeline": base_timing(timeline, "to"),
        "validMemoryRows": len(readable),
        "missingOrUnavailableMemoryRows": len(timeline) - len(readable),
        "peakBytes": peak_row.get("memoryBytes") if peak_row else None,
        "peakMiB": mib(peak_row.get("memoryBytes")) if peak_row else None,
        "peakMonoMS": peak_row.get("monoMS") if peak_row else None,
        "missingConnectionsRows": sum("trackedActiveConnections" not in row for row in timeline),
        "maxTrackedActiveConnections": max((row["trackedActiveConnections"] for row in timeline if isinstance(row.get("trackedActiveConnections"), int)), default=None),
        "minimumKnownConnections": min((row["trackedActiveConnections"] for row in timeline if isinstance(row.get("trackedActiveConnections"), int)), default=None),
        "duplicateEventIds": len(event_ids) - len(set(event_ids)),
        "eventIdsIncreasing": all(a < b for a, b in zip(event_ids, event_ids[1:])) if len(event_ids) > 1 else None,
        "samplingPlan": metadata.get("samplingPlan"),
        "samplingStats": metadata.get("samplingStats"),
        "first": view(readable[0]) if readable else None, "last": view(readable[-1]) if readable else None,
        "memoryDiagnosticsMetadata": metadata.get("memoryDiagnostics"),
        "producerDiagnostics": producer_views,
        "diagnosticActionGroups": diagnostic_action_groups(producer_views),
        "resourceSnapshots": resource_views,
        "operationGroups": groups,
        "checkpointEvents": checkpoint_views,
        "observationEvents": observation_views,
        "producerDiagnosticKinds": diagnosticKinds,
        "postClosePresent": any(e.get("kind") == "post-close" for e in events),
        "crisisTableCovered": False,
        "answers": answers,
        "cannotAnswer": cannot_answer,
    }


def diagnostic_identity_issues(metadata: dict[str, Any], timeline: list[dict[str, Any]],
                               events: list[dict[str, Any]]) -> list[str]:
    """Return cross-row identity inconsistencies for a report carrying memoryDiagnostics v1."""
    md = metadata.get("memoryDiagnostics")
    if not isinstance(md, dict) or md.get("version") != 1:
        return []
    issues: list[str] = []
    report_id, process_epoch = md.get("reportId"), md.get("processEpoch")
    if not report_id or not process_epoch:
        issues.append("memoryDiagnostics metadata lacks reportId/processEpoch")
    seen_samples: dict[int, str] = {}

    def add_sample(value: Any, where: str) -> None:
        if isinstance(value, int) and not isinstance(value, bool) and value > 0:
            if value in seen_samples:
                issues.append(f"duplicate memory sampleSeq {value}: {seen_samples[value]} and {where}")
            else:
                seen_samples[value] = where

    for row_index, row in enumerate(timeline, 1):
        diagnostic = row.get("memoryDiagnostics")
        if not isinstance(diagnostic, dict):
            continue
        if (diagnostic.get("version") != 1 or diagnostic.get("reportId") != report_id
                or diagnostic.get("processEpoch") != process_epoch):
            issues.append(f"timeline row {row_index} diagnostic report/process identity mismatch")
        add_sample(diagnostic.get("sampleSeq"), f"timeline row {row_index}")
    for event in events:
        diagnostic = event.get("memoryDiagnostics")
        if not isinstance(diagnostic, dict):
            continue
        if (diagnostic.get("version") != 1 or diagnostic.get("reportId") != report_id
                or diagnostic.get("processEpoch") != process_epoch):
            issues.append(f"event {event.get('eventId')} diagnostic report/process identity mismatch")
        memory = diagnostic.get("memory")
        if isinstance(memory, dict):
            add_sample(memory.get("sampleSeq"), f"event {event.get('eventId')} memory snapshot")
    return issues


def inspect_archive(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    with zipfile.ZipFile(path) as archive:
        metadata = read_metadata(archive)
        member_names = {name.split("/")[-1] for name in archive.namelist()}
        has_completion_marker = "report.complete" in member_names
        status_document: dict[str, Any] | None = None
        if "report.status.json" in member_names:
            try:
                loaded_status = json.loads(read_member(archive, "report.status.json"))
                if not isinstance(loaded_status, dict):
                    raise ValueError("status is not an object")
                status_document = loaded_status
            except Exception as exc:
                if not has_completion_marker:
                    raise ValueError(f"report.status.json is invalid: {exc}") from exc
        # Only an explicit machine-readable incomplete status may unlock prefix-only parsing.
        # A normal archive with a missing/malformed tail keeps the strict all-or-nothing path.
        allow_incomplete = bool(
            not has_completion_marker and isinstance(status_document, dict)
            and status_document.get("complete") is False
            and status_document.get("hasCompletionMarker") is False)
        timeline, timeline_audit = read_jsonl_audit(
            archive, "timeline.jsonl", allow_incomplete, allow_missing=allow_incomplete)
        events, event_audit = read_jsonl_audit(
            archive, "events.jsonl", allow_incomplete, allow_missing=allow_incomplete)
        missing_jsonl = [audit["file"] for audit in (timeline_audit, event_audit)
                         if audit.get("missing")]
        if len(missing_jsonl) > 1:
            raise ValueError("explicitly marked incomplete draft is missing both timeline.jsonl and "
                             "events.jsonl; the single-missing-JSONL allowance does not cover an empty report")
        if not timeline and not allow_incomplete:
            raise ValueError("timeline.jsonl has no rows")
    if (any(isinstance(row.get("memoryV2"), dict) for row in timeline)
            or (allow_incomplete and metadata.get("schemaVersion") == 2 and "memoryReclaim" not in metadata)):
        detail = parse_v2(metadata, timeline, events, allow_incomplete=allow_incomplete)
    elif "memoryReclaim" in metadata:
        detail = parse_legacy(metadata, timeline, events)
    else:
        raise ValueError("unrecognized report generation: neither memoryV2 nor legacy memoryReclaim")

    identity_issues = diagnostic_identity_issues(metadata, timeline, events)
    if not allow_incomplete:
        if detail.get("duplicateEventIds"):
            raise ValueError("normal archive contains duplicate eventId values")
        if detail.get("eventIdsIncreasing") is False:
            raise ValueError("normal archive eventId order is not strictly increasing")
        if identity_issues:
            raise ValueError("normal archive identity mismatch: " + "; ".join(identity_issues[:3]))
    gaps = list(timeline_audit["gaps"]) + list(event_audit["gaps"])
    if allow_incomplete:
        gaps.append("report.complete is absent and report.status.json explicitly declares an incomplete draft; "
                    "only the trusted complete-record prefix is analyzed")
        gaps.extend(identity_issues)
        detail["answers"] = [
            "explicitly marked incomplete draft: only complete valid prefix records before the first gap are summarized"]
        detail["answers"] += list(detail.get("answers") or [])
        detail["cannotAnswer"] = [
            "explicitly marked incomplete draft: the missing/malformed tail is not zero, complete, or evidence of absence"] + list(detail.get("cannotAnswer") or [])
        for name in missing_jsonl:
            detail["cannotAnswer"].append(
                f"{name} is absent from this explicitly marked incomplete draft; its records are "
                "unknown, not zero, and the other JSONL file is only a trusted prefix")
    if allow_incomplete:
        report_state = str(status_document.get("state") or "incompleteDraft") if status_document else "incompleteDraft"
    elif detail.get("schema") == "legacy-memoryV1-timeline":
        report_state = "legacy"
    elif has_completion_marker:
        report_state = "complete"
    else:
        report_state = "unmarkedV2"
    return {
        "archive": path.name, "bytes": len(raw), "sha256": digest,
        "timelineRows": len(timeline), "eventRows": len(events),
        "reportState": report_state,
        "reportStatus": status_document,
        "integrity": {
            "complete": has_completion_marker,
            "explicitIncompleteDraft": allow_incomplete,
            "trustedPrefixOnly": allow_incomplete,
            "timeline": timeline_audit,
            "events": event_audit,
            "missingJsonl": missing_jsonl,
            "identityIssues": identity_issues,
            "gaps": gaps,
        },
        **detail,
    }


def self_test() -> None:
    # Negative controls are intentionally in-memory, with no original report bytes copied.
    legacy_meta = {"memoryReclaim": {"recent": [{"kind": "crisis", "at": "2026-01-01T00:00:01Z", "beforeBytes": 10, "afterBytes": 8, "gainBytes": 2}]}}
    legacy_rows = [{"at": "2026-01-01T00:00:00Z", "memoryBytes": 9, "connections": 2},
                   {"at": "2026-01-01T00:00:02Z", "memoryBytes": 0},
                   {"at": "2026-01-01T00:00:03Z", "memoryBytes": 7}]
    parsed = parse_legacy(legacy_meta, legacy_rows, [])
    assert parsed["validMemoryRows"] == 2, "zero must not be treated as a valid peak reading"
    assert parsed["missingConnectionsRows"] == 2, "missing connection key must not be filled as zero"
    assert parsed["crisisActions"][0]["nextTimeline"]["memoryBytes"] == 0
    assert parsed["crisisActions"][0]["gainMatchesRawDifference"] is True
    bad_meta = {"memoryReclaim": {"recent": [{"kind": "crisis", "at": "2026-01-01T00:00:01Z", "beforeBytes": 10, "afterBytes": 8, "gainBytes": 1}]}}
    assert parse_legacy(bad_meta, legacy_rows, [])["crisisActions"][0]["gainMatchesRawDifference"] is False
    absent = parse_legacy(legacy_meta, [{"at": "2026-01-01T00:00:00Z", "memoryBytes": None}], [])
    assert absent["validMemoryRows"] == 0 and absent["peakBytes"] is None, "null footprint must remain missing"
    v2 = {"schemaVersion": 2}
    rows = [{"monoMS": 1, "to": "2026-01-01T00:00:01Z", "memoryBytes": 9,
             "memoryV2": {"processStatus": "ok", "goStatus": "ok", "process": {"footprint": 9}, "go": {"objects": 4, "live": 3}}}]
    events = [{"eventId": 1, "t": "reclaim", "kind": "post-close", "stage": "runtime", "monoMS": 1, "operationId": "op", "beforeBytes": 10, "afterBytes": 9, "gainBytes": 1},
              {"eventId": 1, "t": "reclaim", "kind": "post-close", "stage": "runtime", "monoMS": 1, "operationId": "op", "beforeBytes": 10, "afterBytes": 9, "gainBytes": 1}]
    parsed = parse_v2(v2, rows, events)
    assert parsed["duplicateEventIds"] == 1, "duplicate event IDs must be reported"
    assert parsed["operationGroups"][0]["members"][0]["eventId"] == 1
    enhanced_events = [
        {"eventId": 1, "t": "memory-checkpoint", "memoryDiagnostics": {
            "version": 1, "kind": "memory-checkpoint", "checkpoint": "report-start", "generation": "box"}},
        {"eventId": 2, "t": "memory-diagnostic", "memoryDiagnostics": {
            "version": 1, "kind": "oom.reclaim", "actionId": "a", "generation": "box",
            "payload": {"reclaim": {"actionId": "a", "stage": "cache", "beforeBytes": 10,
                                     "afterBytes": 8, "measured": True, "steps": [
                                         {"name": "cache", "executed": True, "outcome": "ran",
                                          "beforeBytes": 10, "afterBytes": 8, "measured": True}]}}}},
        {"eventId": 3, "t": "memory-diagnostic", "memoryDiagnostics": {
            "version": 1, "kind": "oom.rebound", "actionId": "a", "generation": "box", "observationSeq": 2,
            "payload": {"rebound": {"source": "action-end", "event": "first-rise", "baseSource": "executor-afterBytes",
                                    "actionId": "a", "observationSeq": 2, "generation": 1,
                                    "baseFootprintBytes": 8, "footprintBytes": 10, "deltaBytes": 2,
                                    "baseObservationSeq": 0, "closed": False}}}},
        {"eventId": 4, "t": "memory-observation", "memoryDiagnostics": {
            "version": 1, "kind": "memory-observation", "checkpoint": "first-known-idle",
            "observationSeq": 8, "generation": "box", "memory": {"sampleSeq": 9}}},
    ]
    enhanced = parse_v2({**v2, "memoryDiagnostics": {"version": 1}}, rows, enhanced_events)
    assert len(enhanced["producerDiagnostics"]) == 2
    assert enhanced["producerDiagnostics"][0]["reclaim"]["steps"][0]["name"] == "cache"
    assert enhanced["producerDiagnostics"][1]["rebound"]["event"] == "first-rise"
    assert enhanced["diagnosticActionGroups"][0]["actionId"] == "a"
    assert enhanced["checkpointEvents"][0]["checkpoint"] == "report-start"
    assert enhanced["observationEvents"][0]["observationSeq"] == 8
    assert enhanced["observationEvents"][0]["observationSeqNamespace"] == "recorder.sampleSeq"
    assert enhanced["producerDiagnostics"][1]["observationSeqNamespace"] == "oomkiller.poll"
    assert any("reclaim.steps" in item for item in enhanced["answers"])
    assert not any("stage is only the final layer" in item for item in enhanced["cannotAnswer"])
    continuation = parse_v2(
        {**v2, "memoryDiagnostics": {"version": 1, "reportId": "r2", "processEpoch": "p",
                                      "continuationOf": "r1", "continuationGapMs": 7}},
        [{"monoMS": 1, "to": "2026-01-01T00:00:01Z", "memoryBytes": 9,
          "memoryV2": {"processStatus": "ok", "goStatus": "ok", "process": {"footprint": 9},
                       "go": {"objects": 4, "live": 3}}}],
        [{"eventId": 1, "t": "memory-checkpoint", "memoryDiagnostics": {
            "version": 1, "reportId": "r2", "processEpoch": "p", "kind": "memory-checkpoint",
            "checkpoint": "report-start", "memory": {"sampleSeq": 1}}}],
    )
    assert continuation["memoryDiagnosticsMetadata"]["continuationOf"] == "r1"
    assert continuation["memoryDiagnosticsMetadata"]["continuationGapMs"] == 7
    assert any("continuation segment" in item for item in continuation["answers"])
    annotate_continuation_chains([continuation])
    assert continuation["continuationChain"]["truncated"] is True
    assert continuation["continuationChain"]["predecessorAvailable"] is False
    assert any("truncated" in item for item in continuation["cannotAnswer"])
    predecessor = {"memoryDiagnosticsMetadata": {"reportId": "r1"}}
    annotate_continuation_chains([predecessor, continuation])
    assert continuation["continuationChain"]["truncated"] is False
    assert continuation["continuationChain"]["predecessorAvailable"] is True
    # Incomplete-draft controls: only an explicit status document unlocks prefix parsing. Normal
    # archives with malformed JSON or duplicate identities must still be rejected.
    with tempfile.TemporaryDirectory() as directory:
        root = Path(directory)
        meta = {"schemaVersion": 2, "memoryDiagnostics": {"version": 1, "reportId": "r", "processEpoch": "p"}}
        status = {"complete": False, "hasCompletionMarker": False, "inQuarantine": True, "state": "incompleteDraft"}
        event = {"eventId": 1, "t": "memory-checkpoint", "memoryDiagnostics": {
            "version": 1, "reportId": "r", "processEpoch": "p", "kind": "memory-checkpoint",
            "checkpoint": "report-start", "memory": {"sampleSeq": 1}}}
        empty_timeline = root / "empty-timeline-incomplete.zip"
        with zipfile.ZipFile(empty_timeline, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", "")
            archive.writestr("events.jsonl", json.dumps(event) + "\n")
            archive.writestr("report.status.json", json.dumps(status))
        partial = inspect_archive(empty_timeline)
        assert partial["reportState"] == "incompleteDraft"
        assert partial["timelineRows"] == 0 and partial["eventRows"] == 1
        assert partial["integrity"]["explicitIncompleteDraft"] is True
        assert partial["integrity"]["trustedPrefixOnly"] is True
        truncated_events = root / "truncated-events-incomplete.zip"
        with zipfile.ZipFile(truncated_events, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", json.dumps(rows[0]) + "\n")
            archive.writestr("events.jsonl", json.dumps(event) + "\n{\n")
            archive.writestr("report.status.json", json.dumps(status))
        partial = inspect_archive(truncated_events)
        assert partial["reportState"] == "incompleteDraft" and partial["eventRows"] == 1
        assert partial["integrity"]["events"]["valid"] is False
        assert partial["integrity"]["events"]["invalidLine"] == 2
        assert partial["integrity"]["events"]["lastValidLine"] == 1
        assert partial["integrity"]["events"]["trustedPrefixBytes"] == len(json.dumps(event) + "\n")
        # Early stop after the first urgent flush can leave events.jsonl on disk before
        # timeline.jsonl was ever created. The explicit status document permits the single
        # missing JSONL and keeps the events that exist; the gap is named, never zero-filled.
        missing_timeline = root / "missing-timeline-incomplete.zip"
        with zipfile.ZipFile(missing_timeline, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("events.jsonl", json.dumps(event) + "\n")
            archive.writestr("report.status.json", json.dumps(status))
        partial = inspect_archive(missing_timeline)
        assert partial["reportState"] == "incompleteDraft"
        assert partial["timelineRows"] == 0 and partial["eventRows"] == 1
        assert partial["integrity"]["timeline"]["missing"] is True
        assert partial["integrity"]["missingJsonl"] == ["timeline.jsonl"]
        assert any("timeline.jsonl" in gap for gap in partial["integrity"]["gaps"])
        assert any("timeline.jsonl" in item for item in partial["cannotAnswer"])
        missing_events = root / "missing-events-incomplete.zip"
        with zipfile.ZipFile(missing_events, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", json.dumps(rows[0]) + "\n")
            archive.writestr("report.status.json", json.dumps(status))
        partial = inspect_archive(missing_events)
        assert partial["reportState"] == "incompleteDraft"
        assert partial["timelineRows"] == 1 and partial["eventRows"] == 0
        assert partial["integrity"]["events"]["missing"] is True
        assert partial["integrity"]["missingJsonl"] == ["events.jsonl"]
        assert any("events.jsonl" in gap for gap in partial["integrity"]["gaps"])
        assert any("events.jsonl" in item for item in partial["cannotAnswer"])
        both_missing = root / "both-missing-incomplete.zip"
        with zipfile.ZipFile(both_missing, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("report.status.json", json.dumps(status))
        try:
            inspect_archive(both_missing)
            raise AssertionError("explicit draft missing both JSONL members must be rejected")
        except ValueError:
            pass
        # Negative controls: a JSONL member absent from a normal/unmarked archive is still fatal,
        # with or without report.complete. Only an explicit incomplete status grants this tolerance.
        normal_missing_timeline = root / "missing-timeline-normal.zip"
        with zipfile.ZipFile(normal_missing_timeline, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("events.jsonl", json.dumps(event) + "\n")
            archive.writestr("report.complete", "complete")
        try:
            inspect_archive(normal_missing_timeline)
            raise AssertionError("normal archive without timeline.jsonl must be rejected")
        except ValueError:
            pass
        normal_missing_events = root / "missing-events-normal.zip"
        with zipfile.ZipFile(normal_missing_events, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", json.dumps(rows[0]) + "\n")
            archive.writestr("report.complete", "complete")
        try:
            inspect_archive(normal_missing_events)
            raise AssertionError("normal archive without events.jsonl must be rejected")
        except ValueError:
            pass
        unmarked_missing_timeline = root / "missing-timeline-unmarked.zip"
        with zipfile.ZipFile(unmarked_missing_timeline, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("events.jsonl", json.dumps(event) + "\n")
        try:
            inspect_archive(unmarked_missing_timeline)
            raise AssertionError("unmarked archive without timeline.jsonl must be rejected")
        except ValueError:
            pass
        normal_truncated = root / "truncated-normal.zip"
        with zipfile.ZipFile(normal_truncated, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", json.dumps(rows[0]) + "\n")
            archive.writestr("events.jsonl", json.dumps(event) + "\n{\n")
            archive.writestr("report.complete", "complete")
        try:
            inspect_archive(normal_truncated)
            raise AssertionError("normal archive with truncated events must be rejected")
        except ValueError:
            pass
        duplicate_identity = root / "duplicate-normal.zip"
        with zipfile.ZipFile(duplicate_identity, "w") as archive:
            archive.writestr("metadata.json", json.dumps(meta))
            archive.writestr("timeline.jsonl", json.dumps(rows[0]) + "\n")
            archive.writestr("events.jsonl", json.dumps(event) + "\n" + json.dumps(event) + "\n")
            archive.writestr("report.complete", "complete")
        try:
            inspect_archive(duplicate_identity)
            raise AssertionError("normal archive with duplicate identities must be rejected")
        except ValueError:
            pass
    print("self-test PASS: missing-not-zero, legacy gain mismatch, duplicate event ids, no zero-peak erosion, explicit incomplete prefix")


def annotate_continuation_chains(reports: list[dict[str, Any]]) -> None:
    """Mark whether each continuation's predecessor is among the supplied reports.

    Retention may prune old continuation segments while the newest report's continuationOf
    still points at the removed reportId. A single archive cannot prove that its predecessor
    exists; absence from the supplied set therefore means the chain is truncated (pruned or not
    supplied), never a complete lineage.
    """
    by_report_id: dict[str, dict[str, Any]] = {}
    for report in reports:
        md = report.get("memoryDiagnosticsMetadata")
        if isinstance(md, dict):
            report_id = md.get("reportId")
            if isinstance(report_id, str) and report_id:
                by_report_id[report_id] = report
    for report in reports:
        md = report.get("memoryDiagnosticsMetadata")
        if not isinstance(md, dict):
            continue
        continuation_of = md.get("continuationOf")
        if not continuation_of:
            report["continuationChain"] = {"isContinuation": False, "truncated": False}
            continue
        predecessor_available = continuation_of in by_report_id
        report["continuationChain"] = {
            "isContinuation": True,
            "continuationOf": continuation_of,
            "predecessorAvailable": predecessor_available,
            "truncated": not predecessor_available,
        }
        if not predecessor_available:
            cannot = report.setdefault("cannotAnswer", [])
            if isinstance(cannot, list):
                cannot.append(
                    "the predecessor reportId %s named by continuationOf is not among the provided archives; "
                    "it may have been removed by retention or merely not supplied. This continuation chain is truncated, not a complete lineage."
                    % continuation_of
                )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("archives", nargs="*", type=Path)
    parser.add_argument("--out", type=Path)
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
    results = []
    for archive in args.archives:
        try:
            results.append(inspect_archive(archive))
        except Exception as exc:
            print(f"ERROR {archive.name}: {exc}", file=sys.stderr)
            return 2
    annotate_continuation_chains(results)
    output = json.dumps({"schema": "jjb-mem-diag-recalc-v1", "reports": results}, ensure_ascii=False, indent=2) + "\n"
    if args.out:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(output, encoding="utf-8")
    else:
        sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
