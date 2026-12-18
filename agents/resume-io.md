# Resume a transfer

Identify what the count measures and who holds the remaining bytes before retrying.

| Operation | Next action |
|---|---|
| [CopyN](../example_copyn_test.go) | Subtract each count once. For a 13-byte message, two calls that write 5 bytes each leave 3 to request. |
| [Copy](../README.md#partial-writes) | On a partial write with a semantic signal, the generic loop tries to rewind the source. After `ErrNoSeeker`, the suffix is lost to the copy. To retain it on a nonseekable source, use `CopyPolicy` from the start and select `PolicyRetry` for the exact signal. Delegated `WriteTo` and `ReadFrom` methods handle their own recovery. |
| [TeeReader and TeeWriter](../tee.go) | `n` measures the source read or primary write. Process the bytes read or resume writing at `p[n:]`. Recover any missing mirror bytes separately. |
| [WriteStep](../example_write_step_test.go) | `Observation` reports one write. If `Next` returns a nonzero wait, arm it and let the step write the suffix. A zero wait ends the operation even on `ErrWouldBlock`. The final count already includes the bytes from earlier writes. |

Choose who waits. A [copy policy](../examples/policy.go) can wait inside the call. An event loop can [arm a pending step](../example_await_test.go) and return. The trigger must cover wakes during registration. A successful `Signal.Deliver` enqueues one `Ready`, possibly before `Arm` returns. Only one worker can claim it with `TryResume`.

Run `go test -timeout=120s -run '^Example(CopyN|WriteStep)$' .` from the module root. Check that `CopyN` leaves the next message unread and `WriteStep` sends each byte once.
