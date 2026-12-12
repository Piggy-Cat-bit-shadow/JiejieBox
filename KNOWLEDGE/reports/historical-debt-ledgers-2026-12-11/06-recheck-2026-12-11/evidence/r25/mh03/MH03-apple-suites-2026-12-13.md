# MH03-AppleUI — the client's Swift suites, on a Mac, with counts

Run 49009271083 on 	esting (client-apple.yml, uild_macos=true, uild_ios=false, un_apple_tests=true),
macOS job: success. The suites are the Apple UI half that MH03 was split on, and they report their own counts:

  screen-state         0 failures   49 tests   0 skipped   PASS
  subscription-usage   0 failures   66 tests   5 skipped   PASS
  quota-caption        0 failures   10 tests   0 skipped   PASS

Each suite ran through its own runner script with exit 0 and a log under dist/apple-tests/. The same run also
built Libbox and the unsigned DMG, so the suites ran inside a job that built the product rather than in isolation.

What this does and does not cover: the suites are the Swift unit suites of the pinned client (12ba0aef8), run on
the self-hosted macOS runner. They are not a real-device UI session: no physical device, no gesture or screenshot
verification, and the earlier iOS-only client layer is still skipped in a macOS-only job (the run says
"PARTIAL: ... 1 client layer(s) were SKIPPED"). MH03-AppleUI's question - can the Apple UI half run at all - is
answered; a device-level UI claim is not made.
