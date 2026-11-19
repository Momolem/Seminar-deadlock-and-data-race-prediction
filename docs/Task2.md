# Stress-Test the Tool: Chronos relies on tracking guarded memory accesses to find races. Write 3 minimal Go test programs to locate the architectural limits of the tool.

The task text lists two concrete cases (a mutex race and a channel/WaitGroup race), so I wrote one program per required case plus additional programs as baselines and controls to make sure the results can be trusted. All programs live in `src/github.com/seminar/` and can be re-run with [test-src.sh](../test-src.sh), which produces [chronos-report.md](../chronos-report.md)

## Tests:

### 1. A program using sync.Mutex that contains a clear data race

[mutex-race/main.go](../src/github.com/seminar/mutex-race/main.go)

`Increment` locks the mutex, `Reset` does not (missing `c.mu.Lock()`), so the two goroutines race on `c.value`. Chronos should catch this.

- Chronos outputs this:
```
Potential race condition:
 Access1:
        c.value = 0 // BUG: missing c.mu.Lock()
          ^
src/github.com/seminar/mutex-race/main.go:22:6 ->
src/github.com/seminar/mutex-race/main.go:33:3 ->
src/github.com/seminar/mutex-race/main.go:32:10 ->
src/github.com/seminar/mutex-race/main.go:19:4

 Access2:
        c.value++
          ^
src/github.com/seminar/mutex-race/main.go:22:6 ->
src/github.com/seminar/mutex-race/main.go:29:3 ->
src/github.com/seminar/mutex-race/main.go:28:14 ->
src/github.com/seminar/mutex-race/main.go:15:4
```
- Verdict: Chronos catches the race and correctly shows the two accesses going through different paths (one through the locked method, one unlocked). A race *under* a mutex that is not reported, and the corresponding clean baseline [mutex/main.go](../src/github.com/seminar/mutex/main.go) is already covered in [Task 1](./Task%201.md).

### 2. A program using Go chan (channels) that contains a data race

[chan-race/main.go](../src/github.com/seminar/chan-race/main.go)

The receive `<-done` orders `x = 1` before the read in main, but `x = 2` happens after the send and is not synchronized with the read. So this is a real race, right next to a channel that does synchronize part of the program.

- Chronos outputs this:
```
Potential race condition:
 Access1:
        x = 1
        ^
src/github.com/seminar/chan-race/main.go:6:6 ->
src/github.com/seminar/chan-race/main.go:14:3 ->
src/github.com/seminar/chan-race/main.go:11:3

 Access2:
        println(x)
                ^
src/github.com/seminar/chan-race/main.go:6:6 ->
src/github.com/seminar/chan-race/main.go:17:10
=========================
Potential race condition:
 Access1:
        x = 2 // BUG: not synchronized with the read in main
        ^
src/github.com/seminar/chan-race/main.go:6:6 ->
src/github.com/seminar/chan-race/main.go:14:3 ->
src/github.com/seminar/chan-race/main.go:13:3

 Access2:
        println(x)
                ^
src/github.com/seminar/chan-race/main.go:6:6 ->
src/github.com/seminar/chan-race/main.go:17:10
```
- Verdict: Chronos finds the real race, but it also reports the ordered access `x = 1`, because it does not model the channel as synchronization at all. It cannot tell the ordered access from the racy one — every pair of accesses to `x` from different goroutines is reported.

### 3. A program using sync.WaitGroup that contains a data race

[waitgroup-sync/main.go](../src/github.com/seminar/waitgroup-sync/main.go)

This one is written the other way around: `wg.Done()` and `wg.Wait()` correctly order `x = 1` before `println(x)`, so there is **no** data race. If Chronos reports one, that proves it does not treat a WaitGroup as synchronization either.

- Chronos outputs this:
```
Potential race condition:
 Access1:
        x = 1
        ^
src/github.com/seminar/waitgroup-sync/main.go:8:6 ->
src/github.com/seminar/waitgroup-sync/main.go:16:3 ->
src/github.com/seminar/waitgroup-sync/main.go:15:3

 Access2:
        println(x)
                ^
src/github.com/seminar/waitgroup-sync/main.go:8:6 ->
src/github.com/seminar/waitgroup-sync/main.go:19:10
```
- Verdict: false positive. The documented limitation applies to WaitGroups just as much as to channels: only mutexes count as synchronization.

## Extra programs to pin the limits down

- [chan-sync/main.go](../src/github.com/seminar/chan-sync/main.go) — same false-positive experiment for a channel instead of a WaitGroup: send/receive order the write before the read, Chronos reports a race anyway. Output identical in shape to the WaitGroup case above.
- [chan-control/main.go](../src/github.com/seminar/chan-control/main.go) — control experiment for the next bullet: the same race, but the goroutine is a closure literal. Chronos follows it and reports the race, so the miss in the next bullet is really about the `go` statement, not the race pattern.
- [chan-missed/main.go](../src/github.com/seminar/chan-missed/main.go) — a real race that Chronos **misses**. The goroutine is a function value received from a channel and started with `go f()`. Chronos only follows `go` on a known function or a closure literal, so it never sees the write inside.
    ```
    No data races found
    ```
- [helper-race/main.go](../src/github.com/seminar/helper-race/main.go) — a race whose write is inside a helper method called from two goroutines, one holding the lock, one not. Chronos follows the call and reports it, so summary handling across the call graph works for this shape.

## What the stress test showed (so far)

1. Chronos reliably finds straightforward guarded-memory races (mutex case), including races across method calls and helper functions.
2. Its architectural limit is exactly where the task hint points: **channels and WaitGroups are invisible to it**. That produces false positives on correctly synchronized programs (`chan-sync`, `waitgroup-sync`) and, combined with the limited `go`-statement analysis, even false negatives on real races (`chan-missed`).
3. In `chan-race` both effects show up at once: the tool reports the racy access it should, plus the ordered one it should not — a static detector that ignores happens-before edges through channels cannot separate them.
