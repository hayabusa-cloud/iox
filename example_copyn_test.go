// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package iox_test

import (
	"bytes"
	"fmt"

	"code.hybscloud.com/iox"
)

// queuedInput reports ErrMore when another chunk is ready and ErrWouldBlock
// when the queue is empty. A short read leaves the suffix at the front.
type queuedInput struct{ chunks []string }

func (r *queuedInput) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(r.chunks) == 0 {
		return 0, iox.ErrWouldBlock
	}
	n := copy(p, r.chunks[0])
	r.chunks[0] = r.chunks[0][n:]
	if r.chunks[0] != "" {
		return n, nil
	}
	r.chunks = r.chunks[1:]
	if len(r.chunks) > 0 {
		return n, iox.ErrMore
	}
	return n, nil
}

// Copy one 13-byte message even when the next message arrives with its tail.
func ExampleCopyN() {
	src := &queuedInput{chunks: []string{"hello", "world"}}
	var dst bytes.Buffer
	remaining := int64(13)
	for remaining > 0 {
		n, err := iox.CopyN(&dst, src, remaining)
		remaining -= n
		outcome := iox.Classify(err)
		fmt.Printf("%d %v, %d left\n", n, outcome, remaining)

		switch outcome {
		case iox.OutcomeMore:
			continue
		case iox.OutcomeWouldBlock:
			// Simulate the next readability event.
			src.chunks = append(src.chunks, "ioxNEXT")
		case iox.OutcomeFailure:
			fmt.Println(err)
			return
		}
	}
	fmt.Println(dst.String(), src.chunks)
	// Output:
	// 5 More, 8 left
	// 5 WouldBlock, 3 left
	// 3 OK, 0 left
	// helloworldiox [NEXT]
}
