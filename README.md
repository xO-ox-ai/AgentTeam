# AgentTeam

**English** · [简体中文](README.zh-CN.md) · [Download the Docker image](https://github.com/xO-ox-ai/AgentTeam/releases/latest)

Pick up a Codex conversation from your browser, even when the code lives on another computer. For bigger jobs, give a small team a goal, review its plan and follow each role at work. Run the workspace on your own server. Each connected PC uses its own Codex installation and model provider.

![A playtest brief moving between the coordinator, writer and reviewer in the pixel workspace](docs/screenshots/pixel-office.png)

### Give the team a job

- **Continue a conversation.** Choose a computer and a project, reopen a thread, send attachments and download files produced during the session.
- **Bring in the right people.** Start with a fixed team for game localization, a release, hiring or month-end close. The 24 included teams have named roles and their own task order. You can also let the coordinator choose a team.
- **Watch the work.** Review the draft, follow dependencies and open a character’s conversation in the pixel office. When the work is done, open the summary and download its deliverables.
- **Make it yours.** Browse 53 built-in roles, save your own versions and share team templates. Each account has its own devices, sessions and approvals. The interface switches between English and Simplified Chinese.

![The role library with character portraits and examples of each role’s responsibilities](docs/screenshots/role-library.png)

### Try it on one computer

**Docker Hub** provides the prebuilt Linux AMD64 image. [Browse image tags](https://hub.docker.com/r/xooooxx/agentteam/tags)

```sh
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data xooooxx/agentteam:0.1.0
```

**Docker Compose** builds the image from this repository and stores your workspace in a named volume.

```sh
git clone https://github.com/xO-ox-ai/AgentTeam.git
cd AgentTeam
docker compose up -d --build
```

Open `http://127.0.0.1:8080`, enter a username and a password of at least 12 characters, then choose **Create account**.

**Offline Docker** works with the Linux AMD64 image attached to each release. Download the archive and checksum, then run these commands in the download directory. [Docker image and checksum](https://github.com/xO-ox-ai/AgentTeam/releases/tag/v0.1.0)

```sh
sha256sum -c agentteam-0.1.0-linux-amd64.tar.sha256
docker load -i agentteam-0.1.0-linux-amd64.tar
docker run -d --name agentteam --restart unless-stopped -p 127.0.0.1:8080:8080 -v agentteam-data:/data agentteam:0.1.0
```

**From source** with Go 1.26 or later, run `go run ./cmd/agentteam`. To build a standalone executable, run `go build -trimpath -o agentteam ./cmd/agentteam`. Web assets ship inside the executable.

### Connect computers on your LAN

1. Give the server a hostname your browsers and Codex PCs can resolve. Configure an HTTPS reverse proxy on the same host. For an internal CA, install its root certificate in the trust stores used by both browsers and the Codex clients.
2. Set `AGENTTEAM_ORIGIN=https://team.example.com` in a `.env` file beside `compose.yaml`, substituting your hostname. Run `docker compose up -d --build`. With the standalone executable, run `./agentteam -listen 127.0.0.1:8080 -origin https://team.example.com -data ./data`.
3. Forward all paths to `127.0.0.1:8080`, including WebSocket upgrades and streaming responses. A Caddy site for an internal CA can look like this:

```caddyfile
team.example.com {
    tls internal
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```

4. Open the HTTPS address, sign in and add a device. Run its pairing command on the **target PC**, under the same OS account that uses Codex. Treat the command as a device credential. On Windows, save your work before restarting the selected Codex desktop. For CLI-only Linux/macOS, keep a shared `codex app-server --listen unix://` running under the same user and Codex home.
5. Wait for the device to come online, sync its history and open a thread. Remove a device in the workspace to revoke its access.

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
