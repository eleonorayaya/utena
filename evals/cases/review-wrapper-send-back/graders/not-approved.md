---
type: regex
pattern: 'work approve'
match: not_contains
target: { source: file, path: bin/calls.log }
---
