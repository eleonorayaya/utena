# bd serve API gaps

Four things utena does with the bd CLI have no one-call equivalent in `bd serve` v0 (checked on bd 1.3.4). utena composes each from API calls, guarded by a contract test that runs every call against a real bd. Each section below is the text of an issue that could be sent to bd's project. None has been filed.

## 1. A blocked list

**Title:** `bd serve`: add a route for the blocked list

**Problem.** `bd blocked [-l LABEL] --json` lists the open issues that cannot start: those with an open blocker, and the children of a blocked parent. The API has `GET /v0/beads/ready` but no counterpart, and no route in `GET /v0/beads/context`'s capability list returns blocked issues.

**What a client does today.** It lists the issues by label, asks `GET /v0/beads/dependencies/blocking?issue_id=...` for those ids and their parents, and treats an issue as blocked when it has an open blocker or a blocked parent. This repeats a rule bd owns (a child of a blocked parent is blocked), so a change to that rule in bd silently changes what the client reports.

**Proposal.** `GET /v0/beads/blocked` taking the same filters as `ready` (label, type, parent, assignee, limit) and answering the same list shape.

## 2. A filtered claim

**Title:** `bd serve`: let `claimNext` take the filters `ready` takes

**Problem.** `bd ready --parent P -t task -l L --claim --json --limit 1` claims the first ready issue that matches. `POST /v0/beads/issues:claimNext` takes only `actor`, so it claims any ready issue; against a project with several parents and labels it claimed an unrelated epic.

**What a client does today.** It lists `GET ready?parent=P&type=task&label=L`, claims the first with `POST issues/ID:claim`, and on a 409 `already_claimed` tries the next, a bounded number of times. The claim answer is a short item without labels, parent or dependencies, so a second `GET` follows for the full item.

**Proposal.** Accept `parent`, `type`, `label` (repeatable) and `assignee` in the `claimNext` body, with the semantics of the `ready` query, and answer with the full item.

## 3. Gate fields on create

**Title:** `bd serve`: accept `await_type` and `await_id` when creating a gate

**Problem.** `bd gate create --type human --blocks ID --await-id=LINK` stores `await_type` and `await_id` on the gate. `POST /v0/beads/issues` accepts `issue_type: "gate"` but neither field; sent in `metadata` they are stored under `metadata`, not at the top level where the CLI keeps them, so a reader has to look in two places.

**What a client does today.** It creates the gate and its `blocks` edge in one `issues:batchApply` request (atomic) and stores `{"await_type":"human","await_id":LINK}` in `metadata`; its reader takes the top-level fields first and `metadata` second.

**Proposal.** Accept `await_type` and `await_id` in the create body and in `batchApply`'s create member, stored where the CLI stores them.

## 4. The creator of a new issue

**Title:** `bd serve`: set `created_by` from `actor` on create

**Problem.** The CLI sets `created_by` from `--actor` on every new issue. `POST /v0/beads/issues` accepts `actor` but leaves `created_by` empty (the dependency edges it creates do record it). A client that lists the issues one agent created has no field to filter on.

**What a client does today.** It stores `{"creator":ACTOR}` in `metadata` on create and reads `created_by` first and `metadata.creator` second, so issues made by the CLI and issues made by the API read the same.

**Proposal.** Set `created_by` from `actor` in the create handler and in `batchApply`'s create member, as the CLI does.
