#!/usr/bin/env python3
"""Self-test for the pinned Apple PacketFlow memory receiver adapter overlay."""

from __future__ import annotations

import importlib.util
import subprocess
import sys
import tempfile
from pathlib import Path


HERE = Path(__file__).resolve().parent
OVERLAY = HERE / "apply-apple-packet-flow-memory-overlay.py"


def load_overlay():
    spec = importlib.util.spec_from_file_location("apple_packet_flow_memory_overlay", OVERLAY)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


def fixture(root: Path, *, bad_attach_anchor: bool = False) -> None:
    network = root / "Library" / "Network"
    network.mkdir(parents=True)
    (network / "PacketFlowPolicy.swift").write_text(
        "public protocol PacketFlowMemoryControlReceiver: AnyObject {}\n", encoding="utf-8"
    )
    (network / "ExtensionMemoryControl.swift").write_text(
        "extension ExtensionPlatformInterface: PacketFlowMemoryControlReceiver {}\n", encoding="utf-8"
    )
    overlay = load_overlay()
    provider = "import Foundation\n\nclass ExtensionProvider {\n"
    provider += overlay.PROPERTY_ANCHOR
    provider += "}\n"
    provider += "func start() {\n"
    provider += overlay.ATTACH_ANCHOR
    provider += "}\n"
    if bad_attach_anchor:
        provider = provider.replace("create command server error", "changed error")
    (network / "ExtensionProvider.swift").write_text(provider, encoding="utf-8")


def run(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, str(OVERLAY), str(root)], text=True, capture_output=True)


def main() -> int:
    with tempfile.TemporaryDirectory() as temporary:
        good = Path(temporary) / "good"
        fixture(good)
        first = run(good)
        if first.returncode != 0:
            print(first.stdout, first.stderr, file=sys.stderr)
            return 1
        adapter = good / "Library" / "Network" / "PacketFlowMemoryControlAdapter.swift"
        template = HERE / "apple-overlays" / "PacketFlowMemoryControlAdapter.swift"
        if adapter.read_bytes() != template.read_bytes():
            print("overlay wrote a different adapter than the template", file=sys.stderr)
            return 1
        provider = (good / "Library" / "Network" / "ExtensionProvider.swift").read_text(encoding="utf-8")
        if provider.count("private var packetFlowMemoryControlAdapter:") != 1:
            print("adapter property was not installed exactly once", file=sys.stderr)
            return 1
        if provider.count("setPacketFlowMemoryControlBridge(packetFlowMemoryAdapter)") != 1:
            print("bridge attachment was not installed exactly once", file=sys.stderr)
            return 1
        if "PacketFlowMemoryControlAdapter(platformInterface)" not in provider:
            print("adapter construction is missing", file=sys.stderr)
            return 1
        second = run(good)
        if second.returncode != 0:
            print("second overlay run is not idempotent:", second.stderr, file=sys.stderr)
            return 1
        if (good / "Library" / "Network" / "ExtensionProvider.swift").read_text(encoding="utf-8") != provider:
            print("second overlay run changed the provider again", file=sys.stderr)
            return 1

        bad = Path(temporary) / "bad"
        fixture(bad, bad_attach_anchor=True)
        refused = run(bad)
        if refused.returncode == 0:
            print("overlay accepted a changed provider anchor", file=sys.stderr)
            return 1
        if (bad / "Library" / "Network" / "PacketFlowMemoryControlAdapter.swift").exists():
            print("overlay wrote an adapter before validating all anchors", file=sys.stderr)
            return 1

        missing_receiver = Path(temporary) / "missing-receiver"
        fixture(missing_receiver)
        (missing_receiver / "Library" / "Network" / "ExtensionMemoryControl.swift").write_text(
            "// no receiver here\n", encoding="utf-8"
        )
        if run(missing_receiver).returncode == 0:
            print("overlay accepted a client without the S3 optional receiver", file=sys.stderr)
            return 1

    print("PASS: Apple PacketFlow memory overlay applies once, is idempotent, and fails closed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
