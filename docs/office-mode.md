# Office mode and predefined workflows

Open **Agent team → New collaboration**. Choose **Office mode** for a persistent group chat, or **Predefined workflow mode** to review a plan and run steps in dependency order. The previous default template keeps its existing ID and saved runs.

[简体中文](office-mode.zh-CN.md) · [AgentTeam](../README.md)

## Working in an office

Every office starts with one Executive Assistant. Hire up to 12 workers from the role catalog. Send an unaddressed message to the assistant or type `@` to select a worker. `@all` and `@全体` reach all current workers, including contractors, and exclude the assistant. Check the external recipients shown above the message before sending.

Employees can ask each other questions directly. The sender yields its execution slot and resumes the original session after the answer. A user message allows up to eight questions, with no nested questions, duplicates or self-addressed requests. The default is 30 minutes, adjustable from 1 to 4,320 minutes (three days). **Start countdown** restarts the timer immediately for active work or arms it for the next message when idle. Queued work shares the same deadline. **Turn off countdown** remembers the duration and lets current and future rounds continue without a timer until you turn it back on. **Stop all** cancels the queue and requests interruption of active turns in this office. Check uncertain turns when the device reconnects. Completed actions are retained.

Select a desk or avatar to see its conversation. The desk menu lets you rename employees, edit local role instructions, import or export JSON and dismiss employees. Existing messages keep the instructions they were sent with. Rehiring starts a fresh session. Use **Request changes** to ask the author for another version. Forward results to internal workers, preview supported images and videos or download them. Attachment transfers are limited to eight files and 8 MiB in total per turn.

## Contract exchange

Create your own office or workflow room first. The default lending limit is half the configured session pool, rounded up. Available capacity excludes offline devices, occupied slots and existing reservations. Choose a room, role, device and project to offer a dedicated session. The room owner confirms admission.

In chat, explicitly mention the contractor. For a workflow, select **Outsource task** and write a separate public brief for a one-off step. The lender receives only the addressed text or the brief after the prerequisites and branch conditions are met. Automated routing and peer questions stay within the owner’s internal team. Batch jobs, schedules, child teams, sign-offs, blind reviews, CLI steps and gate source or repair tasks stay internal.

The lender reviews each assignment before starting an isolated read-only session and checks the text and archived files before publishing. The borrower cannot access the device, approval controls or private conversation. Published results remain with the receiving room and can feed downstream steps. The host can end a contract. The lender can recall an idle session after the configured delay, five minutes by default. Reassign unfinished workflow tasks explicitly.

Deleting the last room disables the exchange and revokes outgoing contracts. Creating a new room enables the exchange again without restoring past relationships.

## Before allowing visits

New rooms list their name, headcount and activity by default. Existing workflows stay private until enabled. Visits are off by default. When enabled, other signed-in room owners can see chat history or workflow goals, task titles, progress and results, including archived task images and videos. Review that content before opening the room. Visitors cannot send work, edit roles, approve requests or open private threads. **Leave** returns to the directory. Closing visits invalidates the old links but cannot retract material already viewed or saved.
