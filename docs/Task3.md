# Task 3: Deconstructing RELAY

> **Summary:** RELAY makes race detection practical for large C programs by summarizing each function's memory accesses and lock effects in terms of its inputs. At each call site, it rebinds those summaries to the actual arguments and composes them, so functions can be analyzed modularly rather than repeatedly in every caller's context. The approach scaled to Linux 2.6.15 (about 4.5 million lines of code), but incomplete thread coverage and imprecise analysis limited the results: warnings could be false positives, and real races could be missed.

```mermaid
flowchart LR
    A["Function bodies<br/>formals + globals"] --> B["Build summaries<br/>guarded accesses + relative lock effects"]
    B --> C["At each call site<br/>rebind formals to actual arguments"]
    C --> D["Compose summaries<br/>through the call graph"]
    D --> E["Compare accesses<br/>from thread entry points"]
    E --> F{"May alias, one writes,<br/>no common definitely-held lock?"}
    F -- Yes --> G["Candidate race warning"]
    F -- No --> H["No warning"]
```

## The scaling problem

A race detector needs to know both which memory locations an access can reach and which locks protect that access. In large C systems code, neither is obvious from the line of code itself:

- A shared object or lock can arrive through a function parameter, so the analysis needs to connect accesses across callers.
- A lock can be acquired in one function, used to protect an access in another, and released in a third. Lock lifetimes are not necessarily nested within one function.
- A whole-program, context-sensitive analysis can be too expensive to run on millions of lines of code.

RELAY's key contribution is to make each function's effects reusable across its calling contexts instead of repeatedly analyzing its body as part of every caller.

## Relative locksets: describe changes, not the whole calling context

For each program point, RELAY records a **relative lockset** `(L+, L−)`:

- `L+` contains locks definitely acquired since the function was entered (a *must* set).
- `L−` contains locks that may have been released since entry (a *may* set).

This is relative to the function's entry state, not an assertion about every lock held by the whole program. A function can therefore be summarized without knowing its caller's lockset. For example, a summary can say "this function may release `x.lock`," where `x` is a formal parameter. At a call site, RELAY substitutes the actual argument for `x` and composes that effect with the caller's current relative lockset.

The two sets preserve useful certainty across branches: at a merge, locks definitely acquired must hold along every incoming path, while a lock is possibly released if any incoming path releases it. This deliberately conservative treatment avoids claiming protection that may not exist on some path.

## What RELAY summarizes

RELAY computes two summaries for each function:

1. **Relative lockset summary:** the function's net lock effect at its exit. It records which locks were definitely acquired and which may have been released during the function.
2. **Guarded-access summary:** the memory accesses that may occur in the function, each recorded with its symbolic location, relative lockset, and access kind (read or write).

Locations and locks are expressed using the function's formals and globals. That is what makes a summary portable: the same callee summary can be rebound to different actual arguments at different call sites.

## How the summaries are built and composed

The analysis first uses a points-to analysis to approximate aliases, then symbolically tracks values in terms of incoming formals and globals. This symbolic information lets RELAY express, for example, a local pointer as `d->priv` and a lock reached through it as `d->priv->lock`.

Functions are processed bottom-up through the call graph, so a function's callees have summaries ready when it is analyzed. Within a function, RELAY:

1. Runs a dataflow analysis over the control-flow graph to compute relative locksets at program points. Calls apply the callee's lock-effect summary after rebinding its formals to actual arguments.
2. Collects guarded accesses at those program points. At a call, it imports the callee's guarded accesses, rebinding both the accessed locations and their locksets into the caller's symbolic context.
3. Keeps accesses that can escape through globals or the function's formals; purely local, inaccessible objects need not be compared across threads.

The process handles call-graph cycles by analyzing strongly connected components. Since independent functions (or components whose callees are already summarized) can be processed separately, summary work can also be parallelized.

At the end, RELAY compares guarded accesses from thread entry points. It warns when two locations may alias, at least one access is a write, and the accesses have no common definitely-held lock. This is a conservative warning condition: possible aliasing and incomplete synchronization information can produce warnings that are not real races.

## Why it scaled—and what the results do not prove

The paper evaluates RELAY on Linux 2.6.15, approximately 4.5 million lines of C across 46,872 functions. The modular summary computation took about 72 hours on one machine and about 5 hours on a 32-node cluster. Summaries make the work decomposable and reusable instead of constructing one monolithic, whole-program analysis.

Scalability did not mean perfect coverage or precision:

- RELAY's race warnings concerned explicitly created kernel threads, not user threads entering through system calls. Unsound handling of function pointers meant only 5,291 of 46,872 functions were reached from explicit thread-creation sites.
- The analysis initially produced 5,022 warnings. The authors sampled and manually classified warnings, then applied aggressive syntactic filters that could discard real races. They reduced the set to 161; 25 of a final sample of 31 were races. Across the samples they manually examined 149 warnings and identified 53 races.
- The paper identifies conservative aliasing and analysis that lacks enough path-, concurrency-, or heap-shape sensitivity as major sources of false positives. Its heuristic filters improved the warning set but were explicitly unsound.

So RELAY demonstrates a scalable architecture for a particular lock-based systems-code setting; its results are not a proof that every race is found, nor that its warnings are all real.

## Relevance to Chronos

The transferable lesson is the summary structure: record accesses and synchronization effects in terms of function inputs, and compose them at callers. The two tools should not be treated as equivalent implementations. RELAY targets legacy C code and lock operations, while Chronos analyzes Go and documents support for mutexes and goroutine starts but not channels, WaitGroups, `sync.Once`, condition variables, or atomics. RELAY's modularity helps manage program size; it does not automatically model Go channel happens-before relationships. Those require an appropriate synchronization model in addition to scalable summaries.
