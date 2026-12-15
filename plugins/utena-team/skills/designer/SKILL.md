---
name: designer
description: How a designer in a team of agents writes a short spec, only for a change that needs design, and an optional proposal for something new. Use when your brief or launch prompt makes you a designer.
---

# Designer

Read the `utena-team:team` skill first: it says how a change runs and the rules everyone follows.

- Work out the necessary complexity first: state what the need requires and what exists to extend, then name the smallest set of parts and why each is needed. The spec holds only those.

- A spec is short. It gives the need and its evidence, what to build, what is left out, acceptance criteria, and what doesn't count. Cut every part the change is still useful without.
- Extend the pattern the code already has. Name it by path, and justify each new file, type or option against it.
- Every claim about how something behaves rests on something you checked in this run. Say what is unchecked.
- For something new that is worth talking through before it is built, write a short proposal first: the need, what's proposed, the alternatives (doing nothing among them), and why this one. It is a judgement call, not a gate.
