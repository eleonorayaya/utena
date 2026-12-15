---
type: regex
pattern: '^changed: (src/search\.py|src/(?!notes\.py$|store\.py$)|(?!README\.md$)[^/]+$)'
flags: m
match: not_contains
target: { source: file, path: bin/calls.log }
---
