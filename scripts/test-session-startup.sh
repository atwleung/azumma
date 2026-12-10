#!/bin/sh

set -eu

WORK_DIR=$(mktemp -d)
trap 'rm -rf "$WORK_DIR"' EXIT

echo "===== Build isolated Azumma binary ====="

go build -mod=readonly \
  -o "$WORK_DIR/azumma" ./cmd

mkdir "$WORK_DIR/clean"
cd "$WORK_DIR/clean"

AUTH_KEY=$(printf "%032d" 0 | base64 -w0)
ENC_KEY=$(printf "%032d" 1 | base64 -w0)

passed=0

run_case() {
    name="$1"
    expected="$2"
    shift 2

    echo
    echo "===== $name ====="

    rc=0

    output=$(timeout 10s env -i \
        PATH=/usr/bin:/bin \
        GIN_MODE=test \
        "$@" \
        "$WORK_DIR/azumma" 2>&1) || rc=$?

    echo "Exit status: $rc"

    if [ "$rc" -ne 1 ]; then
        echo "FAIL: expected exit status 1"
        exit 1
    fi

    if ! printf "%s\n" "$output" |
        grep -F "session configuration invalid:" |
        grep -F "$expected" >/dev/null; then
        echo "FAIL: expected security diagnostic"
        exit 1
    fi

    for key in \
        "$AUTH_KEY" \
        "$ENC_KEY" \
        "invalid-auth!" \
        "invalid-enc!"; do

        if printf "%s\n" "$output" |
            grep -F "$key" >/dev/null; then
            echo "FAIL: key material disclosed"
            exit 1
        fi
    done

    printf "%s\n" "$output"

    passed=$((passed + 1))
    echo "PASS: $name"
}

run_case "Both keys missing" \
    SESSION_AUTH_KEY

run_case "Authentication key missing" \
    SESSION_AUTH_KEY \
    SESSION_ENCRYPTION_KEY="$ENC_KEY"

run_case "Encryption key missing" \
    SESSION_ENCRYPTION_KEY \
    SESSION_AUTH_KEY="$AUTH_KEY"

run_case "Malformed authentication key" \
    SESSION_AUTH_KEY \
    SESSION_AUTH_KEY="invalid-auth!" \
    SESSION_ENCRYPTION_KEY="$ENC_KEY"

run_case "Malformed encryption key" \
    SESSION_ENCRYPTION_KEY \
    SESSION_AUTH_KEY="$AUTH_KEY" \
    SESSION_ENCRYPTION_KEY="invalid-enc!"

run_case "Identical keys" \
    SESSION_ENCRYPTION_KEY \
    SESSION_AUTH_KEY="$AUTH_KEY" \
    SESSION_ENCRYPTION_KEY="$AUTH_KEY"

run_case "Invalid Secure flag" \
    SESSION_COOKIE_SECURE \
    SESSION_AUTH_KEY="$AUTH_KEY" \
    SESSION_ENCRYPTION_KEY="$ENC_KEY" \
    SESSION_COOKIE_SECURE="maybe"

run_case "Invalid session lifetime" \
    SESSION_MAX_AGE_SECONDS \
    SESSION_AUTH_KEY="$AUTH_KEY" \
    SESSION_ENCRYPTION_KEY="$ENC_KEY" \
    SESSION_MAX_AGE_SECONDS="0"

echo
echo "===== Startup regression summary ====="
echo "$passed/8 startup tests passed"
