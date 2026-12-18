// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package iox_test

import (
	"fmt"

	"code.hybscloud.com/iox"
)

// sendBuffer reports ErrWouldBlock whenever a write fills the buffer,
// even if the last byte fits.
type sendBuffer struct {
	data     []byte
	writable iox.Signal[struct{}]
}

func (b *sendBuffer) Write(p []byte) (int, error) {
	n := min(len(p), cap(b.data)-len(b.data))
	b.data = append(b.data, p[:n]...)
	if len(b.data) == cap(b.data) {
		return n, iox.ErrWouldBlock
	}
	return n, nil
}

func (b *sendBuffer) Arm(_ iox.Ticket, writable iox.Signal[struct{}]) error {
	b.writable = writable
	return nil
}

// Both writes report ErrWouldBlock. Only the first leaves bytes to send.
func ExampleWriteStep() {
	dst := &sendBuffer{data: make([]byte, 0, 2)}
	step := iox.WriteStep(dst, []byte("ping"), iox.Ticket{Demand: 1}, dst)
	for {
		call, _ := step.Observation()
		fmt.Printf("accepted %q (%d, %v)\n", dst.data, call.N, iox.Classify(call.Err))

		total, err, wait := step.Next()
		if wait.IsZero() {
			fmt.Println("total", total, iox.Classify(err))
			return
		}

		// Only this goroutine frees space, so a wake cannot race with Arm.
		var ready iox.Ready[int64]
		if err := wait.Arm(func(r iox.Ready[int64]) { ready = r }); err != nil {
			panic(err)
		}
		fmt.Println("wait for space")

		// Simulate the consumer draining the buffer and signaling readiness.
		dst.data = dst.data[:0]
		if !dst.writable.Deliver(struct{}{}) {
			return
		}
		next, ok := ready.TryResume()
		if !ok {
			return
		}
		step = next
	}
	// Output:
	// accepted "pi" (2, WouldBlock)
	// wait for space
	// accepted "ng" (2, WouldBlock)
	// total 4 WouldBlock
}
