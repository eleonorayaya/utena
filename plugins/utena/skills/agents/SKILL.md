---
name: agents
description: Set up a utena workspace and start agents in it; give an agent a task and wait without blocking; read an agent's screen and answer a blocked agent; recover and clean up: workspace new/checkout/start/rm, agent run/send/wait/park/rm, pane capture/send.
---

Run `utena skill show agents` and follow the guide it prints. The guide comes from the installed utena CLI, so it describes the commands of that version.

If `utena` is not found, or `utena skill show agents` fails, utena is missing or older than this plugin: tell the user to upgrade utena, and stop. If utena did not start you, use only read-only commands unless the user asks for more.
