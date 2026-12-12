# The Windows idle failure, attributed in three phases (R49)

Same machine, elevated, fork at fddf7d9, temporary frame log (reverted afterwards).

## Phase 1 - an EMPTY interface: 96 frames in 5 s
No test session exists at all, and the device still receives:

    v6 proto=0  :::14848     -> ff02::16:1282   len=76     (IPv6 MLD report)
    v4 proto=2  198.18.0.9   -> 224.0.0.22      len=40     (IGMPv3 report)
    v4 proto=17 198.18.0.9:137 -> 198.18.0.15:137 len=96   (NetBIOS name service)

## Phase 2 - a session kept open: 102 frames AFTER the last reply
    client=198.18.0.17:56878  destination=198.18.0.18:20001
    the first frame after the reply is the test's own flow, then the same IGMP/NetBIOS/MLD background

## Phase 3 - the session closed: 102 frames after the close
The background continues at the same rate; nothing it produces belongs to the closed session.

## What that decides
The idle test's premise - "no native I/O" - is false on a Windows host: the interface carries the operating
system's own chatter (MLD, IGMP, NetBIOS) whether or not the test has a session. The engine therefore keeps its read
pool warm because reads really are happening, and the pooled buffers the test sees are the engine's normal response
to traffic, not a leak.

So the fix belongs to the fixture's isolation, not to the shared reclaim path: the test has to count only the
traffic of its own flow. That is the branch the adjudication named as "若空接口也持续收到同类帧，就隔离夹具的背景流量".
