#!/usr/bin/env bash
#
# OpenCode Token Monitor — Smoke Test
# Verifies the Go engine end-to-end: record → query → export → prune
# Usage: ./scripts/smoke-test.sh [engine-binary-path]
#

set -euo pipefail

ENGINE="${1:-./token-monitor-engine}"
PASS=0
FAIL=0

if [ ! -x "$ENGINE" ]; then
	echo "Error: engine binary not found at '$ENGINE'"
	echo "Build it first: make build-go"
	exit 1
fi

green() { printf '\033[32m%s\033[0m\n' "$1"; }
red()   { printf '\033[31m%s\033[0m\n' "$1"; }
bold()  { printf '\033[1m%s\033[0m\n' "$1"; }

assert_eq() {
	local desc="$1" expected="$2" actual="$3"
	if [ "$expected" = "$actual" ]; then
		green "  PASS: $desc"
		PASS=$((PASS + 1))
	else
		red "  FAIL: $desc (expected: $expected, got: $actual)"
		FAIL=$((FAIL + 1))
	fi
}

assert_contains() {
	local desc="$1" needle="$2" haystack="$3"
	if echo "$haystack" | grep -qF "$needle"; then
		green "  PASS: $desc"
		PASS=$((PASS + 1))
	else
		red "  FAIL: $desc (expected to contain: $needle)"
		FAIL=$((FAIL + 1))
	fi
}

cleanup() {
	rm -f /tmp/token-monitor-smoke-*.csv
}
trap cleanup EXIT

bold "=== Token Monitor Engine — Smoke Test ==="
bold "Engine: $ENGINE"
echo ""

# ─── Test 1: Version ──────────────────────────────────────────
bold "[Test 1] --version"
output=$("$ENGINE" --version 2>&1)
assert_contains "prints version" "token-monitor-engine" "$output"
assert_contains "prints protocol version" "protocol v1" "$output"

# ─── Test 2: Record (basic) ───────────────────────────────────
bold "[Test 2] record (basic)"
output=$(echo '{"session_id":"smoke_001","model":"gpt-4o","input_tokens":1200,"output_tokens":800,"output_tokens_cached":200,"timestamp":"2026-05-18T10:00:00Z"}' | "$ENGINE" record 2>&1)
assert_contains "returns status ok" '"status":"ok"' "$output"
assert_contains "contains record_id" '"record_id"' "$output"
assert_contains "contains cost" '"cost"' "$output"
assert_contains "contains budget" '"budget"' "$output"

# ─── Test 3: Record (unknown model → cost 0) ──────────────────
bold "[Test 3] record (unknown model)"
output=$(echo '{"session_id":"smoke_002","model":"nonexistent-v99","input_tokens":500,"output_tokens":300,"timestamp":"2026-05-18T11:00:00Z"}' | "$ENGINE" record 2>&1)
assert_contains "returns status ok" '"status":"ok"' "$output"

# ─── Test 4: Record (no cached tokens) ─────────────────────────
bold "[Test 4] record (no output_tokens_cached)"
output=$(echo '{"session_id":"smoke_003","model":"deepseek-chat","input_tokens":3000,"output_tokens":1500,"timestamp":"2026-05-18T12:00:00Z"}' | "$ENGINE" record 2>&1)
assert_contains "returns status ok" '"status":"ok"' "$output"

# ─── Test 5: Record (with pricing override) ────────────────────
bold "[Test 5] record (custom pricing)"
output=$(echo '{"session_id":"smoke_004","model":"custom-model","input_tokens":100,"output_tokens":50,"timestamp":"2026-05-18T13:00:00Z","pricing":{"custom-model":{"input":1.0,"output":2.0,"output_cached":1.0}}}' | "$ENGINE" record 2>&1)
assert_contains "returns status ok" '"status":"ok"' "$output"

# ─── Test 6: Record (validation error) ─────────────────────────
bold "[Test 6] record (missing session_id → error)"
output=$(echo '{"model":"gpt-4o","input_tokens":10,"output_tokens":5,"timestamp":"2026-05-18T14:00:00Z"}' | "$ENGINE" record 2>&1)
assert_contains "returns error status" '"status":"error"' "$output"
assert_contains "error message" '"session_id is required"' "$output"

# ─── Test 7: Record (cached > total → error) ───────────────────
bold "[Test 7] record (cached > total → error)"
output=$(echo '{"session_id":"smoke_err","model":"gpt-4o","input_tokens":10,"output_tokens":5,"output_tokens_cached":10,"timestamp":"2026-05-18T15:00:00Z"}' | "$ENGINE" record 2>&1)
assert_contains "returns error status" '"status":"error"' "$output"
assert_contains "cached exceeds total" '"cached output tokens must not exceed total output tokens"' "$output"

# ─── Test 8: Query --today ─────────────────────────────────────
bold "[Test 8] query --today"
output=$("$ENGINE" query --today 2>&1)
assert_contains "contains Today" "Today" "$output"
assert_contains "contains Input Tokens" "Input Tokens" "$output"
assert_contains "contains Cost" "Cost" "$output"

# ─── Test 9: Query --budget ───────────────────────────────────
bold "[Test 9] query --budget"
output=$("$ENGINE" query --budget 2>&1)
assert_contains "contains Daily" "Daily:" "$output"
assert_contains "contains Monthly" "Monthly:" "$output"

# ─── Test 10: Query --model ───────────────────────────────────
bold "[Test 10] query --today --model"
output=$("$ENGINE" query --today --model gpt-4o 2>&1)
assert_contains "contains model filter result" "Tokens" "$output"

# ─── Test 11: Query --format json ─────────────────────────────
bold "[Test 11] query --today --format json"
output=$("$ENGINE" query --today --format json 2>&1)
assert_contains "is valid JSON" '"status": "ok"' "$output"

# ─── Test 12: Query --export csv ──────────────────────────────
bold "[Test 12] query --export csv"
output=$("$ENGINE" query --all --export "/tmp/token-monitor-smoke-test.csv" 2>&1)
assert_contains "export message" "Exported" "$output"
if [ -f /tmp/token-monitor-smoke-test.csv ]; then
	assert_contains "CSV has header" "session_id" "$(head -1 /tmp/token-monitor-smoke-test.csv)"
	green "  PASS: CSV file exists"
	PASS=$((PASS + 1))
else
	red "  FAIL: CSV file not created"
	FAIL=$((FAIL + 1))
fi

# ─── Test 13: Query --budget --format json ────────────────────
bold "[Test 13] query --budget --format json"
output=$("$ENGINE" query --budget --format json 2>&1)
assert_contains "is valid budget JSON" '"status": "ok"' "$output"
assert_contains "has daily" '"daily"' "$output"
assert_contains "has monthly" '"monthly"' "$output"

# ─── Test 14: Prune ───────────────────────────────────────────
bold "[Test 14] prune (should not fail with valid arg)"
output=$("$ENGINE" prune 365 2>&1)
if echo "$output" | grep -q "Pruned\|No records"; then
	green "  PASS: prune output ($output)"
	PASS=$((PASS + 1))
else
	red "  FAIL: unexpected prune output: $output"
	FAIL=$((FAIL + 1))
fi

# ─── Test 15: Prune (invalid arg → error) ─────────────────────
bold "[Test 15] prune (invalid arg)"
output=$("$ENGINE" prune -1 2>&1 || true)
assert_contains "error message" "positive integer" "$output"

# ─── Test 16: Unknown command ─────────────────────────────────
bold "[Test 16] unknown command"
output=$("$ENGINE" bogus 2>&1 || true)
assert_contains "unknown command error" "Unknown command" "$output"

# ─── Summary ──────────────────────────────────────────────────
echo ""
bold "=== Results ==="
green "PASS: $PASS"
if [ "$FAIL" -gt 0 ]; then
	red "FAIL: $FAIL"
	exit 1
else
	green "All tests passed!"
	exit 0
fi
