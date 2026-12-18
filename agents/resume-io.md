# Resume a transfer

Identify what the count measures and who holds the remaining bytes before retrying.

| Operation | Next action |
|---|---|
| [CopyN](../example_copyn_test.go) | Subtract each count once. For a 13-byte message, two calls that write 5 bytes each leave 3 to request. |
| [Copy](../README.md#partial-writes) | On a partial write with a semantic signal, the generic loop tries to rewind the source. After `ErrNoSeeker`, the suffix is lost to the copy. To retain it on a nonseekable source, use `CopyPolicy` from the start and select `PolicyRetry` for the exact signal. Delegated `WriteTo` and `ReadFrom` methods handle their own recovery. |
| [TeeReader and TeeWriter](../tee.go) | `n` measures the source read or primary write. Process the bytes read or resume writing at `p[n:]`. Recover any missing mirror bytes separately. |
| [WriteStep](../write_step.go) | `Observation` reports one write. If `Next` returns a zero wait, its count is the final total, even when the writer accepted the last byte with `ErrWouldBlock`. Otherwise arm the wait and let the step write the suffix. |

Choose who waits. A [copy policy](../examples/policy.go) can wait inside the call. An event loop can [arm a pending step](../example_await_test.go) and return. The trigger must cover wakes during registration. A successful `Signal.Deliver` enqueues one `Ready`, possibly before `Arm` returns. Only one worker can claim it with `TryResume`.

Check that a partial transfer followed by a wake delivers each byte once and leaves the next message unread. Run `go test -timeout=120s -run '^ExampleCopyN$' .` from the module root.
