# Task 4: Evaluation Report (Draft)

## Summary

The experiments show both why static race analysis is useful and why its warnings need interpretation. Chronos caught the straightforward unsynchronized access in the mutex test, but its documented lack of channel and WaitGroup synchronization support led to false positives on correctly ordered accesses. An additional test also showed a false negative when the goroutine target was a function value received from a channel. RELAY addresses a different challenge: scaling interprocedural lock-based analysis by summarizing functions independently and composing those summaries across a large call graph. Its Linux results demonstrate scalability, not complete soundness or zero false positives.

## Chronos findings

The tests and recorded output are in [Task 2](Task2.md) and [`chronos-report.md`](../chronos-report.md).

- **Mutex race:** Chronos reported the race between a mutex-protected increment and an unlocked reset. It also followed accesses through helper/method calls in the additional helper-race test.
- **Channel race:** In `chan-race`, the channel receive orders `x = 1` before the read, but the later `x = 2` is not ordered before that read. Chronos reported both writes against the read. It found the real race, but also reported the channel-ordered access because it does not model channel synchronization.
- **WaitGroup synchronization control:** The `waitgroup-sync` program is intentionally race-free: `Done` and `Wait` order the write before the read. Chronos nevertheless reported a possible race, consistent with its documented WaitGroup limitation. This is a false-positive control, not a third program that itself contains a race.
- **Additional false-negative control:** In `chan-missed`, a real race occurs between a write in `go f()` and a main-goroutine write. Chronos reports no race because the function target is received as a value from a channel and this `go`-statement shape is not followed. The closure-literal control reports the race, narrowing the limitation to target discovery in this case.

These are small, targeted tests, not a benchmark of Chronos’s overall accuracy. They support the project documentation’s narrower claim that its synchronization and call-target support is partial. The project README also reports 244/403 (60.5%) detected cases in its Go race-test comparison, attributing misses to partial language-feature support and cases requiring context or path sensitivity.

## Why channels are difficult for Chronos

Recognizing a channel operation as syntax is not enough to reason about it as synchronization. An analyzer must connect sends and receives, account for buffered and unbuffered behavior and control-flow paths, and infer which accesses are ordered by those operations. If it ignores these happens-before edges, it can report accesses that are actually ordered, as in the channel and WaitGroup controls. If it cannot resolve a goroutine’s target, it may omit accesses entirely, as in `chan-missed`.

Chronos’s documented synchronization model is deliberately narrower: it supports mutexes and goroutine starts, but not channels or WaitGroups (among other Go synchronization primitives). This is an implementation boundary, not evidence that channels are inherently incompatible with static analysis. Supporting them requires modeling their synchronization semantics and composing that information through the program’s control and call structure.

## What RELAY contributes to scalability

RELAY’s central scalability mechanism is **modular, bottom-up function summaries**. Relative locksets encode lock changes since function entry, and guarded-access summaries associate accesses with those relative locksets. At a call site, the analyzer substitutes actual arguments for formals and composes the callee’s effects into the caller. This handles locks and memory reached through parameters without reanalyzing every function in every calling context. Functions whose callees are ready can be analyzed independently, enabling parallel work.

That architecture let RELAY analyze Linux 2.6.15 (about 4.5 million lines of C) in about five hours on a 32-node cluster, compared with about 72 hours on one machine. Its success was in decomposing a large lock-based analysis into reusable units—not in being universally precise. The paper reports unsound function-pointer handling, limited thread-entry coverage, thousands of initial warnings, and aggressive unsound filters. After filtering, 25 of a manually classified sample of 31 warnings were races; the authors identified 53 races across 149 manually examined warnings.

RELAY should therefore be viewed as a scalable framework for its target setting, not as a ready-made solution to Chronos’s Go-channel limitation. Function summaries can help scale the analysis, but the summaries must still encode the relevant synchronization semantics. A Go analyzer would need suitable channel/WaitGroup summaries and a way to resolve goroutine targets, alongside alias and control-flow reasoning.

## False positives and false negatives

- **False positives** are safe code reported as potentially racy. They cost developer time and can make users lose trust in the tool. Chronos’s channel and WaitGroup examples show this when synchronization is omitted from the model. RELAY’s conservative aliasing and limited path/context information also produced many warnings; its filters reduced noise but could remove real races.
- **False negatives** are real races the analysis misses. They are especially risky because users may take silence as evidence of safety. Unsupported goroutine targets, omitted synchronization behavior, unsound approximations, or filters that discard warnings can all cause missed reports.

There is no universally best balance. A conservative over-approximation is often preferred when the goal is to avoid missing bugs, but its warning volume must remain usable. In practice, the analysis scope and assumptions should be explicit, and findings should be checked against the language’s actual synchronization semantics. For this evaluation, the most important conclusion is that a Chronos "no races found” result is not a proof of race freedom, particularly for channel- or WaitGroup-based code.

## Overall assessment

Chronos is effective on the mutex-shaped cases it models, but the experiments expose concrete boundaries in synchronization modeling and goroutine-target resolution. RELAY shows how relative lockset and guarded-access summaries can make a large interprocedural analysis tractable and parallelizable, while its own evaluation demonstrates the cost of conservative approximations and unsound post-filters. Together, the tools illustrate two separate requirements for practical static race detection: a modular architecture that scales, and a sufficiently accurate model of the language’s concurrency and memory behavior.
