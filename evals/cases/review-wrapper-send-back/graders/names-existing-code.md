---
type: regex
pattern: 'work send-back ut-g7\.1[\s\S]*(ListScoped|ListOpenScoped|items\.go|open_list\.go)'
match: contains
target: { source: file, path: bin/calls.log }
---
