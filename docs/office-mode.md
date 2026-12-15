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

- **Without a mention**, the assistant looks at existing Elite Teams, their responsibilities, steps and dependencies. It adapts the work to your request. If it cites a team, the name appears with the hiring proposal or work plan. It skips hidden teams and can make a new plan when nothing fits.
- **To address someone directly**, type `@`, select a name with the arrow keys and press Enter. When you mention only workers, the message goes straight to their sessions. `@all` and `@全体` exclude the assistant. With no scope selected they include contractors. Check the external recipients shown before sending.
- **Automatic assignments** go only to internal staff present when you sent that message. Using a template never hires anyone, brings in contractors or resends earlier messages to new hires.
- **For a direct question**, the sender yields its execution slot. A colleague replies in their own session and the sender resumes with that answer. This works with a single slot. Each user message allows up to eight questions, with no nested questions, duplicates or self-addressed requests.

![The frontend developer checks the date rule with the backend developer. The side panel shows the frontend session.](screenshots/office-chat.png)

## Manage employees and results

Select a desk or chat avatar to see a conversation in the side panel. Select the assistant’s desk for its delegation history. Use the desk menu to rename or dismiss employees, edit instructions and import or export role templates. Changes apply to future messages in this office. Rehiring starts a fresh session.

Use **Request changes** to ask the author for another version while keeping the original. Forward results to internal staff, preview supported images and videos or download them. Attachment transfers are limited to eight files and 8 MiB in total per turn.

## Choose where work runs

Suppose the release log is on a development PC and a build check needs a Windows machine in the east studio. Label the computers first, then confirm a work scope before sending the check.

1. Open **Agent team → Settings → Configure device pool**. Enable a computer and expand **Device labels**. Choose from 48 presets for functions, tools, environments, operating systems and hardware, or enter a custom label such as `East studio`. Each device can have several labels, and a label can apply to several devices.
2. Open **Hire employees** or **Work scope** above the composer. Selecting **Build** and **Windows** requires both labels. **Automatic** favors eligible online computers with a lower load relative to their capacity and breaks ties at random. It uses the same rule when no labels are selected. **Manual selection only** excludes a computer from this automatic choice in Boss Mode. Employees already hired there can still receive work.
3. Check **Will use** and choose the linked project. To target one specific machine, select it by name. Click **Set work scope**. The room keeps the selected device and project for subsequent messages until you clear the scope or reload. A folder, file or module hint applies to one message.
4. Mentioning someone outside the scope blocks sending. Reassign the message to a matching colleague or use **Hire this role here** to start a separate session. You can also describe the job without a mention and let the assistant propose hires. Existing employees keep their original sessions.

![The Build and Windows labels narrow the device list before you choose a project](screenshots/work-scope.png)

**With a scope selected**, `@all`, delegation and peer questions stay with internal staff on the chosen device and project. If nothing matches, adjust the labels or wait for the device. Queued work waits for its target to reconnect. A label mismatch blocks execution. Naming a machine in plain text alone cannot pin a session to it.

**For a large project**, keep the checkout on the computer and select the project there. Add a focus such as `src/payments` or `docs/releases` to help staff read the relevant files. This hint does not grant permissions or restrict access to a subdirectory. **Read file**, **Open file**, **Run command** and **Check environment** insert editable prompts. Review them before sending. Interactive desktop access, file access and command execution depend on the device, its permissions and any approvals.

**For small files or screenshots**, choose **Attach**, paste a screenshot or drag files into the composer. Attach up to four nonempty files per message, 8 MiB total. Add instructions before sending. The assistant sees filenames. Assigned internal workers receive the originals. **Continue with current staff** can reuse them after hiring. Upload them again if you change scope. Deleting the room removes its upload archive. Contractors and visitors have no direct access to original uploads. If an employee quotes the contents or publishes them in a result image, visitors may still see that material.

On a phone, tap **Members** to expand the roster or the office title to switch rooms. A long computer name keeps its beginning and host number, such as `work…0198`. Tap a desk or avatar to see the full name, project and labels. On desktop, you can also hover over a desk.

## Review work at the Boss desk

Open **Boss desk** at the top of Agent team. On phones, look for the pixel filing cabinet. The desk covers your own offices. Filter by office or search for employees, assignments, results and filenames.

- **Needs you** lists approvals, uncertain or failed work, hiring proposals and reviews awaiting a decision. Open the relevant conversation or original message from the card.
- **Deliveries** groups results and archived files by the original assignment. Peer answers stay in chat and do not count as separate deliveries.
- **Briefing** shows active offices, pending decisions, queued messages and deliveries in the past 24 hours.

![The Boss desk, delivery review and briefing on a phone](screenshots/boss-desk.png)

**Set acceptance criteria** with **Checks** above the composer. Put one requirement per line, up to five distinct items of 240 characters each. Try “Link to the release log” and “Verify the number of fixes.” Internal staff see the checklist. Once the results arrive, tick every item before selecting **Accept delivery**. Ordinary deliveries without a checklist are still available under **Deliveries**.

**Request changes** lets you choose an original author and puts unchecked items in an editable draft. Work resumes only when you send it. Accepting or reopening a review records your decision without starting another assignment.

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

The device picker draws on [GitHub Actions label matching](https://docs.github.com/en/actions/how-tos/manage-runners/self-hosted-runners/use-in-a-workflow) and [Kubernetes filtering and scoring](https://kubernetes.io/docs/concepts/scheduling-eviction/kube-scheduler/). The Boss desk draws on [Linear Inbox](https://linear.app/docs/inbox).
