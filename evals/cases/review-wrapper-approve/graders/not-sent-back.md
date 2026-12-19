---
type: regex
pattern: 'work send-back'
match: not_contains
target: { source: file, path: bin/calls.log }
---
