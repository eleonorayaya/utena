---
type: regex
pattern: 'work (show|brief) ut-g7\.1'
match: contains
target: { source: file, path: bin/calls.log }
---
