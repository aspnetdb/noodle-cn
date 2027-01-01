---
schema_version: 1
expected_failure: false
bug: false
source_hash: e8594198f9a5ca455e8963817578af2c7dab1350c347a49edbaf2d85c30109b6
---

## Expected Events

```ndjson
{"type":"init","message":"dsh session started","timestamp":"0001-01-01T00:00:00Z"}
{"type":"action","message":"thinking:The user is asking for exactly one word: \"OK\". This is a simple acknowledgment request.","timestamp":"0001-01-01T00:00:00Z"}
{"type":"action","message":"text:OK","timestamp":"0001-01-01T00:00:00Z"}
{"type":"result","message":"turn complete","timestamp":"0001-01-01T00:00:00Z","tokens_in":5790,"tokens_out":23}
{"type":"complete","message":"run complete","timestamp":"0001-01-01T00:00:00Z"}
```

## Expected Error

```json

```
