# PW08 — the delivery order, read on the device from the client's own lines

Date: 2026-12-12 (Asia/Shanghai). Emulator `dsh36` (Android 16 / API 36), debug build of the client at
`12ba0aef8`, packaged with the **locked** AARs (no core rebuild).

## The observation point

The client now records every platform fact at the point it crosses into the core, on one debug tag
(`BoxService`), each line carrying the pid, the process's monotonic clock, the event and its value:

```
platform-fact pid=5627 t=83614041800ns trim.callback=10     the SYSTEM delivered onTrimMemory
platform-fact pid=5627 t=83616669200ns trim.invoke=10       the level handed to libbox, unchanged
platform-fact pid=5627 t=83617196200ns trim.return=true     libbox accepted it
```

`trim.callback` is recorded on the platform's own thread before the executor hop, so a fact that the system
delivered and the client dropped (`trim.dropped=no-platform-events`) cannot look like one that was never
delivered. Screen and foreground facts are recorded at their own call sites with `invoke`/`return` pairs.

## One captured run (`evidence/fix-l1/g12-rspw/PW08/android-order.log`)

```
WITNESS target_pid=6069
WITNESS trim_level_before=0
WITNESS trim_injection=RUNNING_LOW rc=0 raw=rc=0
WITNESS captured_sequence=screen:off app:background app:foreground screen:on trim:progressive \
                           screen:off app:background app:foreground screen:on \
                           screen:off app:background app:foreground screen:on
```

So the order this device produces for a screen-off cycle is: **screen off reaches the client, the app goes to
the background, it comes back to the foreground, the screen reports on** — and the trim, when injected, arrives
**after** that cycle. The later injections in the same run were refused (`rc=255`) because the process level had
already risen to 10, which is the Android 16 rule the previous round measured: a trim must be **higher** than the
current level to be injected.

The origin is recorded: `trim_injection=… rc=0` means the trim was **shell-injected**, not produced by the
system's own memory pressure.

## Provenance of the artifacts

| Artifact | Identity |
| --- | --- |
| client commit | `12ba0aef8cc3473ec52c139bd2cb8e148a02c20a` |
| `libbox.aar` (arm64, locked) | `8b828145800dac72290cc01c263a0dc7ba4362e3d3d00c0c263d3f652ba52fb8` |
| `libbox-legacy.aar` (locked) | `507196479d944c2ed6500ae92f18231207d9b3651f508b21277c461064a75c3f` |
| `libbox-x86_64.aar` (locked) | `aebbd0895094f63953d4d7176c179d91ea876470073f6a65e8181db2f02c173e` |
| `libbox-legacy-x86_64.aar` (locked) | `7fc70f3982c0433a051d686586307cba104a637b72e6f9f35f26e8830ae5b094` |
| test APK (`JiejieBox-0.1.60-x86_64-debug.apk`) | `ad1022031a668fc240e71a295f25c43192ce0ed1d0964da97ce806805ac1d390` (72 743 071 bytes) |

The four AAR digests are the ones `libbox.lock.properties` pins (arm64 from run `48838373089`, x86_64 from run
`48841704604`, both at core commit `9f5ee83dd`), verified with SHA-256 before the build. The release APK on the
device from the previous round stays as the environment-probe evidence; this debug build is the isolated one that
carries the recording.

## What the Go side adds

`common/runtimecoord`'s convergence table already covers orderings, and this capture adds one the table did not
have: **screen-off → app-background → app-foreground → screen-on → trim**. The table gains that row, so the
device's observed order is one the convergence test asserts rather than a line in a log nobody checks.
