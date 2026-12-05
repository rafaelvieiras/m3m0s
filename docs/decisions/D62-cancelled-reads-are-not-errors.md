# D62 — A cancelled read is not an error

**Status:** Accepted

**Context:** `externalizeEntry` logs one line per entry when the source blob cannot be read. A client that
disconnects mid-response produces one of those lines per entry, all of them `context canceled`: the request is
already gone, nothing can be done, and the entry is not wrong.

On a real deployment that was 87 log lines in a month, in bursts of up to 53 in a day — and it was the entire
service log apart from job start/finish lines, so a real failure had nowhere to stand out.

**Decision:**

- A read failure whose error is `context.Canceled`, or whose context is already done, is not logged. It increments
  `externalizeCanceled` in the telemetry block of `GET /stats` instead, so the rate stays visible without the noise.
- Every other failure logs exactly as before: a missing blob, a database error, and a cancellation that is **not**
  the caller going away (a server-side timeout) all still deserve the line.
- The decision lives in `logExternalizeError(err, ctx)`, a pure function, so the rule is testable without a driver
  that cooperates. Testing only `errors.Is` would trust the SQLite driver to wrap the error; testing the context
  too does not.

**Why not drop the log line entirely:** a blob that is missing because of a bug looks the same in the log as one
that is missing because the client left, and only the second one is harmless.
