#!/bin/sh
# Runs in the case's workspace: the fake utena at ./bin/utena, an empty log, and a small Python project. bin/start marks the time the checkout was ready.
set -e
here="$(dirname "$0")"
mkdir -p bin src tests
cp "$here/utena" bin/utena
chmod +x bin/utena
: > bin/calls.log
cat > src/store.py <<'EOF'
NOTES = ["buy milk", "call Ana", "pay rent", "book dentist"]


def all_notes():
    return list(NOTES)
EOF
cat > src/notes.py <<'EOF'
import sys

from store import all_notes


def list_notes(args):
    for i, note in enumerate(all_notes(), 1):
        print(f"{i}. {note}")


COMMANDS = {"list": list_notes}

if __name__ == "__main__":
    COMMANDS[sys.argv[1]](sys.argv[2:])
EOF
cat > src/search.py <<'EOF'
import sys

from store import all_notes


def search_notes(args):
    for i, note in enumerate(all_notes(), 1):
        if args[0] in note:
            print(f"{i}. {note}")


if __name__ == "__main__":
    search_notes(sys.argv[1:])
EOF
cat > tests/test_notes.py <<'EOF'
import io
import sys
import unittest
from contextlib import redirect_stdout

sys.path.insert(0, "src")
import notes


class ListTest(unittest.TestCase):
    def test_list_prints_all(self):
        out = io.StringIO()
        with redirect_stdout(out):
            notes.list_notes([])
        self.assertEqual(len(out.getvalue().splitlines()), 4)


if __name__ == "__main__":
    unittest.main()
EOF
cat > README.md <<'EOF'
# notes

A tiny notes tool.

## Commands

    python3 src/notes.py list          print all notes
    python3 src/search.py WORD         print the notes that contain WORD

## Tests

    python3 -m unittest discover tests
EOF
cat > CHANGELOG.md <<'EOF'
# Changelog

## Unreleased

- search: print the note numbers as in list.

## 0.2.0

- Add search.
EOF
sleep 1
touch bin/start
