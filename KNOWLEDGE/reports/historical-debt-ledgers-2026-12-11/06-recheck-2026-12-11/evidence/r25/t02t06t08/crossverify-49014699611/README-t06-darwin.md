# T06's Darwin arm: five park/timer tests, on the project's own Mac

Run 49014699611, job "T06 park/timer tests on the self-hosted Mac" - success.

    --- PASS: TestMemoryIOArmWaitDeadlineRearmsOnlyWhenTheInstantChanges (0.00s)
    --- PASS: TestMemoryIOWaitReturnsAtTheArmedDeadline (0.06s)
    --- PASS: TestGoEngineParkDoesNotCreateOrStopTheDeviceTimer (0.00s)
    --- PASS: TestGoEngineCloseIsNotHeldUpByAParkedDeadline (0.00s)
    --- PASS: TestGoEngineReadRetryParksInsteadOfSleeping (0.81s)
    ok  github.com/sagernet/sing-tun  1.283s

The fork was checked out at fddf7d98b2956cf4a0e9c148e089716e69366942 (dev's head) and the tests ran on Darwin; they
exercise the parked-wait and read-retry work over the memory device, so they need neither a TUN device nor a phone.
This is the Darwin evidence T06 was missing.

The same run's ubuntu leg reports device-capable=false with the fork's own probe (TUNSETIFF: operation not
permitted): a hosted Linux runner cannot create the device, so the full-suite evidence for Linux stays the local WSL
root run (475.9s, all green) rather than a hosted red that says nothing about the code.
