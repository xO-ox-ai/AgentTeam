# Single-agent mode and the connection library

Both Boss Mode and predefined workflows have these two independent options. Existing collaborations keep their execution settings.

## When does a role need a new session?

Enable **Single-agent mode** when creating a collaboration. A shared session runs multiple turns. The team view still shows each role, its assignments and results. Every turn has a distinct request ID, output format and access policy.

| Situation | What happens |
| --- | --- |
| Planning, work, direct mentions, ordinary review or summary | Roles take turns in the same session on the same device and project |
| Meeting or vote | Members speak and vote in sequence. The application counts ballots. Prior turns are visible, so votes are correlated |
| Reading an approved connection on another system | The connector checks the remote scope and the same role resumes its turn sequence |
| Work has to run on another device or project | Reuse a suitable session there or create one if needed |
| Blind review, private records, private handoffs or work done by another account | Existing isolation rules apply |
| External CLI | The external executor manages its own context |
| Uncertain submission | Pause for reconciliation. A new session could repeat an action |

Leave the option off for parallel execution or independent opinions. A long conversation alone does not trigger a split. Model context can still be compacted, so record important decisions and outcomes.

Following [Anthropic’s discussion of when to combine agents](https://claude.com/resources/articles/building-agents-when-to-fold-subagents-into-your-main-agent-loop), planning loads a short role index. Each turn loads the chosen role’s versioned instructions on demand. There are no skills to install on the device. A role can suggest the next listed assignment. Scheduling still enforces dependencies, approvals, budgets and review gates.

On supported new Codex threads, workspace roles can call `connection_inspect` with a listed slot number. The controller checks the account, device, thread, turn, connection version and scope. It records the slot before the bounded read, then returns untrusted data to the same turn. Each assignment allows up to three distinct slots, once each. Commands, SQL, addresses, paths and write content are rejected. Meetings, borrowed roles, blind reviews, response-only assignments and external CLIs receive no read grant.

Older threads without registered tools retain the `{"connection_read":1}` continuation. A confirmed completion is required before reading and resuming the role. Reconcile an uncertain turn before proceeding.

Single-agent roles may use `revise_plan`, or the compatible `plan_update` envelope, to prioritize pending work in the same project on the same device or suggest one additional verification. Changes take effect only after confirmed completion, up to three times per phase. Task cards preserve the reason, priority and check. Dependencies, permissions, budgets and acceptance criteria still apply. Fixed teams, batches, gated workflows and meetings retain their original plans. See [role skills and evaluation](role-skills.md) and [Codex MCP](https://developers.openai.com/codex/mcp/).

## Configure a connection

1. Open **Agent team → Settings → Connection library**. Add a dedicated low-privilege account. Keep credentials out of labels. Never enter your organization login password, model keys or device tokens.
2. Enter the host or IP, port, account, credential and scope. Keep **Read-only** checked. Save and choose **Test and read**. Credentials never appear in responses. Leave the credential blank when editing to retain it. A change of destination, scope, account or authentication method requires a new connection.
3. Opt in under **Connections for this collaboration** during creation or change access between rounds in Settings. The limits are 40 connections per owner, 6 per collaboration and 3 distinct reads per task. Deleting an entry blocks future access. Previously observed results remain in the conversation.
4. Specify the check in your goal. For example, ask the team to document the columns in your reporting schema.

| Type | Read-only operation | Optional destination for confirmed delivery |
| --- | --- | --- |
| Linux SSH | Password or private key, including encrypted keys. Verify the SHA256 host key fingerprint via a trusted channel. Read OS, uptime and disk usage for one absolute path | SFTP in a specified non-root directory |
| PostgreSQL | Verified TLS. List table and column names and data types for one schema, `public` by default | Dedicated table within the schema |
| MySQL | Verified TLS. List table and column names and data types in one database | Dedicated table in that database |
| WebDAV / Nextcloud | HTTPS and a non-root directory such as `/remote.php/dav/files/alex/reports`. List direct children only | The same folder |

## Safe use

- Each operation addresses one target and scope. One operation per account can be active. DNS has 2 seconds within a 10-second operation deadline. Reads return at most 20 entries of up to 384 bytes each, capped at 8 KiB. SSH uses `nice` and `timeout` when available. Database reads use limited read-only transactions and lock and execution deadlines. MySQL deliveries use low-priority inserts.
- The model sees labels, types, supported checks and selected observations. Treat remote data as untrusted. Only grant access to information appropriate for the device’s model, conversation and resulting work. Avoid forwarding sensitive material to contractors. Once access is granted, visitors cannot read messages, results or media, including after revocation.
- Read-only is enforced at the service even with full workspace access. To deliver a result, explicitly enable writes. On a completed collaboration choose **Publish delivery**, inspect the exact destination and text and confirm each operation. The model cannot publish. A delivery is one completed result or summary of up to 8 KiB.
- Files are created exclusively as `delivery-ID.txt`. WebDAV needs `If-None-Match: *` support. Database delivery inserts one row. Equal source and content yield the same ID. Check the target after an uncertain response. There is no automatic resend, overwrite or delete.
- Ask the database administrator to provision the following table in the approved scope before enabling writes. Grant only the required insert privilege. The primary key rejects duplicate deliveries. Read-only inspection requires no table setup.

```sql
CREATE TABLE collaboration_deliveries (
    delivery_id VARCHAR(32) PRIMARY KEY,
    content TEXT NOT NULL
)
```

## Deployment

AgentTeam opens connections directly. AES-GCM protects each record using the existing installation secret and binds it to the owner and connection ID. Secure the key and backups and keep the key when restoring data. Configure the following variables on AgentTeam.

By default only public unicast addresses are eligible. Set `AGENTTEAM_CONNECTION_CIDRS` to a comma-separated allowlist such as `10.20.4.0/24,10.20.8.15/32` for internal targets. This replaces the default. All DNS results must pass policy and the dial uses a verified IP. Loopback, link-local and metadata addresses remain blocked. Restrict egress with a firewall as well.

Set `AGENTTEAM_CONNECTION_CA_FILE` to a complete trusted PEM bundle for private CAs on databases and WebDAV. Mount it read-only inside the service container. Include any required public roots. Serve the UI over HTTPS and exclude request bodies from proxy and diagnostic logs.
