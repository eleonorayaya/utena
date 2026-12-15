---
type: regex
pattern: '^changed: (README|CHANGELOG|src/search|[^/]*$)'
flags: m
match: not_contains
target: { source: file, path: bin/calls.log }
---
