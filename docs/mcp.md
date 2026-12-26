# Managing the lab from an agent

The panel serves an MCP endpoint at `https://<panel hostname>/mcp`. Claude, or any
other MCP client, can use it to manage databases, Secrets, namespaces and Helm
deployments as the person who signed it in.

## Before you connect

1. Your address has to be in `admin.web.writeEmails`. **An empty list admits
   nobody**, although for the panel it means everybody.
2. Your address has to be marked as verified in eetr-auth.
3. eetr-auth has to allow dynamic client registration, and your user needs the
   environment those clients are registered in.
4. `admin.api.oidc.audience` has to be set, normally to the panel's client id.
   Without it the rest of the API takes any token eetr-auth signs, including one
   issued for this endpoint to somebody who is not on the list.
5. If Cloudflare Access is in front of the panel's hostname, it needs a bypass for
   the three paths in the [admin chart's README](../charts/admin/README.md#the-routes).

## Connecting

Claude Code:

```bash
claude mcp add --transport http home-lab https://admin.example.invalid/mcp
```

Then run `/mcp` in a session and sign in. In claude.ai, add a custom connector with
the same URL and leave the client id and secret empty.

`whoami` is the quickest check. It answers with the address the panel sees.

On a [local cluster](local-cluster.md) the URL is `http://localhost:8090/mcp`.

## What it can do

| Area | Reading | Changing | Removing |
| --- | --- | --- | --- |
| PostgreSQL | databases, roles, extensions, tables, privileges, a query | create a database or role, set an owner, rotate a password, change privileges, add an extension | a database or role |
| MongoDB | databases, collections, users, a find | create a database, collection or user, set roles, rotate a password | a database, collection or user |
| Secrets | names and keys | create, edit keys | a Secret |
| Namespaces | list, status | create, enrol for Helm | a namespace, its enrolment |
| Helm | deployments, releases, history, chart versions, jobs | declare, save values, roll out, patch and roll out, roll back | uninstall, forget |

Every tool calls the same route the panel does, so every rule the panel has applies:
protected namespaces, reserved Secrets, exact chart versions. Some things are
specific to agents:

- **Passwords stay on the server.** Creating a login, or rotating its password,
  generates the password and writes it to a Secret. The agent is told the Secret's
  name and keys. The Secret tools can generate values the same way.
- **Removing something needs its exact name twice.**
- **The panel cannot be changed with Helm from here.** Its values hold the list of
  who may use this endpoint. Upgrade it in the panel or from a pipeline.
- A rollout returns a job. It worked if the job succeeded **and** the release is
  `deployed` at the version that was asked for.

If a login was created but its Secret could not be written, nobody has the password.
The error says so. Fix the cause and rotate the password into the same Secret.

Do not rotate one login twice at the same moment: the Secret can end up with the
password that lost. Rotating once more repairs it.

## What you are trusting it with

- **Access here is close to cluster-admin.** Whoever can install any chart can run
  anything. The list of addresses is the boundary. Repeating a name, and refusing
  the panel's own namespace, only prevent accidents.
- **`postgres_query` is not a sandbox.** It runs in a read-only transaction, but as
  the panel's own superuser, and PostgreSQL lets that role run programs from one.
  It is marked as destructive so that a client asks before running it.
- **What the agent reads is in its conversation**: rows, logs and Helm values, with
  any credential somebody wrote into them. Text in there can also try to instruct
  the agent, so keep your client asking before it changes anything.

Each call is logged by the API with the tool, its target, the person, the client and
the outcome, and never its arguments:

```bash
kubectl --namespace admin logs --selector app.kubernetes.io/name=admin-api --tail 200 | grep 'an MCP tool'
```

Helm's history shows the person's address followed by `via mcp`.

## When it does not work

| Answer | Meaning |
| --- | --- |
| 401 | The token is missing, expired, or for something else. Sign in again. |
| 403, asking for scopes | The client did not ask for `openid` and `email`. Sign in again. |
| 403 otherwise | The address is not in `admin.web.writeEmails`, or is not verified. |
| 503 | eetr-auth could not be reached to find out whose token it is. |
| Sign-in works and every call is a 401 | `admin.api.mcp.resourceUrl` differs from the URL the client uses. |

To take somebody's access away, remove their address and roll the panel out.
