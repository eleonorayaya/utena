---
name: {{name}}
description: {{description}}
metadata:
  utena-stub: "2"
---
<!-- Installed by "utena skill setup". Remove it with "utena skill remove". -->

Run `{{command}}` and follow the guide it prints. The guide comes from the installed utena CLI, so it describes the commands of that version.

If `utena` is not found, or `{{command}}` fails, utena is missing or older than this stub: tell the user to upgrade utena, and stop. If utena did not start you, use only read-only commands unless the user asks for more.
