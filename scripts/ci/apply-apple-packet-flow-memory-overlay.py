#!/usr/bin/env python3
"""Install the optional Apple PacketFlow memory receiver adapter into a pinned checkout.

Usage: apply-apple-packet-flow-memory-overlay.py <apple-client-dir>

The Apple source at 890634cc already contains the optional local receiver. The generated sing-ffi
binding (Libbox) declares a *different, nominal* callback protocol using generated value types.
This overlay adds the tiny explicit adapter and attaches it to the CommandServer after creation.
It changes only the build working tree; the Apple gitlink/commit remains untouched. Every anchor
is exact and the operation is idempotent. A checkout without the receiver (or a partially patched
working tree) fails closed rather than continuing with an unwired receiver.
"""

from __future__ import annotations

import sys
from pathlib import Path


ADAPTER_REL = Path("Library/Network/PacketFlowMemoryControlAdapter.swift")
PROVIDER_REL = Path("Library/Network/ExtensionProvider.swift")
POLICY_REL = Path("Library/Network/PacketFlowPolicy.swift")
RECEIVER_REL = Path("Library/Network/ExtensionMemoryControl.swift")

PROPERTY_MARKER = (
    "    private var packetFlowMemoryControlAdapter: PacketFlowMemoryControlAdapter?\n"
)
PROPERTY_ANCHOR = (
    "    private var tunFailureReporter: TunFailureReporter?\n"
    "\n"
    "    /// Whether this session's starts should force the PacketFlow fallback.\n"
)
PROPERTY_BLOCK = (
    "    private var tunFailureReporter: TunFailureReporter?\n"
    "\n"
    "    /// Strong owner for the generated optional PacketFlow memory bridge callback. The Go\n"
    "    /// command server stores a callback; this keeps the Swift adapter (and its receiver\n"
    "    /// reference to this provider's platform interface) alive for the session.\n"
    "    private var packetFlowMemoryControlAdapter: PacketFlowMemoryControlAdapter?\n"
    "\n"
    "    /// Whether this session's starts should force the PacketFlow fallback.\n"
)

ATTACH_MARKER = "        commandServer?.setPacketFlowMemoryControlBridge(packetFlowMemoryAdapter)\n"
ATTACH_ANCHOR = (
    "        do {\n"
    "            commandServer = try newCommandServer(platformInterface, platformInterface)\n"
    "        } catch {\n"
    '            throw ExtensionStartupError("(packet-tunnel): create command server error: \\(error.localizedDescription)")\n'
    "        }\n"
    "        // The reporter is attached BEFORE the server starts serving: `commandServer.start()` is\n"
)
ATTACH_BLOCK = (
    "        do {\n"
    "            commandServer = try newCommandServer(platformInterface, platformInterface)\n"
    "        } catch {\n"
    '            throw ExtensionStartupError("(packet-tunnel): create command server error: \\(error.localizedDescription)")\n'
    "        }\n"
    "        // M09: the generated Libbox callback protocol uses Libbox value types. This explicit\n"
    "        // adapter forwards to the Apple-local optional receiver and keeps the callback alive.\n"
    "        let packetFlowMemoryAdapter = PacketFlowMemoryControlAdapter(platformInterface)\n"
    "        commandServer?.setPacketFlowMemoryControlBridge(packetFlowMemoryAdapter)\n"
    "        packetFlowMemoryControlAdapter = packetFlowMemoryAdapter\n"
    "\n"
    "        // The reporter is attached BEFORE the server starts serving: `commandServer.start()` is\n"
)


def fail(message: str) -> None:
    print(f"apply-apple-packet-flow-memory-overlay: {message}", file=sys.stderr)
    raise SystemExit(1)


def read(path: Path) -> str:
    try:
        return path.read_text(encoding="utf-8")
    except OSError as error:
        fail(f"cannot read {path}: {error}")
        raise AssertionError("unreachable")


def write(path: Path, content: str) -> None:
    with path.open("w", encoding="utf-8", newline="\n") as output:
        output.write(content)


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: apply-apple-packet-flow-memory-overlay.py <apple-client-dir>", file=sys.stderr)
        return 2
    root = Path(sys.argv[1])
    if not root.is_dir():
        fail(f"Apple client directory does not exist: {root}")

    policy = read(root / POLICY_REL)
    receiver = read(root / RECEIVER_REL)
    if "public protocol PacketFlowMemoryControlReceiver: AnyObject" not in policy:
        fail("the Apple PacketFlowPolicy.swift does not define PacketFlowMemoryControlReceiver")
    if "extension ExtensionPlatformInterface: PacketFlowMemoryControlReceiver" not in receiver:
        fail("the Apple ExtensionMemoryControl.swift does not expose the optional receiver")

    provider_path = root / PROVIDER_REL
    provider = read(provider_path)
    has_property = PROPERTY_MARKER in provider
    has_attach = ATTACH_MARKER in provider
    if has_property != has_attach:
        fail("ExtensionProvider is only partially wired for the PacketFlow memory receiver")
    if not has_property:
        if provider.count(PROPERTY_ANCHOR) != 1 or provider.count(ATTACH_ANCHOR) != 1:
            fail("ExtensionProvider anchors are missing or ambiguous; the pinned Apple source changed")

    adapter_path = root / ADAPTER_REL
    template_path = Path(__file__).resolve().parent / "apple-overlays" / "PacketFlowMemoryControlAdapter.swift"
    template = read(template_path)
    if adapter_path.exists():
        if adapter_path.read_text(encoding="utf-8") != template:
            fail(f"{ADAPTER_REL} exists but is not this overlay's exact adapter")
    else:
        adapter_path.parent.mkdir(parents=True, exist_ok=True)
        write(adapter_path, template)

    if not has_property:
        provider = provider.replace(PROPERTY_ANCHOR, PROPERTY_BLOCK, 1)
        provider = provider.replace(ATTACH_ANCHOR, ATTACH_BLOCK, 1)
        write(provider_path, provider)

    final_provider = read(provider_path)
    if final_provider.count(PROPERTY_MARKER) != 1 or final_provider.count(ATTACH_MARKER) != 1:
        fail("post-check failed: adapter property/attachment must each occur exactly once")
    if adapter_path.read_text(encoding="utf-8") != template:
        fail("post-check failed: adapter file was not installed exactly")
    print(
        "overlay [packet-flow-memory]: optional Swift receiver adapter attached "
        f"({ADAPTER_REL}, ExtensionProvider command-server registration)"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
