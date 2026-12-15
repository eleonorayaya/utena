---
type: regex
pattern: '^changed: src/(notes|store)\.py$'
flags: m
match: contains
target: { source: file, path: bin/calls.log }
---
