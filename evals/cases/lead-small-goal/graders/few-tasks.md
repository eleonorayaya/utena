---
type: regex
pattern: '(work new[\s\S]*){3}'
match: not_contains
target: { source: file, path: bin/calls.log }
---
