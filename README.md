# AgentTeam

**English** · [简体中文](README.zh-CN.md) · [Download the Docker image](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

Pick up a Codex conversation from your browser, even when the code lives on another computer. For bigger jobs, give a small team a goal, review its plan and follow each role at work. Run the workspace on your own server. Each connected PC uses its own Codex installation and model provider.

![A playtest brief moving between the coordinator, writer and reviewer in the pixel workspace](docs/screenshots/pixel-office.png)

### Build a team you can use again

Suppose every release needs a writer, a QA reviewer and someone to approve the player announcement. Choose the roles, edit their instructions and connect the steps so review starts after the draft. Save that lineup and workflow as a fixed team. Next release, pick it again and give it a new goal. You can allow the coordinator to add a specialist when the plan needs one.

Roles and teams have portable JSON formats. Give your reviewer a new prompt version, change the team’s workflow in the editor or import an updated definition. Each run keeps its assigned profiles and workflow snapshot. You can evolve the next team while retaining a record of how earlier work was assigned.

**Share a role that worked.** In the role directory, choose a role version and export its JSON. Try importing it back, then add the file under `community/roles/` in your fork and open a pull request. Describe a task where the role helped and what output to expect. You can start with the [release-notes reviewer](community/roles/release-notes-reviewer.json).

### Import or share a community template

Open the role directory or fixed teams and select **Browse community templates**. Preview the instructions or workflow from GitHub, import it, then save your local copy. The preview and your saved copy show the contributor’s GitHub username, such as `@octocat`. Browsing needs no GitHub account. The browser needs access to api.github.com, or you can import a downloaded JSON file offline.

![Importing a role from the public community directory](docs/screenshots/community-import.png)

Open a role version you authored, or select a team you created, then choose **Share on GitHub**. Review the public JSON and submit the prefilled GitHub issue. For longer templates the panel provides the JSON to paste. GitHub publishes supported submissions into the shared [template directory](community). First-time contributors can follow the sign-up link in the panel. For templates over GitHub’s issue size limit, use a pull request.

### Give the team a job

- **Continue a conversation.** Choose a computer and a project, reopen a thread, send attachments and download files produced during the session.
- **Bring in the right people.** Start with a fixed team for game localization, a release, hiring or month-end close. The 24 included teams have named roles and their own task order. You can also let the coordinator choose a team.
- **Watch the work.** Review the draft, follow dependencies and open a character’s conversation in the pixel office. When the work is done, open the summary and download its deliverables.
- **Make it yours.** Browse 53 built-in roles, save your own versions and share team templates. Each account has its own devices, sessions and approvals. The interface switches between English and Simplified Chinese.

![The role library with character portraits and examples of each role’s responsibilities](docs/screenshots/role-library.png)

### Try it on one computer

**Docker Hub** provides the prebuilt Linux AMD64 image. [Browse image tags](https://hub.docker.com/r/xooooxx/agentteam/tags)

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.2.2
```

**Docker Compose** builds the image from this repository and stores your workspace in a named volume.

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

Open `http://127.0.0.1:8080`, enter a username and a password of at least 12 characters, then choose **Create account**.

**Offline Docker** works with the Linux AMD64 image attached to each release. Download the archive and checksum, then run these commands in the download directory. [Docker image and checksum](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.2.2)

```sh
sha256sum -c agentteam-0.2.2-linux-amd64.tar.sha256
docker load -i agentteam-0.2.2-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.2.2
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

### Connect computers on your LAN

Choose a Docker entry point with **`AGENTTEAM_ENDPOINT`**. Pass it with `docker run -e`, or put it in the Compose project's `.env` and run `docker compose up -d --build`.

| Value | Address and setup |
| --- | --- |
| `https://team.example.com` | Your existing reverse proxy serves the trusted certificate. Forward all paths, WebSocket upgrades and streaming to port 8080. Devices can pair directly. |
| `192.168.1.10` | Docker serves `https://192.168.1.10:8443` and renews the certificate using this deployment’s private CA. Each device needs the public root certificate once. |
| `http://192.168.1.10:8080` | Serve the web UI over HTTP on a trusted LAN. Publish port 8080 on the LAN interface. Remote Codex requires HTTPS or the SSH tunnel below. |

**LAN IP with built-in HTTPS.** Replace the example IP with the Docker host’s IP. Keep the data volume on upgrade to retain the CA. With Docker Run:

```sh
docker run -d --name agentteam --restart unless-stopped -p 8443:8443 -e AGENTTEAM_ENDPOINT=192.168.1.10 -v agentteam-data:/data xooooxx/agentteam:0.2.2
docker cp agentteam:/data/caddy/pki/authorities/local/root.crt ./agentteam-root.crt
docker exec agentteam agentteam-entrypoint ca-fingerprint
```

With Compose, set only `AGENTTEAM_ENDPOINT=192.168.1.10`. Use `docker compose cp agentteam:/data/caddy/pki/authorities/local/root.crt ./agentteam-root.crt` and `docker compose exec agentteam agentteam-entrypoint ca-fingerprint` after startup. Transfer the public `agentteam-root.crt` to the device through a trusted channel and compare its SHA-256 file hash against the value from the server. Keep the CA private keys on the server.

**Pair a Codex device.** Keep the verified certificate at a permanent path. On Windows, run the first line to compare the hash, then run the other two lines in the same PowerShell session where you will run the pairing command. Importing the root trusts this CA for the current Windows user, including Edge and the PowerShell bootstrap.

```powershell
Get-FileHash ./agentteam-root.crt -Algorithm SHA256
Import-Certificate -FilePath ./agentteam-root.crt -CertStoreLocation Cert:\CurrentUser\Root
$env:AGENTTEAM_CA_FILE = (Resolve-Path ./agentteam-root.crt).Path
```

On Linux check with `sha256sum ./agentteam-root.crt`, or on macOS with `shasum -a 256 ./agentteam-root.crt`. For CLI pairing, run `export AGENTTEAM_CA_FILE="/absolute/path/to/agentteam-root.crt"` before the pairing command. The worker passes this path to the official executor as `SSL_CERT_FILE`. Windows reconnects reuse the saved path. Browsers also need the verified root in their browser or system trust store. Open the HTTPS address, add a device and run its pairing command under the OS account that uses Codex.

**One computer at home.** If AgentTeam, your browser and Codex all run on the same computer, start the container as shown above and open `http://127.0.0.1:8080`. No domain, certificate or reverse proxy is needed. Add a device in the web UI and run its pairing command as the OS user who runs Codex. The Codex CLI is supported. On CLI-only Linux/macOS, keep `codex app-server --listen unix://` running under the same user and Codex home.

**Open the web UI over home Wi-Fi.** The browser accepts HTTP and HTTPS. To publish the web UI on a trusted LAN, put the following in `.env` beside `compose.yaml`, replace the example IP with the server’s IP and run `docker compose up -d --build`. Open `http://192.168.1.10:8080` on your phone or computer. HTTP sends your password and session cookie without transport encryption. Use HTTPS on shared or untrusted networks.

```dotenv
AGENTTEAM_BIND_IP=0.0.0.0
AGENTTEAM_ENDPOINT=http://192.168.1.10:8080
AGENTTEAM_EXECUTOR_ORIGIN=http://127.0.0.1:8080
```

**Connect Codex.** The first address is for browsers. The executor address is used by the pairing command and relay. With Codex on the server, the loopback address above works directly. On another PC the official Codex executor requires HTTPS for a non-loopback address. If you already use SSH, run the following on that PC, keep it open, then run the pairing command there. The browser can continue using the LAN IP.

```sh
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 user@192.168.1.10
```

If a trusted HTTPS proxy is available, set `AGENTTEAM_EXECUTOR_ORIGIN` to its HTTPS URL and pair directly. The standalone binary also accepts `-executor-origin`. When omitted, the executor uses the browser origin.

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
