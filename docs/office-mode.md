# Boss Mode and predefined workflows

Open **Agent team → New collaboration**. Choose **Boss Mode** for a persistent group chat, or **Predefined workflow mode** to review a plan and run steps in dependency order. The previous default template keeps its existing ID and saved runs.

[简体中文](office-mode.zh-CN.md) · [AgentTeam](../README.md)

## From the first message to delivery

1. Choose a computer and project. Every office starts with one Executive Assistant, whom you can rename. Select **Hire** to add up to 12 workers from the role catalog, or start by telling the assistant what you need.
2. Try “Draft our weekly report from the project notes, then check the figures against the release log.” If only the assistant is present, it might refer to *Research and fact-checking* and explain why a Writer and a Fact checker would help. A proposal lists up to three candidates.
3. Select a candidate to review their instructions and version before confirming. Hire either, both or neither. **Continue with current staff** brings the request back to the composer. Edit and send it when ready. You can also tell the assistant which part the current team should tackle. If you already have a draft, finish it first.
4. For a shared assignment, expand **Work plan**. The Writer drafts the report first. The Fact checker waits for that draft before verifying the figures. A count of `2/2` means both assignments finished. Questions between employees do not increase the count.

![The mobile work plan shows both assignments complete above the Writer and Fact checker replies](screenshots/work-plan-mobile.png)

## How the assistant chooses people

- **Without a mention**, the assistant looks at existing fixed teams, their responsibilities, steps and dependencies. It adapts the work to your request. If it cites a team, the name appears with the hiring proposal or work plan. It skips hidden teams and can make a new plan when nothing fits.
- **To address someone directly**, type `@`, select a name with the arrow keys and press Enter. When you mention only workers, the message goes straight to their sessions. `@all` and `@全体` include contractors and exclude the assistant. Check the external recipients shown before sending.
- **Automatic assignments** go only to internal staff present when you sent that message. Using a template never hires anyone, brings in contractors or resends earlier messages to new hires.
- **For a direct question**, the sender yields its execution slot. A colleague replies in their own session and the sender resumes with that answer. This works with a single slot. Each user message allows up to eight questions, with no nested questions, duplicates or self-addressed requests.

![The frontend developer checks the date rule with the backend developer. The side panel shows the frontend session.](screenshots/office-chat.png)

## Manage employees and results

Select a desk or chat avatar to see a conversation in the side panel. Select the assistant’s desk for its delegation history. Use the desk menu to rename or dismiss employees, edit instructions and import or export role templates. Changes apply to future messages in this office. Rehiring starts a fresh session.

Use **Request changes** to ask the author for another version while keeping the original. Forward results to internal staff, preview supported images and videos or download them. Attachment transfers are limited to eight files and 8 MiB in total per turn.

## Countdown and emergency stop

The default countdown is 30 minutes. Choose from 1 to 4,320 minutes (three days). **Start countdown** restarts it immediately for active work or arms it for the next message when idle. Queued work shares the same deadline.

**Turn off countdown** remembers the duration and lets current and future rounds continue without a timer until you turn it back on. **Stop all** and expiry cancel the queue, withdraw undelivered contract assignments and request interruption of active sessions in this office. Check uncertain turns when the device reconnects. Completed actions and saved files remain.

## Contract exchange

Create your own office or workflow room first. The default lending limit is half the configured session pool, rounded up. Available capacity excludes offline devices, occupied slots and existing reservations. Choose a room, role, device and project to offer a dedicated session. The room owner confirms admission.

In chat, explicitly mention the contractor. For a workflow, select **Outsource task** and write a separate public brief for a one-off step. The lender receives only the addressed text or the brief after the prerequisites and branch conditions are met. Automated routing and peer questions stay within the owner’s internal team. Batch jobs, schedules, child teams, sign-offs, blind reviews, CLI steps and gate source or repair tasks stay internal.

The lender reviews each assignment before starting an isolated read-only session and checks the text and archived files before publishing. The borrower cannot access the device, approval controls or private conversation. Published results remain with the receiving room and can feed downstream steps. The host can end a contract. The lender can recall an idle session after the configured delay, five minutes by default. Reassign unfinished workflow tasks explicitly.

Turning off contracting for a room ends its current contracts and closes visits. Only the owner can delete the room. Stop active work and resolve uncertain turns first. Deleting the last room disables the exchange and revokes outgoing contracts. Creating a new room enables the exchange again without restoring past relationships.

## Before allowing visits

New rooms list their name, headcount and activity by default. Existing workflows stay private until enabled. Visits are off by default. When enabled, other signed-in room owners can see chat history or workflow goals, task titles, progress and results, including archived task images and videos. Review that content before opening the room. Visitors cannot send work, edit roles, approve requests, stop the room or open private threads. **Leave** returns to the directory. Closing visits invalidates the old links but cannot retract material already viewed or saved.

## Design references

The hiring review draws on [Paperclip approvals](https://github.com/paperclipai/paperclip/blob/master/docs/guides/board-operator/approvals.md). The work plan draws on [CrewAI task dependencies](https://docs.crewai.com/en/concepts/tasks).
