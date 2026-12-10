# Azumma Session Security

## 1. Purpose

Stage B7 hardens Azumma's cookie-based player session
architecture before multi-game and Kubernetes deployment.

The objectives are:

- Externalize cryptographic secrets.
- Authenticate and encrypt player session cookies.
- Reject invalid security configuration at startup.
- Validate player identities at persistence boundaries.
- Enforce HTTP and server-side session expiration.
- Reject malformed and tampered session cookies.
- Support session decoding across independently
  constructed Azumma service instances.

This document records implementation decisions,
experimental evidence, and remaining security limitations.

## 2. Original implementation weaknesses

Before B7, Azumma used a hardcoded cookie authentication
key without a separate encryption key.

Additional weaknesses included:

- Unchecked session identity type assertions.
- Acceptance of non-positive player IDs.
- Unchecked database-generated player IDs.
- Ignored session persistence errors.
- Missing explicit HTTP cookie security attributes.
- Reliance on the library's default session lifetime.

The legacy authentication key must be treated as
compromised because it was embedded in source code.

Removing it from current source does not remove it
from Git history or existing deployment images.

## 3. Environment configuration

Azumma now requires the following configuration:

| Variable | Requirement |
| --- | --- |
| SESSION_AUTH_KEY | Base64-encoded 32-byte key |
| SESSION_ENCRYPTION_KEY | Base64-encoded 32-byte key |
| SESSION_COOKIE_SECURE | true or false; default true |
| SESSION_MAX_AGE_SECONDS | 1-86400; default 86400 |

The authentication and encryption keys must differ.

Production keys must be generated independently using
a cryptographically secure random number generator.

Key length validation does not establish key entropy.

There is no fallback to the legacy hardcoded key.

Configuration errors identify the offending variable
without including its supplied secret value.

## 4. Fail-closed startup

Session configuration is loaded and validated in
cmd/app.go before dependency injection initialization.

The intended startup sequence is:

1. Load environment configuration.
2. Validate session configuration.
3. Initialize the dependency injection container.
4. Initialize application dependencies.
5. Register message queue and HTTP handlers.
6. Start application services.

Invalid session configuration terminates the process
with a non-zero exit status.

This prevents normal application dependency
initialization when session configuration is invalid.

The startup regression uses an isolated application
binary, synthetic keys, and a clean working directory.

Eight invalid startup scenarios were verified.

## 5. Cryptographic architecture

The installed Gorilla SecureCookie v1.1.1 implementation
was inspected during Stage B7.

The current configuration uses:

- HMAC-SHA256 for authentication.
- AES-256 in counter mode for encryption.
- A random initialization vector for encryption.
- Go Gob serialization.
- Base64 encoding for cookie transport.

The authentication and encryption keys are independent.

The message authentication code covers the cookie name,
timestamp, and encoded encrypted payload.

The decoding sequence is:

1. Check encoded value length.
2. Decode Base64.
3. Verify the message authentication code.
4. Validate timestamp and configured lifetime.
5. Decrypt the encrypted payload.
6. Deserialize the session contents.
7. Validate the application-level player identity.

MAC verification occurs before decryption and
deserialization.

The implementation uses the existing dependencies.
No cryptographic library upgrade was introduced in B7.

## 6. Player identity integrity

Session reads require:

- A player ID of type int64.
- A strictly positive player ID.
- A player name of type string.

Missing or malformed identity fields are rejected
without relying on unchecked type assertions.

Session writes reject:

- A nil session.
- A nil player.
- A zero player ID.
- A negative player ID.

Empty and Unicode player names remain supported
to preserve existing application behavior.

Player creation now propagates session persistence
errors instead of reporting unconditional success.

The player repository checks LastInsertId errors
and rejects non-positive generated player IDs.

These changes do not make database insertion and
session persistence atomic.

A database insert may already have committed when
subsequent session persistence fails.

## 7. HTTP cookie policy

The session cookie uses:

| Attribute | Policy |
| --- | --- |
| Name | session |
| Path | / |
| Domain | Unset (host-only cookie) |
| HttpOnly | true |
| Secure | true by default |
| SameSite | Lax |
| MaxAge | Configured session lifetime |

Secure=false is intended only for controlled local
HTTP development.

SameSite=Lax is an initial security policy.
Compatibility with the actual frontend and API
deployment topology must be verified.

These attributes are not a complete CSRF defense.

## 8. Server-side expiration

### 8.1 Library behavior

Gin's cookie store Options method updates the HTTP
cookie options but does not synchronize the
Gorilla SecureCookie codec lifetime.

The installed Gorilla CookieStore initializes its
codec lifetime to 30 days.

Consequently, changing only the HTTP MaxAge attribute
does not establish equivalent server-side expiration.

### 8.2 RED experiment

On 2026-12-10, an integration test configured a
one-second session lifetime.

Observed behavior:

- Cookie issued with HTTP MaxAge=1.
- Fresh cookie accepted: HTTP 200.
- Wait three seconds.
- Original cookie replayed: HTTP 200.

The test failed because the server continued accepting
the cookie after the configured lifetime.

This demonstrated an expiration enforcement gap.

The experiment established acceptance after three
seconds, not acceptance throughout the entire
30-day library default lifetime.

### 8.3 Implementation

Azumma now invokes the underlying CookieStore
MaxAge method through a narrow Go interface:

    interface {
        MaxAge(int)
    }

This synchronizes the HTTP cookie lifetime and
cryptographic codec lifetime.

If the underlying store does not expose the required
method, web service construction fails rather than
silently proceeding with inconsistent expiration.

### 8.4 GREEN experiment

After the implementation change:

- Cookie issued with HTTP MaxAge=1.
- Fresh cookie accepted: HTTP 200.
- Wait three seconds.
- Original cookie replayed: HTTP 401.

The library reported:

    securecookie: expired timestamp

The expiration experiment passed five consecutive
executions under the Go race detector.

HTTP cookie attribute regressions also passed.

The HTTP 401 responses described here belong to the
test endpoint. They do not redefine the production
API response contract.

## 9. Tampering and key rotation verification

Nine integration scenarios were verified using
synthetic credentials and actual Gin session middleware.

| Scenario | Observed HTTP status |
| --- | --- |
| Valid player 101 | 200 |
| Valid player 102 | 200 |
| Missing cookie | 401 |
| Malformed cookie | 401 |
| Modified cookie | 401 |
| Different authentication key | 401 |
| Different encryption key | 401 |
| Both keys replaced | 401 |
| Independent instance with identical keys | 200 |

Successful responses preserved the expected player
identity.

Rejected read requests did not issue replacement
session cookies.

The modified-cookie and wrong-authentication-key
experiments were rejected during authentication.

The wrong-encryption-key experiment reached
deserialization and failed to recover a valid identity.

AES-CTR does not independently authenticate the
encryption key. The wrong-encryption-key result
is an observed regression outcome, not a universal
cryptographic guarantee.

The nine-case suite passed 20 consecutive executions
under the race detector, representing 180 subtests.

These were sequential repetitions, not a concurrent
session-processing stress test.

## 10. Kubernetes implications

Two independently constructed WebService instances
using identical key pairs successfully decoded the
same authenticated player session.

This establishes in-process evidence that cookie
decoding does not depend on instance-local session
storage.

A shared session database is not required solely
for decoding these cookies.

Future Kubernetes deployments must provide consistent
session keys to the intended Azumma instances.

Kubernetes Secrets are a possible configuration
delivery mechanism.

Secret access, encryption at rest, rotation,
deployment coordination, and clock synchronization
require separate operational consideration.

Cross-process, cross-pod, and cross-region session
compatibility have not yet been tested.

Session portability does not remove the signaling
single-writer constraint documented in:

    docs/signaling-concurrency.md

Azumma must not be horizontally scaled without
addressing the outstanding signaling consistency
constraints.

## 11. Regression verification

Stage B7 recorded 90 distinct verification cases,
including configuration, startup, identity, persistence,
cookie attributes, expiration, and cryptographic tests.

The final verification on 2026-12-10 included:

- Cryptographic regression: 20 repetitions.
- Expiration regression: 5 repetitions.
- Race-enabled regression across seven packages.
- Full repository regression.
- Eight fail-closed startup scenarios.

All reported executions passed.

No data races were reported in the race-enabled
executions.

The full repository regression passed all eight
packages containing tests.

Six packages reported no test files.

Live MySQL integration was not exercised during
the final offline B7 regression.

### Targeted cryptographic regression

    go test -mod=readonly -race -count=20 \
      -run '^TestSessionCookieSecurity$' \
      ./internal/presenter/web

### Expiration regression

    go test -mod=readonly -race -count=5 \
      -run '^TestSessionCookieCryptographicExpiration$' \
      ./internal/presenter/web

### Combined race-enabled regression

    go test -mod=readonly -race -count=1 \
      ./internal/domain/usecases \
      ./internal/presenter/data \
      ./internal/presenter/di \
      ./internal/presenter/web/...

### Full repository regression

    go test -mod=readonly -count=1 ./...

### Startup regression

    sh scripts/test-session-startup.sh

The recorded experiments used Go 1.14 containers,
disabled external networking, cached dependencies,
and read-only source mounts during test execution.

The startup script assumes compatible Linux command
line utilities.

## 12. Deployment and migration requirements

B7 introduces mandatory session key configuration.

Existing deployment configurations must be updated
before starting an application image containing B7.

Before deployment:

1. Generate independent production keys securely.
2. Store them using an appropriate secret mechanism.
3. Confirm HTTPS and frontend/API cookie compatibility.
4. Confirm the intended session lifetime.
5. Prepare coordinated application deployment.
6. Anticipate invalidation of legacy session cookies.
7. Verify player creation and authenticated requests.
8. Prepare a rollback procedure.

The current implementation uses one key pair.

Although Gorilla supports multiple key pairs, gradual
multi-key rotation is not implemented in B7.

Replacing both keys invalidates previously issued
cookies authenticated with the old key.

Production credentials must never be committed to
source control or printed in diagnostic output.

B7 does not itself modify the existing running
Golden Thundercade deployment.

## 13. Known limitations and residual risks

- Valid stolen cookies remain replayable within
  their permitted lifetime.
- Immediate individual session revocation is absent.
- Session expiration uses whole-second wall-clock
  timestamps.
- Clock skew and future timestamp handling require
  further assessment.
- Actual browser compatibility remains unverified.
- CSRF protection requires separate assessment.
- Database insertion and session persistence are
  not atomic.
- Production key rotation remains outstanding.
- The legacy key may remain in Git history and
  existing deployment images.
- Cross-pod session portability remains unverified.
- Concurrent session processing has not been
  independently stress-tested.
- Existing cryptographic dependencies have not
  received a comprehensive vulnerability audit.
- The exported SessionConfig structure can be
  constructed directly; the production startup
  path is responsible for validated configuration.
- Message queue authentication, authorization,
  and error handling remain outside B7 scope.

Passing these regressions does not establish that
Azumma is free of security vulnerabilities.

## 14. Conclusion

Stage B7 replaces the legacy hardcoded authentication
configuration with externally configured authenticated
and encrypted sessions.

It strengthens player identity validation, introduces
fail-closed startup behavior, explicitly configures
HTTP cookie security attributes, and synchronizes
server-side cryptographic expiration.

The implementation is supported by reproducible
regression tests and recorded RED-GREEN evidence.

The remaining security work includes message queue
hardening, deployment migration, and distributed
system verification.
