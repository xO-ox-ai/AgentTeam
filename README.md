# AgentTeam

**English** · [简体中文](README.zh-CN.md) · [Download the Docker image](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

**Run a team of roles in one Codex thread.** AgentTeam is a self-hosted workspace for the computers you already use. Assign work in Boss Mode or review a predefined workflow from your browser. Each PC runs its own tools and uses its configured model provider.

### New in 0.2.20 · Find your app details before authorizing WorkBuddy

Choose **Existing app**, **New app** or **Ask admin**. The guide shows the required permissions and callback URL before you open the app list in a new tab. Choose **Next** when ready, approve access on WorkBuddy and check your PC. Users of a configured site can skip the app credentials. [Setup guide](docs/workbuddy.md#english)

### New in 0.2.19 · Guided WorkBuddy setup

Choose **＋ → Connect WorkBuddy**. If your site is ready, sign in, approve access and check the PC. For personal setup, the guide opens the [Buddy app list](https://open.workbuddy.cn/buddy-app/all), highlights the right tile if you land on the home page and lets you copy the callback URL. You can also copy setup instructions for your administrator. [Step-by-step guide](docs/workbuddy.md#english)

### New in 0.2.18 · Connect WorkBuddy from the browser

Open **＋ → Connect WorkBuddy**. Sign in on the official consent page, then check your PC assistant, see the latest 20 messages and send text tasks. Site administrators can configure one app, or users can follow the on-screen steps to use their own. Credentials are encrypted per account. If delivery is uncertain, AgentTeam stops to avoid duplicate tasks. [Setup and access guide](docs/workbuddy.md#english)

Windows shared launchers now recognize an idle Microsoft Store update and try to reconnect once after verifying the new package. Existing PCs need one repair to update the launcher. In Boss Mode, the desk is below the roster.

### New in 0.2.17 · Check the evidence before the next step

In a release rehearsal, the agent checked a simulated folder, spotted a mismatched Windows checksum and moved verification ahead of writing the announcement. It made **two native tool calls in one turn**. The next role could see the finding and the reason for the change.

- **Share context when it helps.** Select **Single-agent mode** in either workflow. Roles take turns on the same device and project. Choose blind review for independent judgments.
- **Load specialist instructions on demand.** The planner starts with a coordinator and nine common roles. It can find 45 more with `find_role`. Each role focuses on easy-to-miss steps, decision criteria and acceptance checks.
- **Keep access narrow.** In supported new Codex threads, `connection_inspect` runs a preset check on a connection you authorized. Read-only is the default. The tool accepts a slot number and no shell commands, SQL or credentials.
- **Revise the plan within its limits.** With new evidence, `revise_plan` can propose a different order for pending work or an extra check. The task records the reason. Dependencies, permissions and approval gates still apply.

In four paired role-selection tests, prompt length fell from 16,650 to 3,212 characters **(−80.7%)**. Total reported input tokens for those tests fell **about 12%**. Both versions passed all 20 checks each. This small sample cannot establish an accuracy gain. [Results and reproduction](docs/role-evaluation.md#english) · [Try single-agent mode](docs/collaboration-connections.md)

### New in 0.2.16 · One conversation, several roles

Select **Single-agent mode** in a new collaboration. In predefined workflows and Boss Mode, an analyst, writer and reviewer can take turns in one session. You still see each role's messages and deliverables. Meeting participants share earlier statements, so use separate sessions or blind review for independent opinions.

Add SSH, PostgreSQL, MySQL or WebDAV under **Settings → Connection library**. Read-only is on by default. Grant access per collaboration so a role can check a schema, directory listing or disk usage and continue its work.

[Setup and security guide](docs/collaboration-connections.md) · [Writing and testing role instructions](docs/role-skills.md#english)

### New in 0.2.15 · Interactive charts and skill suggestions

Choose **Interactive preview** on an HTML result in chat or collaboration to use its sliders and linked plots. Type `$` to find enabled skills on the selected Codex executor. [Usage and limits](docs/interactive-results.md)

### New in 0.2.14 · Desk and records shortcuts

Find **Boss desk** and **Records** below the member list. New decisions and deliveries fill the desk with papers. Open it to clear the alert. Use **Meet now** above the composer and type `@` to choose a member or everyone. On phones, expand **Members** to see both shortcuts.

### New in 0.2.13 · Meetings, records and the project board

Use **Meet now** to compare recommendations and vote. Save the minutes to **Records** on a connected Codex device. In **Boss desk → Project board**, invite volunteers, confirm an assignment, review the delivery or hand it to another employee. **Analytics** shows review outcomes, reported tokens and device busy time. Pinned records contribute excerpts to the model context on the matching device and project. Visitors cannot see private handoffs or conversations using those records. [See the illustrated walkthrough](docs/office-mode.md#from-a-meeting-to-delivery).

![Vote tally and meeting minutes, a task awaiting review, and analytics](docs/screenshots/boss-operations.png)

### Boss desk and work scopes

Open **Agent team → New collaboration → Boss Mode** to give assignments in a group chat. Use the **Boss desk** at the top to review approvals, hiring proposals and deliveries across your offices. On a phone, tap the small desk at the top or expand **Members**. Saved team templates now appear under **Elite Teams**. Your existing templates, role versions and history carry over.

![The Boss desk, acceptance checklist and briefing on a phone](docs/screenshots/boss-desk.png)

**Try a weekly report.** In **Settings → Configure device pool**, label your computers with **Build**, **Windows** or a custom studio name. Open **Work scope** above the composer to confirm the computer and project. Keep large projects on the machine. Use **Attach** for logs or screenshots, up to four files and 8 MiB per message.

> Draft this week’s report from our project notes. Verify the number of releases and fixes against the release log.

1. **Delegate the plan.** Without a mention, the Executive Assistant consults your Elite Teams. It can propose missing roles for your approval. Hire another employee in the same role on a different machine to start a separate session.
2. **Confirm where work runs.** A selected scope keeps `@all`, delegation and peer questions on the specified device and project. An incompatible mention prompts you to reassign or hire. A computer name in plain text alone cannot pin the work.
3. **Review the delivery.** Add requirements under **Checks** before sending. Open **Needs you** to accept the work or send unchecked items back to the author. Search **Deliveries** for results and use **Briefing** to see active and queued work.

![The Executive Assistant requests a Writer and a Fact checker in the selected scope](docs/screenshots/hiring.png)

Choose **Predefined workflow mode** when you want to review a plan, set dependencies or add human checkpoints. Both modes support **Contract exchange** and read-only visits. New rooms list their name, headcount and activity by default. Visits are off by default. With no scope selected, `@all` includes contractors, so check the recipients. Set a countdown for up to three days, turn it off or use **Stop all** to interrupt work and cancel queued messages.

[单 Agent 模式与连接库](docs/collaboration-connections.zh-CN.md) · [角色精简与真实模型评测](docs/role-evaluation.md) · [Single-agent mode and the connection library](docs/collaboration-connections.md)

[Illustrated Boss Mode and contract guide](docs/office-mode.md) · [Download the offline image and checksum](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.20)

### Build a team you can use again

![A playtest brief moving between the coordinator, writer and reviewer in the pixel workspace](docs/screenshots/pixel-office.png)

Suppose every release needs a writer, a QA reviewer and someone to approve the player announcement. Choose the roles, edit their instructions and connect the steps so review starts after the draft. Save that lineup and workflow as an Elite Team. Next release, pick it again and give it a new goal. You can allow the coordinator to add a specialist when the plan needs one.

Roles and teams have portable JSON formats. Give your reviewer a new prompt version, change the team’s workflow in the editor or import an updated definition. Each run keeps its assigned profiles and workflow snapshot. You can evolve the next team while retaining a record of how earlier work was assigned.

**Share a role that worked.** In the role directory, choose a role version and export its JSON. Try importing it back, then add the file under `community/roles/` in your fork and open a pull request. Describe a task where the role helped and what output to expect. You can start with the [release-notes reviewer](community/roles/release-notes-reviewer.json).

Use **Elite Teams** to preview, create or edit a team template. In **Predefined workflow mode**, choose a team under the work goal. In **Boss Mode**, the assistant uses templates for guidance and delegates only to internal staff present for that message.

### Find roles and review workflows

Open **Agent team → Settings**. Search roles by name or responsibility, or find a team by member or workflow step. Favorite a template to keep it near the top. Hide infrequently used entries and restore them under **Hidden**. In Boss Mode, favorites appear earlier in the assistant’s reference list. Hidden teams and hidden hiring candidates are omitted. These account preferences do not dismiss current workers or change saved runs.

| Choose this team | What happens |
| --- | --- |
| Bug fix and regression | Reproduce, patch and retest. Failed checks trigger up to two repairs before the team reports the remaining issues. |
| Web feature delivery | Design and API work proceed in parallel. The frontend uses both outputs and QA checks mobile and desktop flows. |
| Research and fact-checking | A fact checker checks sources and disputed claims before the writer revises the brief. |
| Data cleanup and reconciliation | A data engineer works on a copy. Test and analysis roles check repeatability and totals independently. |

The phone layout shows a numbered workflow with dependencies, acceptance checks and approvals. New built-in release, incident recovery, offboarding and procurement runs pause for a human decision before selected actions. Existing workflows retain their saved steps.

![A compact mobile workflow with dependencies and a bounded repair loop](docs/screenshots/mobile-workflow.png)

### Import or share a community template

Open the role directory or Elite Teams and select **Browse community templates**. Preview the instructions or workflow from GitHub, import it, then save your local copy. The preview and your saved copy show the contributor’s GitHub username, such as `@octocat`. Browsing needs no GitHub account. The browser needs access to api.github.com, or you can import a downloaded JSON file offline.

Try [meeting handoff](community/teams/meeting-handoff.json) to check owners and deadlines before drafting follow-ups. The [proposal review](community/teams/proposal-review.json) runs two independent reviews and reconciles their findings into a decision memo. Search community filenames, inspect the member prompts and expand the original JSON before importing. Sharing omits device-specific model selections. Review names, prompts and step descriptions for private information before posting.

![Importing a role from the public community directory](docs/screenshots/community-import.png)

Open a role version you authored, or select a team you created, then choose **Share on GitHub**. Review the public JSON and submit the prefilled GitHub issue. For longer templates the panel provides the JSON to paste. GitHub publishes supported submissions into the shared [template directory](community). First-time contributors can follow the sign-up link in the panel. For templates over GitHub’s issue size limit, use a pull request.

### Give the team a job

- **Continue a conversation.** Choose a computer and a project, reopen a thread, send attachments and download files produced during the session.
- **Bring in the right people.** Start with an Elite Team for game localization, a release, hiring or month-end close. The 28 included teams have named roles and their own task order. You can also let the coordinator choose a team.
- **Watch the work.** Review the draft, follow dependencies and open a character’s conversation in the pixel office. When the work is done, open the summary and download its deliverables.
- **Make it yours.** Browse 55 built-in roles, save your own versions and share team templates. Each account has its own devices, sessions and approvals. The interface switches between English and Simplified Chinese.

![The role library with character portraits and examples of each role’s responsibilities](docs/screenshots/role-library.png)

### Try it on one computer

For a fresh install on Linux AMD64, check the [Docker Hub tags](https://hub.docker.com/r/xooooxx/agentteam/tags) for `0.2.20`. If the tag is unavailable, use the offline image below. For an upgrade, back up your data and reuse the existing volume and settings.

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.2.20
```

**Docker Compose** builds the image from this repository and stores your workspace in a named volume.

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

Open `http://127.0.0.1:8080`, enter a username and a password of at least 12 characters, then choose **Create account**.

**Offline Docker** works with the Linux AMD64 image attached to each release. Download the archive and checksum, then run these commands in the download directory. [Docker image and checksum](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.20)

```sh
sha256sum -c agentteam-0.2.20-linux-amd64.tar.sha256
docker load -i agentteam-0.2.20-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.2.20
```

**From source** with Go 1.26 or later, run `go run ./cmd/agentteam`. To build a standalone executable, run `go build -trimpath -o agentteam ./cmd/agentteam`. Web assets ship inside the executable.

### Store data on your server

The image includes SQLite and Redis. Mount `/data` on persistent storage. SQLite stores accounts, device bindings, session records, role versions and saved workflows in `state.sqlite3`. Redis caches conversation views and writes periodic snapshots to `redis/dump.rdb`. Archived files, usage statistics, the instance secret and the database identity file also live under `/data`. Keep one running application instance per data directory and database.

**To use PostgreSQL**, create a dedicated empty database and a login that can create tables and read and write rows in its schema. Set up network access from the application container. With the provided Compose file:

1. Create `config/config.json` containing `{"database":{"type":"postgres"}}`. Compose mounts this directory at `/config`.
2. Put the following in your deployment’s private `.env`, replacing the example host, database and credentials. URL-encode special characters in the credentials. The container must trust your database server’s certificate authority.

```dotenv
AGENTTEAM_CONFIG=/config/config.json
AGENTTEAM_DATABASE_DSN=postgres://agentteam:YOUR_PASSWORD@db.example.com:5432/agentteam?sslmode=verify-full
```

3. Stop the old service, back up the complete data volume, then run `docker compose up -d --build`. For a prebuilt image, use the same environment variables and mount `./config:/config:ro` and the original volume at `/data`. For a native installation, pass `-config /path/to/config.json` and set the same DSN environment variable. You can also put a `dsn` string inside the `database` object in a private config file.

On first upgrade, the service imports the previous `state.json` into SQL. Switching from SQLite to a new PostgreSQL database imports the local SQLite records from the mounted volume. An unavailable or mismatched database stops startup. Back up PostgreSQL together with `/data`, including `secret` and `storage.id`. To roll back to a previous backend or release, restore its matching pre-upgrade backup. After verifying the upgrade, move the legacy JSON backup into protected backup storage.

### Choose a terminal assistant or local model

On Windows, use the desktop installation or a compatible native `codex.exe`. A CLI-only installation starts a loopback app-server and leaves desktop shortcuts alone. Login recovery, shortcut launches and background probes use hidden windows. The PowerShell window where you paste the command stays visible. If Windows Script Host is disabled, check your organization’s policy before using automatic login recovery.

After upgrading, save your work and run a fresh repair command on each PC that needs the updated local scripts. Repair may restart the selected desktop installation. For an uncertain CLI send, check the original request before starting another one. CLI messages are limited to 8,000 UTF-8 bytes.

Open **Add device** and choose **Codex**, **Claude Code**, **Gemini CLI**, **Muse Code**, **Qwen3**, **DeepSeek-R1** or **GLM-4**. All seven use the official Codex executor on the target computer for the connection. For Claude, Gemini or Muse, install the corresponding CLI and sign in on that computer. You can set a project directory under advanced settings. If you leave it blank, the executor reports its startup directory when the device connects. Copy the Windows PowerShell or Linux/macOS command from the binding page and run it there.

![The seven choices in Add device, with Qwen3 selected](docs/screenshots/bind-assistant-en.png)

For a local model, install and start Ollama on the target computer. Run the command for the model you chose.

| Model | Run on the target computer |
| --- | --- |
| Qwen3 | `ollama pull qwen3:8b` |
| DeepSeek-R1 | `ollama pull deepseek-r1:8b` |
| GLM-4 | `ollama pull glm4:9b` |

The binding command checks that the selected model is available. Once the terminal is online, you can send it a text request or assign it a text task in a team.

Binding and repair commands report the selected assistant and its check result in admin statistics, including a missing CLI, a failed version check, an unreachable Ollama service or a failed model check. Copy a fresh command after upgrading. If the device cannot reach the server, copy the error text from its terminal.

### Connect computers on your LAN

Official Codex requires HTTPS for a direct connection to another computer. HTTP on loopback also works.

| Your deployment | Docker settings |
| --- | --- |
| You have an HTTPS domain with a certificate your devices trust | Leave `AGENTTEAM_BUILTIN_HTTPS=false` (default). Set `AGENTTEAM_ENDPOINT=https://team.example.com` and forward all paths, WebSocket upgrades and streaming to port 8080 with your existing reverse proxy. |
| You have a LAN IP and want direct HTTPS binding | Set `AGENTTEAM_BUILTIN_HTTPS=true` and `AGENTTEAM_HTTPS_HOST=192.168.1.10`. Replace the example IP with your Docker server’s LAN IP and publish port 8443. |

1. **Start the container.** Put your settings in the Compose project's `.env` and run `docker compose up -d --build`. For Docker Run, the LAN IP equivalent is:

```sh
docker run -d --name agentteam --restart unless-stopped -p 8443:8443 -e AGENTTEAM_BUILTIN_HTTPS=true -e AGENTTEAM_HTTPS_HOST=192.168.1.10 -v agentteam-data:/data xooooxx/agentteam:0.2.20
```

2. **Open the workspace.** With an existing trusted domain, open it directly. With built-in HTTPS, run the following on the Docker host and paste its output into PowerShell on the computer that opens the web UI. Use `macos` or `linux` for those systems. This trusts the deployment’s CA on the browser computer. Then open `https://192.168.1.10:8443`. With Compose use `docker compose exec -T agentteam agentteam-entrypoint browser-trust windows`. If a managed browser has a separate trust store, import the public root exported with `docker cp agentteam:/data/caddy/pki/authorities/local/root.crt ./agentteam-root.crt`.

```sh
docker exec agentteam agentteam-entrypoint browser-trust windows
```

3. **Bind a device.** In the workspace choose **Add device**, copy the command for its operating system and run it on the Codex computer. With built-in HTTPS the command includes the public root and configures the executor automatically. **Repair connection** also refreshes this certificate. When the device shows **Online**, it is ready. Keep the same data volume across upgrades.

**One computer at home.** If AgentTeam, your browser and Codex all run on the same computer, start the container as shown above and open `http://127.0.0.1:8080`. No domain, certificate or reverse proxy is needed. Add a device in the web UI and run its pairing command as the OS user who runs Codex. The Codex CLI is supported. On CLI-only Linux/macOS, keep `codex app-server --listen unix://` running under the same user and Codex home.

**Open the web UI over home Wi-Fi.** The browser accepts HTTP and HTTPS. To publish the web UI on a trusted LAN, put the following in `.env` beside `compose.yaml`, replace the example IP with the server’s IP and run `docker compose up -d --build`. Open `http://192.168.1.10:8080` on your phone or computer. HTTP sends your password and session cookie without transport encryption. Use HTTPS on shared or untrusted networks.

```dotenv
AGENTTEAM_BIND_IP=0.0.0.0
AGENTTEAM_ENDPOINT=http://192.168.1.10:8080
AGENTTEAM_EXECUTOR_ORIGIN=http://127.0.0.1:8080
```

#### Only HTTP is available

Choose the row for the computer **running Codex**. A phone that opens the dashboard can be on a different network.

| Where Codex runs | What to do |
| --- | --- |
| On the Docker host | Open `http://127.0.0.1:8080` on that computer. Use **Add device** and run its command there. Set the executor origin to this loopback URL if the dashboard uses a LAN IP. |
| On another computer with only an HTTP LAN address | Use the local connection helper below. It uses the same published port as the dashboard and verifies your deployment’s certificate itself. |
| On another computer with SSH access to the Docker host | Set `AGENTTEAM_EXECUTOR_ORIGIN=http://127.0.0.1:8080`. On the Codex computer run `ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:8080:127.0.0.1:8080 user@192.168.1.10`. Replace the SSH login and host, verify the host key and leave SSH running. Run the binding command on that computer. |
| On several computers where you want direct commands | Turn on `AGENTTEAM_BUILTIN_HTTPS` and follow the certificate steps above. |
| Behind an existing HTTPS reverse proxy | Set the executor origin to the HTTPS address that the Codex computer can reach and trust. The proxy can forward HTTP to Docker. Forward WebSocket upgrades as well. |

**Using the local helper.** Use AgentTeam 0.2.4 or later. Publish the HTTP port to the LAN, for example with `AGENTTEAM_BIND_IP=0.0.0.0` in Compose. On the Docker host, export the helper for the target computer and the deployment’s public certificate. The Windows x64 example uses a container named `agentteam`. With Compose, use `docker compose cp agentteam:/… .` for each file.

```sh
docker cp agentteam:/opt/connect/connect-windows-amd64.exe .
docker cp agentteam:/data/connect-root.pem .
```

Transfer both files together using a trusted channel, such as a USB drive. Run the helper **on the computer with Codex**, enter the Docker address (for example `http://192.168.1.10:8080`), then open the local address printed by the helper. Sign in, choose **Add device** and run the generated command there. Keep the helper open while using Codex. To repair a binding, open **Repair connection** in the same local page. After a restart, use the same local port. If it is occupied, choose a free port with `-port` and regenerate the binding command through that address.

The binding page lists the filenames for Windows, macOS and Linux on x64 or ARM64. On macOS and Linux, give the exported file execute permission (for example `chmod +x connect-darwin-arm64`), then run it with `./connect-darwin-arm64`. The helper checks the server certificate on each connection and carries the browser and executor traffic inside TLS. The certificate stays beside the helper. Back up the deployment’s data volume to preserve its identity.

Registration is open to people who can reach your deployment. Use a private LAN or restrict access at the reverse proxy as appropriate. For a backup, stop the service and copy the entire data volume, including its keys. Keep a single service instance per volume.

### Explore more agent projects

If the pixel office has you thinking about how to put agents to work together, these projects explore three different parts of that idea.

- Give agents roles and organize them into crews with [CrewAI](https://github.com/crewAIInc/crewAI).
- Build a workflow that can pause for human input and resume from saved state with [LangGraph](https://github.com/langchain-ai/langgraph).
- Explore a coding agent that works on software tasks with [OpenHands](https://github.com/OpenHands/OpenHands).

Prefer to hand a task to a bot in plain language? Ask about files or operate a PC remotely with Tencent’s [Marvis](https://marvis.qq.com/). Delegate a task by message with [Grok Bot](https://x.ai/news/introducing-grok-bot). Work alongside a personal agent on a cloud computer with Meta’s [Muse](https://muse.ai/). Follow a coding agent’s work in a Slack thread with [Orca Bot](https://orca.dev/changelog).

### Help shape AgentTeam

Report a problem or suggest a team preset in [Issues](https://github.com/xO-ox-ai/AgentTeam/issues). To contribute a change, fork the repository, make the change on a branch and open a pull request. Run `go test ./...` and `go vet ./...` before submitting. The optional `TestOfficialExecutorEndToEnd` test uses an isolated Codex home and local model fixture. Set `AGENTTEAM_CODEX_EXE` to your compatible official Codex executable to run it.

[MIT License](LICENSE) · [Docker Hub](https://hub.docker.com/r/xooooxx/agentteam)
