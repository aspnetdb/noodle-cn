---
schema_version: 1
expected_failure: false
bug: false
source_hash: 9ddbd395ccea961ca8561b196182d19cea4301e25017339b3cd58bb49f1637c3
---

## Expected Events

```ndjson
{"type":"init","message":"opencode session started","timestamp":"2027-01-01T06:53:10.39Z"}
{"type":"action","message":"write hello.txt","timestamp":"2027-01-01T06:53:11.198Z"}
{"type":"action","message":"$ xxd hello.txt","timestamp":"2027-01-01T06:53:14.38Z"}
{"type":"action","message":"text:DONE","timestamp":"2027-01-01T06:53:16.79Z"}
{"type":"result","message":"step complete","timestamp":"2027-01-01T06:53:16.793Z","tokens_in":193,"tokens_out":4}
```

## Expected Error

```json

```
