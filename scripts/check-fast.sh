#!/usr/bin/env bash
# check-fast.sh — the small gate, bounded at 60 seconds (owner): gofmt, the
# asset scan and the fast set of ordinary tests; `go test` compiles every
# package, one without tests too. internal/archtest alone is left out: it reads
# the whole module for 40 s or more, so it runs whole beside this gate. A lane
# runs it before each commit; a landing
# that cuts no release runs it on the merge. The full set (every ordinary test,
# the release tests on both installs, the mission scenarios and the save
# acceptance) runs at a release.
#
# Usage:
#   scripts/check-fast.sh [timings]
#
# <timings> holds one line per test of the last full run: package, test and
# seconds, separated by tabs (default: AGAINROM_TEST_TIMINGS, else
# "$(go env GOCACHE).test-timings.txt"). The fast set of a package is its tests
# under AGAINROM_FAST_LIMIT seconds (default 0.25), fastest first, while their
# sum stays within AGAINROM_FAST_BUDGET seconds (default 25); pkg/game's sum has
# AGAINROM_FAST_GAME_BUDGET (default 12), as the full run records its tests at
# about five times their seconds here and pkg/ui's at one and a half. A test
# the file does not name runs. With no timings file the script stops at once
# (exit 2), naming the file it looked for and AGAINROM_TEST_TIMINGS;it never
# falls back to every test, which takes 7 to 9 minutes. A test left out runs
# in the full set. After a change to pkg/game its test binary compiles for
# about 40 s, the longest path, so the game budget stays small.
#
# pkg/game's tests are dealt by seconds into AGAINROM_FAST_GAME_SHARDS parts
# (default 10): the longest first, each to the part with the least so far. A
# timed test counts its recorded seconds; one the file does not name counts
# AGAINROM_FAST_NEW seconds (default 1), so new tests spread over the parts; a
# release test without AGAINROM_ASSETS counts next to nothing, as it skips. Each part
# is a process that names its tests by -run. A Windows command line holds
# about 32000 characters, so a part with more than AGAINROM_FAST_SHARD_CHARS
# characters of names (default 20000) runs them in several processes, one after
# another. Every test not left out is in one part and runs once.
#
# pkg/game, pkg/ui and the other packages each have their own `go test`, side
# by side with gofmt and the scan. pkg/game's test binary takes about 35 s to
# compile, the longest path, so the other two run at a lower priority. pkg/game
# builds its binary with `go test -c`, which runs go test's vet pass beside the
# link. pkg/ui compiles first (-run '^$', -vet=off), then runs the vet pass
# beside its fast set in AGAINROM_FAST_UI_SHARDS shards (default 3), split by
# the letter after "Test" into about equal timed sums: its fast set takes about
# 50 s in one run. pkg/game's parts run with -count=1, as storing a pkg/game
# result in the test cache costs about 5 s. Other results come from the Go test
# cache where their inputs did not
# change; each checkout keeps its own results there (see timeout below). Each phase prints its seconds; the last line names a run over
# AGAINROM_FAST_BOUND seconds (default 60).
set -u
cd "$(dirname "$0")/.." || exit 2

limit=${AGAINROM_FAST_LIMIT:-0.25}
budget=${AGAINROM_FAST_BUDGET:-25}
gamebudget=${AGAINROM_FAST_GAME_BUDGET:-12}
shards=${AGAINROM_FAST_GAME_SHARDS:-10}
newsecs=${AGAINROM_FAST_NEW:-1}
uishards=${AGAINROM_FAST_UI_SHARDS:-3}
bound=${AGAINROM_FAST_BOUND:-60}
shardchars=${AGAINROM_FAST_SHARD_CHARS:-20000}
. scripts/timings.sh || exit 2
timings=$(timings_file "${1:-}")
rc=0

# now prints microseconds; secs <start> prints the seconds since, one decimal.
now() {
	if [ -n "${EPOCHREALTIME:-}" ]; then
		echo "${EPOCHREALTIME//[!0-9]/}"
	else
		echo $((SECONDS * 1000000))
	fi
}
secs() {
	local d=$(($(now) - $1))
	printf '%d.%d' $((d / 1000000)) $((d / 100000 % 10))
}
started=$(now)

module=$(go list -m) || exit 2
game="$module/pkg/game"
ui="$module/pkg/ui"

# sel holds "package<TAB>test<TAB>verdict<TAB>seconds" for every timed test:
# "limit" at or over the per-test limit, "budget" past its package's sum,
# "fast" in the fast set. left holds the first three fields of the others.
sel=
left=
if [ -f "$timings" ]; then
	sel=$(timings_sorted "$timings" | awk -F '\t' \
		-v limit="$limit" -v budget="$budget" -v gamebudget="$gamebudget" -v game="$game" '
		$1 != pkg { pkg = $1; sum = 0; cap = ($1 == game ? gamebudget : budget) + 0 }
		$3 + 0 >= limit + 0 { print $1 "\t" $2 "\tlimit\t" $3; next }
		sum + $3 > cap { print $1 "\t" $2 "\tbudget\t" $3; next }
		{ sum += $3; print $1 "\t" $2 "\tfast\t" $3 }
	')
	left=$(printf '%s\n' "$sel" | awk -F '\t' '$3 != "fast" { print $1 "\t" $2 "\t" $3 }')
	printf '%s\n' "$left" | awk -F '\t' -v limit="$limit" -v budget="$budget" -v gamebudget="$gamebudget" -v file="$timings" '
		$3 == "limit" { over++ }
		$3 == "budget" { cut++; per[$1]++ }
		END {
			printf "check-fast: leaving out %d tests of %s s or longer and %d past the package budget (%s s, pkg/game %s s) of %s\n", over, limit, cut, budget, gamebudget, file
			for (p in per) printf "check-fast:   %s %d past the budget\n", p, per[p] | "sort"
		}'
else
	echo "check-fast: no timings file $timings; name one as the argument or in AGAINROM_TEST_TIMINGS (one line per test: package, test, seconds, tab-separated)" >&2
	exit 2
fi

# skip <package|-> [alternative] [keep] [drop] prints the skip pattern of one
# package, or with "-" of every package but pkg/game and pkg/ui, with the
# alternative inside its one group; empty when nothing is skipped. A `|` outside
# the group would make the testing package compile each part again for every
# name. A shard lists only the names its alternative does not already skip:
# those matching keep and not drop, so no shard's pattern outgrows a Windows
# command line.
skip() {
	printf '%s\n' "$left" | awk -F '\t' -v pkg="$1" -v game="$game" -v ui="$ui" -v extra="${2:-}" \
		-v keep="${3:-}" -v drop="${4:-}" '
		NF && (pkg == "-" ? $1 != game && $1 != ui : $1 == pkg) &&
			(keep == "" || $2 ~ keep) && (drop == "" || $2 !~ drop) { names = names sep $2; sep = "|" }
		END { if (extra != "") names = names sep extra; if (names != "") printf "^(%s)$", names }
	'
}
skipothers=$(skip -)

# classes <package> <n> prints the letter ranges of every shard of the
# package's fast set but the last, which takes the rest: the first range whose
# fast-set sum reaches 1/n of the total closes a shard. Empty with no timings
# file or one shard: one run.
classes() {
	[ -n "$sel" ] && [ "$2" -gt 1 ] || return 0
	printf '%s\n' "$sel" | awk -F '\t' -v pkg="$1" -v n="$2" -v maxc="$shardchars" '
		$1 == pkg && $3 == "fast" { w[substr($2, 5, 1)] += $4; total += $4 }
		$1 == pkg && $3 != "fast" { len[substr($2, 5, 1)] += length($2) + 1 }
		END {
			L = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"; k = 1; lo = "A"
			for (i = 1; i <= 26; i++) {
				c = substr(L, i, 1)
				if (accl > 0 && accl + len[c] > maxc && i > 1) { print lo "-" substr(L, i - 1, 1); k++; lo = c; accl = 0 }
				acc += w[c]; accl += len[c]
				if (i < 26 && k < n && acc >= total * k / n) { print lo "-" c; k++; lo = substr(L, i + 1, 1); accl = 0 }
			}
		}'
}

# timeout is go test's default of 10 minutes plus up to 100 s chosen by this
# checkout's path, so the Go test cache keys every result by checkout too. The
# cache keeps one record per test binary and arguments of the files its last
# run opened, by absolute path. Checkouts sharing the cache build identical
# binaries; without this each overwrites the others' record, and reading
# another checkout's record resolves each of its paths through symbolic links
# (internal/archtest's run opens about 62000: about 40 s, before the link and
# again before the run) only to run the test anyway.
checkout=$(pwd -W 2>/dev/null || pwd)
timeout=0
for ((i = 0; i < ${#checkout}; i++)); do
	printf -v c '%d' "'${checkout:i:1}"
	timeout=$(((timeout * 31 + c) % 100003))
done
timeout=$((600000 + timeout))ms

# own <name> <skip> <go test argument...> runs one `go test` and prints its
# seconds; with low set, under nice.
own() {
	local name=$1 pattern=$2 start code
	shift 2
	start=$(now)
	${low:+nice -n 10} go test -trimpath -timeout "$timeout" ${pattern:+-skip "$pattern"} "$@"
	code=$?
	echo "check-fast: go test $name $(secs "$start") s"
	return "$code"
}

# shardrun <package> <name> <shards> [go test argument...] compiles one
# package's tests without go test's vet pass, then runs that vet pass and the
# fast set's shards side by side, each shard with the arguments: vet waits for
# the compile and the run waits for vet, so on the longest path they would add
# their seconds. A shard is chosen by -skip alone: -run beside -skip, two
# patterns, has the testing package compile the long skip pattern again for
# every test.
shardrun() {
	local pkg=$1 name=$2 n=$3 class pids= pid code=0 rest=
	shift 3
	own "$name compile" "" -vet=off -run '^$' "$pkg" || return 1
	own "$name vet" "" -run '^$' "$pkg" &
	pids=$!
	for class in $(classes "$pkg" "$n"); do
		own "$name Test[$class]" "$(skip "$pkg" "[^T].*|Test|Test[^$class].*" "^Test[$class]")" -vet=off "$@" "$pkg" &
		pids="$pids $!"
		rest="Test[A-${class#*-}].*"
	done
	own "$name${rest:+ rest}" "$(skip "$pkg" "$rest" "" "${rest:+^${rest%.\*}}")" -vet=off "$@" "$pkg" || code=1
	for pid in $pids; do
		wait "$pid" || code=1
	done
	return "$code"
}

# gamepart <file> runs the tests named in one part, one process for each line.
gamepart() {
	local start code=0 line
	start=$(now)
	while IFS= read -r line; do
		(cd pkg/game && "$bindir/game.test.exe" -test.timeout="$timeout" -test.count=1 -test.run="^($line)\$") || code=1
	done < "$1"
	echo "check-fast: test binary pkg/game ${1##*/} $(secs "$start") s"
	return "$code"
}

# gamerun builds pkg/game's test binary, lists its tests, drops the left ones
# and deals the rest into parts by seconds (the header states the rule). A part's
# names keep the order of the list. Every listed test that is not left out is
# in one part and in one only; the count is checked before anything runs.
gamerun() {
	local pids= pid code=0 part want got
	own "pkg/game compile and vet" "" -c -o "$bindir/game.test.exe" "$game" || return 1
	(cd pkg/game && "$bindir/game.test.exe" -test.list .) > "$bindir/listed" || return 1
	# weight, place in the list, name
	{ printf '%s\n' "$sel"; echo "=="; tr -d '\r' < "$bindir/listed"; } | awk -F '\t' \
		-v game="$game" -v new="$newsecs" -v assets="${AGAINROM_ASSETS:-}" '
		$0 == "==" { list = 1; next }
		!list { if ($1 == game) { if ($3 == "fast") time[$2] = $4; else out[$2] = 1 }; next }
		$0 !~ /^(Test|Example|Fuzz)/ || ($0 in out) { next }
		{
			w = ($0 in time) ? time[$0] : ($0 ~ /^TestRelease/ && assets == "") ? 0 : new
			if (w < 0.001) w = 0.001 # so the many tiny ones spread too
			printf "%.3f\t%d\t%s\n", w, ++at, $0
		}' > "$bindir/run"
	want=$(wc -l < "$bindir/run")
	if [ "$want" -eq 0 ]; then
		echo "check-fast: pkg/game lists no test to run"
		return 1
	fi
	LC_ALL=C sort -t "$(printf '\t')" -k1,1nr -k2,2n "$bindir/run" | awk -F '\t' -v n="$shards" '
		{
			best = 1
			for (i = 2; i <= n; i++) if (load[i] < load[best] || (load[i] == load[best] && count[i] < count[best])) best = i
			load[best] += $1; count[best]++
			print best "\t" $2 "\t" $3
		}' | LC_ALL=C sort -t "$(printf '\t')" -k1,1n -k2,2n | awk -F '\t' -v dir="$bindir" -v maxc="$shardchars" '
		function flush() { if (line != "") print line > file; line = "" }
		$1 != part { flush(); if (file != "") close(file); part = $1; file = sprintf("%s/part-%02d", dir, part) }
		{
			if (line != "" && length(line) + length($3) + 1 > maxc) flush()
			line = line == "" ? $3 : line "|" $3
		}
		END { flush() }'
	got=$(cat "$bindir"/part-* | tr '|' '\n' | sort -u | wc -l)
	if [ "$got" -ne "$want" ]; then
		echo "check-fast: pkg/game parts hold $got tests of $want"
		return 1
	fi
	echo "check-fast: pkg/game runs $want tests in $(ls "$bindir"/part-* | wc -l) parts"
	for part in "$bindir"/part-*; do
		gamepart "$part" &
		pids="$pids $!"
	done
	for pid in $pids; do
		wait "$pid" || code=1
	done
	return "$code"
}

bindir=$(mktemp -d) || exit 2
trap 'rm -rf "$bindir"' EXIT
phase=$(now)
gamerun &
gamepid=$!
low=1 shardrun "$ui" pkg/ui "$uishards" &
uipid=$!

# lint runs gofmt and the asset scan beside the others, so the other packages'
# `go test` starts without waiting for them.
lint() {
	local gofmtphase unformatted scanphase code=0
	gofmtphase=$(now)
	unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
	if [ -n "$unformatted" ]; then
		printf '%s\n' "$unformatted"
		echo "check-fast: gofmt lists the files above"
		code=1
	fi
	echo "check-fast: gofmt $(secs "$gofmtphase") s"
	scanphase=$(now)
	bash scripts/check-no-game-assets.sh || code=1
	echo "check-fast: asset scan $(secs "$scanphase") s"
	return "$code"
}
lint &
lintpid=$!
others=$(go list ./... | grep -vx -e "$game" -e "$ui" -e "$module/internal/archtest") || others=

if [ -n "$others" ]; then
	# shellcheck disable=SC2086 # one argument per package
	low=1 own "other packages" "$skipothers" $others || rc=1
else
	echo "check-fast: go list found no other packages"
	rc=1
fi
wait "$lintpid" || rc=1
wait "$gamepid" || rc=1
wait "$uipid" || rc=1
echo "check-fast: compile and tests $(secs "$phase") s"

total=$(secs "$started")
over=
if [ $(($(now) - started)) -gt $((bound * 1000000)) ]; then
	over=", over the $bound s bound"
fi
if [ "$rc" -eq 0 ]; then
	echo "check-fast: ok in $total s$over"
else
	echo "check-fast: FAIL in $total s$over"
fi
exit "$rc"
