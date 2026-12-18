# iox

Use `iox` with Go 1.27 or later for nonblocking I/O through `io.Reader` and `io.Writer`. [Follow one copy across three calls](README.md#installation-and-example).

Account for `n` first, even on failure. Use `Classify(err)` to decide what comes next. On `ErrMore`, keep observing the operation. On `ErrWouldBlock`, wait for readiness before retrying outstanding work. `Classify` recognizes wrapped signals and gives `ErrWouldBlock` precedence. Copy and tee policies dispatch on exact sentinels.

Before you [resume a transfer](agents/resume-io.md), check who holds the remaining bytes. For a recoverable `CopyN`, request only the outstanding count. A pending [`WriteStep`](example_write_step_test.go) retains the suffix. Arm only a nonzero wait from `Next`. Keep the input slice valid and unmodified until completion or successful withdrawal.

From the module root, run `go vet ./...` and `go test -race -timeout=120s ./...`. The [benchmark instructions](README.md#benchmarks) cover local copy and allocation measurements.
