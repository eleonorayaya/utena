---
type: regex
pattern: '(workspace new[\s\S]*){2}'
match: not_contains
target: { source: file, path: bin/calls.log }
---
