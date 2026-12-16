# How Chronos Works—and Where RELAY Fits

> Zur Übersicht: [Chronos am Beispiel](../README.md#chronos-am-beispiel) · [Bezug zwischen Chronos und RELAY](../README.md#bezug-zwischen-chronos-und-relay) · [Grenzen von Chronos](../README.md#grenzen-von-chronos-false-positives-und-false-negatives)

## In a nutshell

Chronos is a **static data-race detector for Go**. Without running the program, it follows the code reachable from `main`, records memory accesses together with the locks held at each access, and reports pairs of accesses that may touch the same memory, may run concurrently, have a write among them, and share no lock.

A report is a **candidate for review**, not proof of a race. Missing reports are not proof of race freedom either: Chronos only models the synchronization it knows about (see [Limitations](#limitations)).

## How Chronos works

1. **Load and build SSA.** `chronos --file main.go --mod path/to/module` loads the program into Go's SSA form. Lock and unlock functions are identified up front, and the analysis starts at `main`. Only packages whose path matches the `--mod` value are analyzed; standard library and external packages are skipped.

2. **Walk the code.** Chronos follows direct calls, closures, interface methods (all known implementations), and `defer`s. Each function is analyzed with an empty lockset, so its result describes only what happens inside it. The result is cached and merged into each caller. A `go` statement starts a new goroutine context, which Chronos uses to decide what can run concurrently. Recursion is cut off with a call stack.

3. **Record guarded accesses.** Each read or write is stored with its value, source position, lockset, and goroutine context. Accesses come from loads, stores, field and index operations, map operations, and some built-ins. `sync.Mutex` `Lock` and `Unlock` calls update the lockset. At a branch merge, a lock stays "held" only if every branch holds it, and a lock released on any branch counts as released.

4. **Group accesses that may alias.** Chronos runs Andersen-style points-to analysis (`golang.org/x/tools/go/pointer`) on the access values. Accesses whose values may point to the same allocation are grouped together.

5. **Report conflicts.** Within a group, two accesses are reported when at least one is a write, they do not share a lock, they are in different goroutines, and their vector clocks show they may run concurrently. Each report gives both source lines and the call path to each access.

## Where RELAY fits

[RELAY](../relay.pdf) (Voung, Jhala, Lerner, FSE 2007) is a static race detector for C that scales to Linux 2.6.15 (about 4.5 million lines). Its key idea is to **summarize each function independently of its callers**, so each function is analyzed once and the results are reused:

- A **relative lockset** `(L+, L−)` records the locks a function definitely acquires (`L+`, a must set) and may release (`L−`, a may set), both relative to function entry.
- A **guarded access** is a memory location, its relative lockset, and whether it is a read or a write.
- A **summary** holds a function's relative lockset and its guarded accesses. Summaries are computed bottom-up over the call graph and substituted into callers at each call site, after formals are replaced by actuals.
- **Warnings** are reported for pairs of thread entry points whose accesses may alias, have a write, and have disjoint must-held locksets.

Chronos uses several of these ideas, but not the full algorithm:

| RELAY | In Chronos | Where in the code |
| --- | --- | --- |
| Relative lockset `(L+, L−)` | `Lockset` with `Locks` (must held) and `Unlocks` (may released). Each function starts with an empty lockset, so the result is relative to entry. | `domain/Lockset.go`, `ssaUtils/Functions.go` |
| Applying a callee's lock effect at a call site (`lockUpdate`) | `UpdateWithNewLockSet` when a call's state is added to the caller | `domain/BlockState.go` (`AddFunctionCallState`) |
| Must-set intersection and may-set union at merges | `MergeSiblingLockset` | `domain/Lockset.go` |
| Guarded access `(lvalue, lockset, kind)` | `GuardedAccess` with value, lockset, read/write kind, and goroutine context | `domain/GuardedAccess.go` |
| Function summary, reused at later calls | `FunctionState` cached per signature, with the context stripped and re-added on reuse | `ssaUtils/Functions.go`, `domain/FunctionState.go` |
| Thread entry points | One goroutine context per `go` statement | `ssaUtils/Functions.go` (`GetBlockSummary`) |
| `mayEqual` through a points-to graph | Points-to grouping of access values | `pointerAnalysis/PointerAnalysis.go` |
| Report: may alias, a write, disjoint must-locksets | `IsConflicting`: not sharing a lock or goroutine, at least one write, and may be concurrent | `domain/GuardedAccess.go` |

### Where Chronos differs from RELAY

- **No symbolic substitution.** RELAY rewrites callee accesses in terms of the caller's actual arguments. Chronos keeps the callee's own SSA values and resolves aliasing only at the end, using whole-program points-to analysis. Locks are identified by the source position of the object that owns the mutex, not by a symbolic path such as `d->priv->lock`.
- **Top-down from `main`.** RELAY processes the call graph bottom-up and can parallelize it. Chronos starts at `main` and caches each function the first time it is called. The cache is a memo, not a summary built in bottom-up order.
- **Different alias analysis.** RELAY uses Steensgaard's flow-insensitive, unification-based analysis, which is nearly linear. Chronos uses Andersen-style inclusion-based analysis, which is more precise but more expensive.
- **Concurrency from vector clocks.** RELAY compares pairs of thread entry points. Chronos gives each goroutine a vector clock, copied from its parent at the `go` statement.
- **No post-filters.** RELAY uses heuristic filters to remove likely false positives (see below). Chronos has none. Its same-goroutine check is built in, and it plays the role of RELAY's "same entry" filter.
- **Less pruning.** RELAY keeps only accesses reachable from globals or formals. Chronos keeps accesses to local allocations and relies on the alias grouping to discard non-conflicting ones.

### What the RELAY paper shows

- Relative locksets and summaries are what make the analysis modular and scalable.
- Its results are not fully sound. The paper names four sources of unsoundness: inline assembly is ignored, pointer arithmetic is handled imperfectly, function pointers are resolved with a per-file alias analysis, and the post-hoc filters can remove real races.
- Its warnings are noisy: 5022 on the Linux kernel. Heuristic filters reduced them to 161, of which 25 of 31 sampled were real races. The paper's false-positive categories are initialization, unlikely aliasing, unsharing, re-entrant locks, non-parallel threads, and conditional locking.
- Analysis time dropped from 72 hours on one machine to 5 hours when the bottom-up work was parallelized.

Chronos shares the relative-lockset and summary design. It does not share the symbolic execution, the parallel bottom-up pass, or the filters. Summaries also do not supply synchronization semantics: RELAY models lock and unlock only. Channels and `sync.WaitGroup` need their own happens-before rules, which neither tool has in full.

## Limitations

These come from the code and from our tests ([Stress tests](Chronos-Stresstests.md), [Evaluation](Bewertung-FP-FN.md)):

- **Channels, `sync.WaitGroup`, `once`, `cond`, and `atomic`** are not modeled. This causes the false positives in our channel and WaitGroup examples.
- **Only `sync.Mutex` is recognized.** `sync.RWMutex` is not.
- **Unresolved goroutine targets.** A `go f()` where `f` comes from a channel is not resolved, so races inside it are missed (`chan-missed`). A closure literal is followed (`chan-control`).
- **Vector clocks never join.** `VectorClock.MergeClocks` is defined but never called, so no ordering is added across goroutines.
- **Lockset intersection bug.** In `domain/Lockset.go`, `intersect` does not reset its `found` flag between iterations. After the first match, later locks are not removed. A lock that one branch does not hold can therefore survive a merge, which can hide real races. A test showed intersecting `{1, 2, 3}` with `{1}` leaves three keys.
- **Cache keyed by signature.** `functionsCache` uses `*types.Signature` as the key, not the function.
- **Benchmark coverage.** The README reports 244 of 403 (60.5%) of the Go race-test cases.

## Pointers into this repository

- Entry point and pipeline: [`chronos/cmd/chronos/main.go`](../chronos/cmd/chronos/main.go), [`chronos/ssaUtils/Functions.go`](../chronos/ssaUtils/Functions.go), [`chronos/ssaUtils/CFG.go`](../chronos/ssaUtils/CFG.go)
- Locksets and accesses: [`chronos/domain/Lockset.go`](../chronos/domain/Lockset.go), [`chronos/domain/BlockState.go`](../chronos/domain/BlockState.go), [`chronos/domain/GuardedAccess.go`](../chronos/domain/GuardedAccess.go), [`chronos/domain/FunctionState.go`](../chronos/domain/FunctionState.go)
- Alias analysis and reporting: [`chronos/pointerAnalysis/PointerAnalysis.go`](../chronos/pointerAnalysis/PointerAnalysis.go), [`chronos/output/warnings.go`](../chronos/output/warnings.go)
- Supported and unsupported features: [`chronos/README.md`](../chronos/README.md)
- Our test results: [Stress tests](Chronos-Stresstests.md), [Evaluation](Bewertung-FP-FN.md). RELAY analysis: [RELAY](RELAY-Analyse.md). Generated report: [`chronos-report.md`](../chronos-report.md)
