#!/bin/sh
# Compute production-source statement coverage from a Go coverage profile.
#
# The profile records one line per source block. A block may appear more than
# once because multiple test packages measure the same code and each writes its
# own run of it; the union of runs is what actually got executed, so a block is
# covered when any run hit it. Statements are summed over the union.
#
# `go tool cover -func` rounds every function and the total to one decimal, so
# its `total` line is NOT safe as a threshold input: 79.96% reads as 80.0% and
# a real under-threshold value would pass. This script keeps the exact rational
# value (covered statements / total statements) and reports it.
#
# The minimum is read as whole hundredths of a percent (the same precision as
# the report), so the comparison is integer arithmetic and stays exact. A finer
# minimum such as 80.001 is rejected instead of being rounded to a neighbour
# that could turn a real miss into a pass.
set -eu

profile=${1:?usage: coverage.sh <coverage.out>}
min=${2:?usage: coverage.sh <coverage.out> <minimum-percent>}

awk -F'[:, ]+' -v min="$min" '
	BEGIN {
		# A value the comparison cannot read exactly would turn the gate into a
		# silent pass, so a malformed minimum is an error of its own. Two decimal
		# places are accepted; more cannot be compared exactly in this script.
		if (min !~ /^[0-9]+([.][0-9][0-9]?)?$/) {
			printf "the minimum %s is not a percentage with at most two decimals\n", min > "/dev/stderr"
			invalid = 1
			exit 2
		}
		# Integer hundredths of a percent: 80 -> 8000, 80.5 -> 8050.
		split(min, parts, ".")
		limit = parts[1] * 100
		if (parts[2] != "") {
			fraction = parts[2]
			if (length(fraction) == 1) { fraction = fraction "0" }
			limit += fraction
		}
	}
	NR == 1 { next }
	{
		# profile line: name startLine:startCol endLine:endCol numStmts count
		key = $1 " " $2 " " $3
		if (!(key in total)) { total[key] = $4 }
		if ($5 > 0) { hit[key] = 1 }
	}
	END {
		if (invalid) { exit 2 }
		for (key in total) {
			all += total[key]
			if (key in hit) { covered += total[key] }
		}
		if (all == 0) {
			printf "coverage: no statements measured\n" > "/dev/stderr"
			exit 2
		}
		pct = covered * 100 / all
		printf "coverage: %.2f%% (%d/%d statements) of the production source\n", pct, covered, all
		# Compare the exact ratios: covered/all >= limit/10000, never a rounded
		# display value. Integer maths keeps 80/100 and 80.01% on opposite sides.
		if (covered * 10000 < limit * all) {
			printf "coverage %.2f%% is below the %s%% threshold\n", pct, min > "/dev/stderr"
			exit 1
		}
	}
' "$profile"
