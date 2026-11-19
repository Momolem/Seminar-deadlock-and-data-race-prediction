#!/usr/bin/env bash

# Runs Chronos on each seminar program and writes a Markdown report
# containing the program's goal and the Chronos output in a neat table.

export GOROOT=/home/vscode/sdk/go1.15
export PATH=/home/vscode/sdk/go1.15/bin:$PATH

SEM_BASE="/workspaces/Seminar/src/github.com/seminar"
REPORT="chronos-report.md"

# Ordered list of programs to test.
PROGRAMS=(
    "mutex"
    "race"
    "mutex-race"
    "chan-race"
    "helper-race"
    "chan-missed"
    "chan-sync"
    "chan-control"
    "waitgroup-sync"
)

# Goal description for each program.
declare -A GOALS=(
    [mutex]="baseline with no race. Both goroutines increment the counter while holding the same mutex. Chronos should report nothing."
    [race]="sanity check that Chronos is running. Two writes to a.X with no synchronization. Chronos should report the race."
    [mutex-race]="a clear data race that uses sync.Mutex. Increment locks, Reset does not, so the two goroutines race. Chronos should catch this."
    [chan-race]="a real data race next to a channel. The receive orders x = 1 before the read, but not x = 2. Chronos reports both, so it cannot tell the ordered access from the racy one."
    [helper-race]="a race whose write is inside a helper. Set holds the lock, SetUnlocked does not, and both call update. Chronos has to follow the call to see it."
    [chan-missed]="a real race that Chronos misses. The goroutine is a function value received from a channel and started with go f(). Chronos only follows go on a known function or a closure literal, so it never sees the write inside."
    [chan-sync]="false positive on channel synchronization. The send and receive order the write before the read, so there is no data race. Chronos does not treat channels as synchronization and reports one anyway."
    [chan-control]="control for chan-missed. The same race, but the goroutine is a closure literal. Chronos can follow that, so it should report the race."
    [waitgroup-sync]="false positive on WaitGroup synchronization. Done and Wait order the write before the read, so there is no data race. Chronos does not treat a WaitGroup as synchronization and reports one anyway."
)

# Escape characters that would break the Markdown table or the HTML <pre> cell.
markdown_escape() {
    sed \
        -e 's/&/\&amp;/g' \
        -e 's/</\&lt;/g' \
        -e 's/>/\&gt;/g' \
        -e 's/|/\\|/g'
}

# Convert multi-line Chronos output to a single-line HTML block for the table.
format_output() {
    markdown_escape | awk 'NR > 1 { printf "<br>" } { printf "%s", $0 }'
}

# Start the report.
{
    echo "# Chronos Analysis Report"
    echo ""
    echo "Generated on $(date)"
    echo ""
    echo "| Program | Goal | Chronos Output |"
    echo "|---------|------|----------------|"
} > "$REPORT"

for element in "${PROGRAMS[@]}"; do
    goal="${GOALS[$element]}"
    safe_goal=$(echo "$goal" | markdown_escape)

    output=$(chronos --file="$SEM_BASE/$element/main.go" --mod="$SEM_BASE/$element" 2>&1)
    if [[ -z "$output" ]]; then
        output="(no output)"
    fi
    safe_output=$(echo "$output" | format_output)

    echo "| $element | $safe_goal | <pre>$safe_output</pre> |" >> "$REPORT"
done

echo "" >> "$REPORT"
echo "Report written to $REPORT"
