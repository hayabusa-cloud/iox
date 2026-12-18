# iox

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/iox.svg)](https://pkg.go.dev/code.hybscloud.com/iox)
[![Benchmarks](https://github.com/hayabusa-cloud/iox/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/iox/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/iox/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/iox)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Go `io` パッケージ向けのノンブロッキングセマンティクス：would-block と multi-shot を第一級のシグナルとして扱います。

言語: [English](./README.md) | [简体中文](./README.zh-CN.md) | [Español](./README.es.md) | **日本語** | [Français](./README.fr.md)

## 概要

`iox` のシグナルから、I/O の準備が整うまで待つべきか、同じ操作から次の完了通知が届く見込みかを判断できます。

ノンブロッキング I/O で `"ping"` を書き込むと、書き込み先が先頭の `"pi"` だけを受け取り、`ErrWouldBlock` を返すことがあります。再び書き込み可能になったら、残りの `"ng"` だけを送ります。

`iox` のコピーや分岐（tee）用の関数は、Go 標準の `io.Reader` と `io.Writer` インターフェースを使います。`(n, err)` を受け取るたびに、まず `n` バイト分の進捗を反映し、`err` に応じて次の動作を決めます。`ErrWouldBlock` と `ErrMore` のどちらが返っても、`n` はゼロまたは正の値を取ります。

## I/O の結果

| エラー | `Classify` の結果 | 呼び出し側の処理 |
|---|---|---|
| `nil` | `OutcomeOK` | 転送を続けるか終了する |
| `ErrWouldBlock` | `OutcomeWouldBlock` | 残りの処理があれば、I/O の準備完了を待って再試行する |
| `ErrMore` | `OutcomeMore` | 操作を維持し、次の完了を受け取る |
| その他のエラー | `OutcomeFailure` | 転送済みのバイト数を考慮してエラーを処理する |

`Read` を直接呼び出した場合、`io.EOF` は入力の終端を示します。最後に返されたバイトを処理してから読み取りを終了します。`io.EOF` を `Classify` に渡すと `OutcomeFailure` が返ります。

## インストールと使用例

このモジュールには Go 1.27 以降が必要です。

```shell
go get code.hybscloud.com/iox
```

最初の 2 回の `Copy` はそれぞれ 5 バイトを書き込みます。`"hello"` とともに返る `ErrMore` は、操作が継続中であることを示します。この例では `"world"` がすでにキューに入っています。`"world"` を読み取った次の `Read` が `(0, ErrWouldBlock)` を返すため、2 回目の `Copy` は `(5, ErrWouldBlock)` を返します。呼び出し側はどちらの場合も `CopyN` で `dst` からデータを取り出し、2 回目の後だけ自分で用意した `waitReadable` で読み取り可能になるまで待ちます。[読み取りの再試行例](examples/wouldblock.go)

```go
src := &reader{
	{data: "hello", err: iox.ErrMore},
	{data: "world"},
	{err: iox.ErrWouldBlock},
	{data: "iox"},
}
var dst bytes.Buffer

n, err := iox.Copy(&dst, src)
fmt.Printf("%d %v %q\n", n, err, dst.String()) // 5 io: expect more "hello"
_, _ = iox.CopyN(io.Discard, &dst, n)

if iox.Classify(err) == iox.OutcomeMore {
	n, err = iox.Copy(&dst, src)
	fmt.Printf("%d %v %q\n", n, err, dst.String()) // 5 io: would block "world"
	_, _ = iox.CopyN(io.Discard, &dst, n)
}

if iox.Classify(err) == iox.OutcomeWouldBlock {
	waitReadable()
	n, err = iox.Copy(&dst, src)
	fmt.Printf("%d %v %q\n", n, err, dst.String()) // 3 <nil> "iox"
}
return err
```

`p` に収まらなかったデータは次の `Read` に持ち越します。長さが 0 のバッファを渡すと、読み取り位置は進みません。エラーはチャンクの最後のバイトと一緒に返し、空のチャンクではエラーだけを返します。

```go
type reader []struct {
	data string
	err  error
}

func (r *reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(*r) == 0 {
		return 0, io.EOF
	}
	chunk := &(*r)[0]
	n := copy(p, chunk.data)
	if n < len(chunk.data) {
		chunk.data = chunk.data[n:]
		return n, nil
	}
	*r = (*r)[1:]
	return n, chunk.err
}
```

## 標準的な制御ループ

ここでは 13 バイトのメッセージを 1 件だけコピーします。ブロックする可能性があるのは読み取り側だけです。`CopyN` が返すバイト数を残りのバイト数から引いてから `err` を確認します。`"hello"` の後は残り 8 バイト、`"world"` の後は残り 3 バイトなので、最後の呼び出しでも `"NEXT"` は未読のままです。[実行例](example_copyn_test.go)

```go
src := &reader{
	{data: "hello", err: iox.ErrMore},
	{data: "world"},
	{err: iox.ErrWouldBlock},
	{data: "ioxNEXT"},
}
var dst bytes.Buffer
remaining := int64(13)
for remaining > 0 {
	n, err := iox.CopyN(&dst, src, remaining)
	remaining -= n

	switch iox.Classify(err) {
	case iox.OutcomeMore:
		continue
	case iox.OutcomeWouldBlock:
		waitReadable()
	case iox.OutcomeFailure:
		return err
	}
}
fmt.Println(dst.String()) // helloworldiox
return nil
```

## API 概要

- エラー
  - `ErrWouldBlock`, `ErrMore`, `ErrNoSeeker`

- コピー
  - `Copy(dst Writer, src Reader) (int64, error)`
  - `CopyBuffer(dst Writer, src Reader, buf []byte) (int64, error)`
  - `CopyN(dst Writer, src Reader, n int64) (int64, error)`
  - `CopyNBuffer(dst Writer, src Reader, n int64, buf []byte) (int64, error)`
  - `CopyPolicy`、`CopyBufferPolicy`、`CopyNPolicy`、`CopyNBufferPolicy` は最後の引数に `SemanticPolicy` を取ります。

- Tee
  - `TeeReader(r Reader, w Writer) Reader`
  - `TeeWriter(primary, tee Writer) Writer`
  - `TeeReaderPolicy` と `TeeWriterPolicy` も最後の引数に `SemanticPolicy` を取ります。

- アダプター
  - `AsWriterTo(r Reader) Reader`（`iox.Copy` により `io.WriterTo` を追加）
  - `AsReaderFrom(w Writer) Writer`（`iox.Copy` により `io.ReaderFrom` を追加）

- セマンティクス
  - `Outcome`
  - `Classify(err error) Outcome`
  - `IsSemantic(err error) bool`
  - `IsNonFailure(err error) bool`
  - `IsFailure(err error) bool`
  - `IsWouldBlock(err error) bool`
  - `IsMore(err error) bool`
  - `IsProgress(err error) bool`

- Backoff
  - `Backoff` — 外部 I/O 待機のための適応型バックオフ
  - `DefaultBackoffBase` (500µs)、`DefaultBackoffMax` (100ms)

## 再開可能な I/O

`Step.Next` は値、エラー、`Wait` を返します。`Wait` がゼロ値なら、そのステップは完了しています。`Finish` は完了時の結果を返すステップを作ります。`Await` には、指定した型の値を待つ条件と、その値から次のステップを返す継続を渡します。

`Wait.Arm` には、実行側のキューに処理を追加する関数を渡します。`Arm` が戻る前にシグナルが届くこともあります。最初に受理された `Signal.Deliver` が `Ready` を 1 件キューに入れます。ワーカーは `TryResume` で一度だけその処理を引き受け、継続を実行できます。`Deliver` が `false` を返した場合、値は引き続き送信元が所有します。 [型付きの値を受け取る例](example_await_test.go)

[`WriteStep` の例](example_write_step_test.go)では、書き込むたびに容量 2 バイトのバッファがいっぱいになります。`Step.Observation` が記録するのは、どちらも 2 バイトと `ErrWouldBlock` です。書き込みを再開するかどうかは、`Step.Next` が返す `Wait` で判断します。

`"pi"` を書き込んだら、`Arm` で待機を登録します。通知を 1 回受けると、同じ書き込み先に残りの `"ng"` の書き込みを 1 回試せます。`"ng"` を書き込むと、`Next` は書き込んだバイト数の合計 `4`、最後の書き込みで返った `ErrWouldBlock`、ゼロ値の `Wait` を返します。書き込みが完了するか `Wait.Withdraw` が成功するまで、入力スライスを有効なまま保持し、変更しないでください。

## Backoff — 外部 I/O のための適応型待機

準備完了通知を利用できる場合は、`ErrWouldBlock` を受け取ったらその通知を待ちます。通知がない場合は、`iox.Backoff.Wait` で呼び出し元の goroutine を休止させてから再試行できます。

**三層進捗モデル：**

| 層         | メカニズム                       | ユースケース            |
|-----------|-----------------------------|-------------------|
| Strike    | システムコール                     | カーネル直撃            |
| Spin      | ハードウェア yield (`spin`)       | ローカルなアトミック同期      |
| **Adapt** | ソフトウェアバックオフ (`iox.Backoff`) | 外部 I/O の ready 状態 |

**ゼロ値のまますぐ使用可能：**

```go
var b iox.Backoff // DefaultBackoffBase (500µs) と DefaultBackoffMax (100ms) を使用

for {
	n, err := conn.Read(buf)
	if n > 0 {
		process(buf[:n])
		b.Reset() // 進捗成功後にリセット
	}
	if iox.IsWouldBlock(err) {
		b.Wait() // ジッター付きの適応型待機
		continue
	}
	if err != nil || n == 0 {
		return err
	}
}
```

読み取ったバイトを先に処理します。エラーが `ErrWouldBlock` に一致すれば、`ErrMore` にも一致する場合を含め、待機してから再試行します。それ以外のエラーはそのまま返します。読み取りが `(0, nil)` を返すと呼び出し側に制御を戻します。この結果は入力の終端に達する前にも起こり得ます。

ブロック `n` では、`n` 回の再試行に同じ基準時間 `min(n × base, max)` を使います。`Duration()` はこの基準時間を返します。各回の間隔は基準時間から最大 12.5% 変動し、`max` を超えることがあります。

- `NextDelay()` はスケジュールを 1 回進め、再試行タイマーに設定する間隔を返します。
- `Wait()` は `NextDelay()` を呼び、その間隔だけ呼び出し元のゴルーチンを休止します。
- `Reset()` は基準時間と上限の設定を保ったままブロック 1 に戻します。
- `SetBase(d)` と `SetMax(d)` は正の時間を受け取り、現在のブロックを維持します。

## Tee のセマンティクス（count と error）

- `TeeReader` は `n` を `r` から読めたバイト数（ソース側の進捗）として返します。副次書き込みが失敗または短書き込みでも `n` は変わりません。
- `TeeWriter` は `n` を `primary` が受理したバイト数（primary 側の進捗）として返します。tee 書き込みが失敗または短書き込みでも `n` は変わりません。
- `n > 0` のとき、tee アダプターは副次/tee 側由来の `err`（`ErrWouldBlock`/`ErrMore` を含む）とともに `(n, err)` を返すことがあります。まず `p[:n]` を処理してください。
- ポリシー駆動のヘルパーと相性を良くするため、`ErrWouldBlock`/`ErrMore` はそのまま返すことを推奨します（ラップしない）。

## セマンティックポリシー

一部のヘルパーはオプションで `SemanticPolicy` を受け取り、`ErrWouldBlock` や `ErrMore` に遭遇したときにどう振る舞うか（例: すぐ返すか、いったん制御を譲って再試行するか）を決めます。

デフォルトの `nil` ポリシーでは、呼び出し側が待機と再試行を担います。`n > 0` のとき、`CopyNPolicy` と `CopyNBufferPolicy` は書き込み先が合計 `n` バイトを受け取った時点で `(n, nil)` を返します。最後のバイトとともに返されたシグナルについては、ポリシーのコールバックを呼びません。

## 分類と厳密なセンチネルディスパッチ

分類ヘルパー（`IsMore`、`IsWouldBlock`、`IsSemantic`、`IsNonFailure`、`IsFailure`、`Classify`）は `errors.Is` を使うため、ラップされたセマンティックセンチネルも API 境界や診断では正しく分類されます。`iox` のセマンティック制御結果を分類するときは、直接の `errors.Is` 呼び出しよりもこれらのヘルパーを優先してください。

`IsProgress` は `Classify` が `OutcomeOK` または `OutcomeMore` を選ぶ場合にのみ true を返します。同じ error が両方のセマンティックセンチネルに一致する場合は `ErrWouldBlock` が優先され、`IsProgress` は false になります。`IsMore` と `IsWouldBlock` はそれぞれのセンチネルへの一致を調べるため、両方が true になることがあります。これらの述語はバイト数の進捗を測りません。返された count は常に別途処理してください。

コピーや tee のヘルパーがポリシーに判断を委ねるのは、`ErrMore` または `ErrWouldBlock` を直接受け取った場合だけです。ポリシーで処理したいときは、これらのセンチネルをラップせずに返してください。

## 高速パスとセマンティクス保持

`Copy` はまず読み取り元の `io.WriterTo` を調べ、次に書き込み先の `io.ReaderFrom` を調べます。汎用ループは指定されたバッファを使い、省略時には 32 KiB のバッファを使います。`CopyN` は読み取り量を残りのバイト数に制限します。書き込み先の `ReadFrom` は使えますが、元の読み取り元の `WriteTo` は呼び出しません。

委譲先のメソッドは、転送したバイト数の合計とエラーを返します。ポリシーでシグナルを処理するには、`ErrWouldBlock` または `ErrMore` をそのまま返します。再試行に対応するメソッドは、未書き込みのバイトを保持する必要があります。`YieldOnWriteWouldBlockPolicy` は、読み取り時に発生したシグナルでも、どちらかのメソッドが `ErrWouldBlock` を返せば再試行します。

通常の `io.Reader`/`io.Writer` しか持っていないが、高速パスインターフェースも提供したい、かつセマンティクスも保持したい場合は次を使います:

- `iox.AsWriterTo(r)` により `iox.Copy` 実装の `WriteTo` を追加
- `iox.AsReaderFrom(w)` により `iox.Copy` 実装の `ReadFrom` を追加

### 空読みとバイト数を指定したコピー

汎用の読み書きループでは、読み取りが `(0, nil)` を返すと `Copy` は停止して `(written, nil)` を返します。入力の終端に達する前でも、この結果は起こり得ます。`WriteTo` や `ReadFrom` に委譲した場合、読み取りは委譲先が制御します。

`n` が正の場合、`CopyN` とその派生関数は、書き込み先が合計 `n` バイトを受け取った時点で `(n, nil)` を返します。それより早く EOF に達した場合や、コピーが `nil` で終了してもバイト数が不足している場合は `io.ErrUnexpectedEOF` を返します。指定量のコピーが完了した後も、元のマルチショット操作は継続できます。

### 部分書き込み

汎用ループが部分書き込みでセマンティックエラーを返す際は、`seeker.Seek(int64(nw-nr), io.SeekCurrent)` で未書き込み部分の先頭まで戻ります。`nr` は読み取ったバイト数、`nw` は書き込み先が受け取ったバイト数です。`Seek` が失敗した場合はそのエラーを優先し、読み取り元が `io.Seeker` を実装していなければ `ErrNoSeeker` を返します。

`CopyPolicy` で書き込みが `ErrWouldBlock` または `ErrMore` を直接返し、ポリシーが `PolicyRetry` を選ぶと、未書き込みのバイトを保持して再試行します。シークできない読み取り元でも使えます。`WriteTo` や `ReadFrom` に委譲した場合は、委譲先が読み取り位置と再試行を管理します。

## ベンチマーク

`BenchmarkCopyBufferReuse` は `iox.CopyBuffer`、`ReturnPolicy` を指定した `iox.CopyBufferPolicy`、`io.CopyBuffer` の汎用読み書きループを比較します。各ケースでは 32 KiB のバッファを再利用し、メモリ上の同じ入力を EOF までコピーします。

```shell
go test -run '^$' -bench '^BenchmarkCopyBufferReuse$' -benchmem -benchtime=200ms -count=10 -cpu=1 -timeout=120s .
```

両方のリビジョンを同じマシン、同じ Go バージョン、同程度の負荷で測定し、入力サイズごとに `ns/op` と `allocs/op` を比較します。ウェイクアップ遅延の測定には、実際に I/O の準備完了を待つワークロードを使用してください。

## ライセンス

MIT — [LICENSE](./LICENSE) を参照。

©2025 Hayabusa Cloud Co., Ltd.
