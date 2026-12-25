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
                                  "ActualCapacityObserved", "CopyOwnersObserved", "EstimateBasis") if key in copy}
        summary["disposal"] = {key: disposal.get(key) for key in
                               ("Pending", "Queue", "InFlight", "Condemned", "Syncing", "Admitted",
                                "Backlog", "CloseReturnedTotal", "WorkerRunning") if key in disposal}
        dns = box.get("DNS") if isinstance(box.get("DNS"), dict) else {}
        summary["dns"] = {"cacheAvailable": dns.get("CacheAvailable"),
                          "historyAvailable": dns.get("HistoryAvailable"),
                          "cache": dns.get("Cache"), "history": dns.get("History")}
        tun = box.get("TUN") if isinstance(box.get("TUN"), dict) else {}
        holders = tun.get("Holders") if isinstance(tun.get("Holders"), list) else None
        summary["tun"] = {"holdersKnown": holders is not None, "holderCount": None if holders is None else len(holders)}
        summary["xhttpUpload"] = box.get("XHTTPUpload")
        summary["datagramUpload"] = box.get("DatagramUpload")
        summary["catalog"] = box.get("Catalog")
        summary["residencyOwners"] = box.get("ResidencyOwners")
        summary["residencyObjects"] = box.get("ResidencyObjects")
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


def parse_v2(metadata: dict[str, Any], timeline: list[dict[str, Any]], events: list[dict[str, Any]]) -> dict[str, Any]:
    if metadata.get("schemaVersion") != 2:
        raise ValueError("memoryV2 timeline without schemaVersion 2")
    if any("memoryV2" in row and not isinstance(row["memoryV2"], dict) for row in timeline):
        raise ValueError("memoryV2 present but not an object")
    readable = valid_power_v2_rows(timeline)
    if not readable:
        raise ValueError("v2 report has no valid process footprint rows")
    peak_row = max(readable, key=lambda r: r["memoryBytes"])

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
        "peakBytes": peak_row.get("memoryBytes"), "peakMiB": mib(peak_row.get("memoryBytes")),
        "peakMonoMS": peak_row.get("monoMS"),
        "missingConnectionsRows": sum("trackedActiveConnections" not in row for row in timeline),
        "maxTrackedActiveConnections": max((row["trackedActiveConnections"] for row in timeline if isinstance(row.get("trackedActiveConnections"), int)), default=None),
        "minimumKnownConnections": min((row["trackedActiveConnections"] for row in timeline if isinstance(row.get("trackedActiveConnections"), int)), default=None),
        "duplicateEventIds": len(event_ids) - len(set(event_ids)),
        "eventIdsIncreasing": all(a < b for a, b in zip(event_ids, event_ids[1:])) if len(event_ids) > 1 else None,
        "samplingPlan": metadata.get("samplingPlan"),
        "samplingStats": metadata.get("samplingStats"),
        "first": view(readable[0]), "last": view(readable[-1]),
        "resourceSnapshots": [resource_snapshot_summary(row["resourceSnapshot"])
                              for row in timeline if isinstance(row.get("resourceSnapshot"), dict)],
        "operationGroups": groups,
        "checkpointEvents": [{
            "eventId": event.get("eventId"), "checkpoint": event["memoryDiagnostics"].get("checkpoint"),
            "generation": event["memoryDiagnostics"].get("generation"),
            "observedMonoMS": event["memoryDiagnostics"].get("observedMonoMS"),
            "memorySampleSeq": (event["memoryDiagnostics"].get("memory") or {}).get("sampleSeq"),
            "completeness": event["memoryDiagnostics"].get("completeness"),
        } for event in events if isinstance(event.get("memoryDiagnostics"), dict)
            and event["memoryDiagnostics"].get("kind") == "memory-checkpoint"],
        "observationEvents": [{
            "eventId": event.get("eventId"), "name": event["memoryDiagnostics"].get("checkpoint"),
            "generation": event["memoryDiagnostics"].get("generation"),
            "operationIdPresent": bool(event["memoryDiagnostics"].get("operationId")),
            "memorySampleSeq": (event["memoryDiagnostics"].get("memory") or {}).get("sampleSeq"),
        } for event in events if isinstance(event.get("memoryDiagnostics"), dict)
            and event["memoryDiagnostics"].get("kind") == "memory-observation"],
        "producerDiagnosticKinds": diagnosticKinds,
        "postClosePresent": any(e.get("kind") == "post-close" for e in events),
        "crisisTableCovered": False,
        "answers": [
            "exact byte readings, sample start/monotonic offsets, Go status and classes, process footprint",
            "close-all request/traversal/reclaim correlation by operationId and eventId",
            "tracked connection count when key is present; missing stays missing",
            "sampling plan/statistics and intentional burst windows",
        ],
        "cannotAnswer": [
            "per-layer execution; legacy reclaim.stage is only the final layer",
            "causal attribution of a footprint rise to an owner without resource checkpoint/rebound records",
            "whether a missing connection count means zero; absent key is not evidence",
            "whether every useful reclaim event survived before an abrupt process death",
            "a first baseline equal to recorder Start; the first periodic row is already delayed and is not that checkpoint",
        ],
    }


def inspect_archive(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    with zipfile.ZipFile(path) as archive:
        metadata = read_metadata(archive)
        timeline = read_jsonl(archive, "timeline.jsonl")
        events = read_jsonl(archive, "events.jsonl")
        if not timeline:
            raise ValueError("timeline.jsonl has no rows")
    if any(isinstance(row.get("memoryV2"), dict) for row in timeline):
        detail = parse_v2(metadata, timeline, events)
    elif "memoryReclaim" in metadata:
        detail = parse_legacy(metadata, timeline, events)
    else:
        raise ValueError("unrecognized report generation: neither memoryV2 nor legacy memoryReclaim")
    return {
        "archive": path.name, "bytes": len(raw), "sha256": digest,
        "timelineRows": len(timeline), "eventRows": len(events),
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
    print("self-test PASS: missing-not-zero, legacy gain mismatch, duplicate event ids, no zero-peak erosion")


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
    output = json.dumps({"schema": "jjb-mem-diag-recalc-v1", "reports": results}, ensure_ascii=False, indent=2) + "\n"
    if args.out:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(output, encoding="utf-8")
    else:
        sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
