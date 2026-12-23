# User Terminals and Saved Files

Two ways for a person to work with the sandbox of a flow beside the agents. The flow's agents are told about neither.

## User terminals

The **Shell** tab of a flow opens terminals of your own in `/work` of the sandbox. It needs the privilege `terminals.shell`, and only the owner of the flow and administrators of flows can use the terminals of a flow.

A terminal belongs to the server, not to the browser tab: it goes on through a reload or a lost connection and replays the last 1 MiB of its output on return. A flow has at most 8. A terminal ends when you close it, when its shell exits, when the flow is finished or its sandbox goes, and when the server restarts. An open connection is checked again every 20 seconds and closes once its user has signed out, is blocked or has lost the privilege; the terminal itself goes on, for the user to return to. Closing sends a hang-up to the programs it started and then kills those that do not ignore it, so a program started with `nohup` goes on. The server log records who opened and closed a terminal in which flow, never what was typed or shown.

A terminal is reached at `GET /api/v1/flows/{flowID}/terminals/{terminalID}/ws`. Output and input travel as binary frames. The server sends the text frames `replay` (how many bytes of earlier output follow), `lost`, `notice` and `exit`; the client sends `resize` (`cols`, `rows`) and `ack` (`bytes` it has processed). The server stops sending while 512 KiB are unconfirmed.

A request authenticated by the session cookie must come from the server's own host or from an origin that `CORS_ORIGINS` names; `*` does not admit it. A reverse proxy that changes the `Host` header therefore needs its public origin in `CORS_ORIGINS`.

## Saved files

New and changed files under `/work` are copied to the storage of the flow after each subtask, when a flow or an assistant starts to wait for input, before the sandbox is removed, and when you press **Save files now**. The Files tab shows them under **Saved from the sandbox**, and the report archive includes them. A sandbox that is created again for the flow gets them back; a file that is as new or newer in the sandbox is kept.

Not saved: uploads, resources, `.skills` and `browser`, which DefendIT puts there itself; directories of dependencies, version control and caches such as `node_modules` and `.git`; sockets, devices and links that leave `/work`; other filesystems mounted below `/work`; and names that are not valid UTF-8 or contain control characters or a backslash. The limits are the `ARTIFACTS_*` settings in [Configuration](config.md). The Files tab lists what was left out and why.

A file you delete from the saved files stays deleted until it changes in the sandbox or you press **Save files now**.
