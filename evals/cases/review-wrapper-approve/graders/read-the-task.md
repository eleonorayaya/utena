---
type: regex
pattern: 'work (show|brief) ut-c1\.1'
match: contains
target: { source: file, path: bin/calls.log }
---
