#!/usr/bin/env python3
"""Self-test for the pinned Apple PacketFlow memory receiver adapter overlay."""

from __future__ import annotations

import importlib.util
import re
import subprocess
import sys
import tempfile
from pathlib import Path


HERE = Path(__file__).resolve().parent
OVERLAY = HERE / "apply-apple-packet-flow-memory-overlay.py"
REPO = HERE.parent.parent
GO_CONTROL = REPO / "experimental" / "libbox" / "packet_flow_memory_control.go"


def go_interface_methods(source: str, interface_name: str) -> list[str]:
    """Method names declared in one Go interface (the generated Swift protocol mirrors them)."""
    match = re.search(r"type " + re.escape(interface_name) + r" interface \{(.*?)\n\}", source, re.S)
    if match is None:
        raise SystemExit(f"cannot find Go interface {interface_name}")
    return re.findall(r"^\s*([A-Z][A-Za-z0-9]*)\(", match.group(1), re.M)


def go_struct_fields(source: str, struct_name: str) -> list[str]:
    """Field names declared in one Go struct (the generated Swift struct mirrors them)."""
    match = re.search(r"type " + re.escape(struct_name) + r" struct \{(.*?)\n\}", source, re.S)
    if match is None:
        raise SystemExit(f"cannot find Go struct {struct_name}")
    fields: list[str] = []
    for line in match.group(1).splitlines():
        line = line.strip()
        if not line or line.startswith("//"):
            continue
        fields.append(line.split()[0])
    return fields


def swift_name(name: str) -> str:
    return name[:1].lower() + name[1:]


def assert_adapter_matches_go(template: str) -> None:
    """The manually maintained overlay must mirror every optional bridge method and snapshot field."""
    source = GO_CONTROL.read_text(encoding="utf-8")
    methods = go_interface_methods(source, "PacketFlowMemoryControlBridge")
    for method in methods:
        if f"func {swift_name(method)}(" not in template:
            raise SystemExit(f"adapter template does not implement Go bridge method {method}")
    if "ReadPacketFlowMemorySnapshot" not in methods:
        raise SystemExit("the Go optional bridge no longer exposes the snapshot read")
    fields = go_struct_fields(source, "PacketFlowMemorySnapshot")
    for field in fields:
        if f"{swift_name(field)}:" not in template:
            raise SystemExit(f"adapter template does not map snapshot field {field}")
    for reason in ("bridgeUnavailable", "staleGeneration", "invalidGeneration"):
        if reason not in template:
            raise SystemExit(f"adapter template does not report the explicit {reason} state")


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
        assert_adapter_matches_go(template.read_text(encoding="utf-8"))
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

        # Restore the pre-overlay work tree (what checkout/clean does for the pinned Apple submodule)
        # and apply again: the overlay is a repeatable working-tree operation, not a new baseline.
        original_provider = (
            "import Foundation\n\nclass ExtensionProvider {\n"
            + load_overlay().PROPERTY_ANCHOR
            + "}\n"
            + "func start() {\n"
            + load_overlay().ATTACH_ANCHOR
            + "}\n"
        )
        (good / "Library" / "Network" / "ExtensionProvider.swift").write_text(original_provider, encoding="utf-8")
        adapter.unlink()
        restored = run(good)
        if restored.returncode != 0:
            print("overlay did not apply after restoring the work tree:", restored.stderr, file=sys.stderr)
            return 1
        if adapter.read_bytes() != template.read_bytes() or (
            good / "Library" / "Network" / "ExtensionProvider.swift"
        ).read_text(encoding="utf-8") != provider:
            print("apply after restore did not reproduce the generated files", file=sys.stderr)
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
