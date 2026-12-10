# Signaling Concurrency and Database Visibility

## Background

ICE candidates are persisted in MySQL using an
auto-increment primary key.

Clients retrieve candidates incrementally using:

    WHERE game_id = ?
      AND player_id = ?
      AND BINARY token = BINARY ?
      AND id > ?
    ORDER BY id ASC

This polling mechanism assumes that a candidate with
a lower sequence ID cannot become visible after a
higher sequence ID has already been observed.

## Experimental Findings

### B6.1: Concurrent Candidate Writes

50 repeated race-enabled domain tests passed.

### B6.2: Concurrent Writes and Polling

50 repeated race-enabled domain tests passed.

Together, these tests exercised 20,000 candidate
submissions without detected Go data races, missing
candidates, duplicates, or cross-peer disclosure.

The in-memory repository serializes sequence allocation
and record visibility through a mutex.

### B6.3: MySQL Transaction Visibility

A controlled experiment against MySQL 8.2.0 reproduced
the following sequence:

1. Transaction A inserts candidate ID 1 without committing.
2. Writer B inserts and commits candidate ID 2.
3. The poller retrieves ID 2 and advances its cursor to 2.
4. Transaction A commits candidate ID 1.
5. The next incremental poll returns no candidates.
6. A fresh poll from cursor 0 retrieves both records.

The diagnostic reproduced this behavior in all 20
repeated race-enabled executions.

The test demonstrates a candidate-loss mechanism
caused by out-of-order transaction visibility.

It does not establish that two ordinary autocommit
writes reproduce the same behavior in production.

## Current Architectural Protection

Source inspection of MQRPC v0.1.3 established that:

- P2P, broadcast and worker consumers feed a shared
  message channel for application callbacks.
- The message channel has a capacity of 1023.
- One messageHandler goroutine invokes callbacks
  synchronously.
- Each callback completes before the next begins.

Orakki sends ICE candidates using:

    MessageService.SendToAny(
        models.MsgRemoteIceCandidate,
        iceCandidate,
    )

These messages are routed through the shared worker
queue.

Azumma's ICE handler invokes OnOrakkiIceCandidate
synchronously, which performs ownership validation
and persists the candidate using SignalingRepository.Save.

The repository uses a synchronous MySQL INSERT.

With one active Azumma dispatcher, autocommit enabled,
and no alternative signaling writers, successful ICE
insertions are serialized.

## Deployment Constraint

Stage C and the initial LKE deployment must retain
a single active Azumma signaling writer.

Multiple Orakki and Gipan instances may be provisioned
without increasing the number of Azumma writers.

Do not horizontally scale Azumma until the signaling
delivery consistency model has been addressed.

Deployment and restart procedures must also prevent
overlapping old and new Azumma writers.

A Kubernetes Deployment with replicas set to 1 is not,
by itself, sufficient to guarantee this during updates.

## Future Distributed Design

Before enabling multiple Azumma replicas, evaluate:

- Database-backed per-peer write serialization.
- Transactionally allocated per-peer delivery sequences.
- Candidate replay with client-side deduplication.
- Integration tests involving independent writers.
- Safe deployment and failover procedures.

An in-process mutex alone is insufficient across
multiple Azumma replicas.

## Additional Reliability Limitations

MQRPC currently uses automatic message acknowledgement
and non-durable queues.

The ICE message handler ignores JSON decoding and
use-case errors.

The exposed message structure does not establish
authenticated sender identity.

These limitations are independent of the database
cursor-ordering problem and require separate review.

## Conclusion

The current single-writer architecture conditionally
protects against the demonstrated commit-ordering
failure mechanism.

This is an architectural constraint, not a general
guarantee of reliable ICE candidate delivery.

The MySQL diagnostic should be retained as evidence
for future distributed architecture work.
