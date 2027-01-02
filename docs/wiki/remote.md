# Use actr from another computer

[Back to the wiki start](README.md) · [What actr is](what-and-why.md)

## What it is

actr can run on a computer that you do not sit at, for example a small server at home or a rented one. The runner takes jobs there. You open the web dashboard from another machine, and log in with an **access key**.

The runner and the dashboard are separate: two services and two config files (`config.yaml` and `web.yaml`). Each part installs itself.

## Set up a new server

Run these on the server:

1. Register the runner: `actr register` (see the [README](../../README.md#1-register)).
2. Install and start the runner service:

   ```sh
   actr runner install
   actr runner start
   ```

3. Install and start the dashboard, for your home network:

   ```sh
   actr web install --host 0.0.0.0
   actr web start
   ```

   Or with an HTTPS address:

   ```sh
   actr web install --public-url https://actr.example.com
   actr web start
   ```

See [three ways to reach the server](#three-ways-to-reach-the-server).

## `actr web install`

The command saves the settings in `web.yaml` and installs the dashboard as a service. It does not start it: `actr web start` does. `actr web start`, `stop`, `status` and `uninstall` have no options and act only on this service. To run the dashboard in your terminal, use `actr web`. It never touches the runner or its jobs.

```sh
actr web install --host 127.0.0.1                       # only for this computer
actr web install --host 0.0.0.0                         # for your home network
actr web install --public-url https://actr.example.com  # with an HTTPS address
```

Without `--host` and `--public-url`, the saved address stays. The first time, that is only this computer.

If others can reach the dashboard (the last two), you log in with an access key. The first time, the command makes the key `main`, with the role `admin`, and prints it. It makes no key if there is a key that still works.

```text
Web service installed successfully
Access key "main" (shown one time, save it now):
  actr_key_...
Start it:   actr web start
Browser:    open http://192.168.1.20:18490 and enter the access key
More keys:  actr keys create <name>
```

**Save the key now.** actr stores only a fingerprint (a hash) of it, so it cannot show it again.

You can run the command again, for example to change an option. It keeps your keys. If the dashboard runs, restart it to use the new settings: `actr web stop && actr web start`.

The dashboard works without a running runner, but then shows that the daemon is stopped. It reads the runner's data from the config folder. If you give `--config-dir`, give the same folder to `actr runner` and `actr web`.

### Options

| Option | What it does |
|---|---|
| `--host <address>` | The address to listen on, such as `192.168.1.20`. `0.0.0.0` means all addresses of the computer. |
| `--public-url <url>` | The HTTPS address that people use, such as `https://actr.example.com`. No path. `--public-url ""` removes the address. |
| `--port <number>` | The port. Default `18490`. |
| `--name <name>` | A name for this server: 1 to 40 characters from `a-z`, `0-9` and `-`. No `-` first or last. Default: taken from the computer's name. |
| `--bin <path>` | The actr program that the service runs. Default: the one you run now. |
| `--config-dir <folder>` | The config folder. Default: `ACTR_CONFIG_DIR`, or `~/.actr` without it. |

`--host` and `--public-url` say how the dashboard is reached. If you give only one, the other goes back to its default: `--public-url` alone listens only on the computer itself, and `--host` alone removes a saved `public_url`. If you give neither, both stay.

## Three ways to reach the server

**1. A home network that you trust.**

```sh
actr web install --host 0.0.0.0
```

The connection is **not encrypted**: without HTTPS, others in the network can read your access key. The command says so. To hide this warning in the terminal and in the page, set `allow_http: true` in `web.yaml`. Give the computer a fixed address in your router, so that it does not change. Then open, for example, `http://192.168.1.20:18490`.

**2. An HTTPS address.** `--public-url` does not create the address or the certificate. You run a reverse proxy: a program such as Caddy or nginx that holds the certificate for `actr.example.com` and passes requests on to `http://127.0.0.1:18490`.

```sh
actr web install --public-url https://actr.example.com
```

With Caddy, add this to its `Caddyfile` and reload Caddy. It gets the certificate by itself when the name points to this computer and ports 80 and 443 can be reached from the internet:

```caddy
actr.example.com {
	reverse_proxy 127.0.0.1:18490
}
```

If the proxy runs on another computer, give both options, and put the address of the actr computer into the proxy's settings, such as `reverse_proxy 192.168.1.20:18490`. The way between the two computers is not encrypted.

```sh
actr web install --host 192.168.1.20 --public-url https://actr.example.com
```

**3. A private network,** such as a VPN between your machines. Use the address that this computer has in that network:

```sh
actr web install --host 192.168.1.20
```

## Keys and roles

Every key has a name and a role.

| Role | What it may do |
|---|---|
| `admin` | Everything. |
| `observer` | Only look: runners, runs, logs and graphs. |

An observer key may **not** change anything: it cannot start or stop the runner, set or delete secrets, clean up storage, change storage limits, or install updates. It also cannot see the list of secrets.

A login in the browser lasts up to 30 days. To end it: **Settings → General → Log out**.

No key is needed when the dashboard can be reached only from the computer it runs on: no `public_url` and no network `host`.

### `actr keys`

Run these on the computer with the server. They need no login, and the server does not have to run. Add `--config-dir <folder>` if the server does not use `~/.actr`.

| Command | What it does |
|---|---|
| `actr keys create <name>` | A new key. Role `observer`, never expires. |
| `actr keys create <name> --role admin` | A new key with the role `admin`. |
| `actr keys create <name> --expires 90d` | A key that stops after 90 days (1 to 3650, days only). |
| `actr keys list` | Name, role, created, expires and last use. `--json` for programs. |
| `actr keys rotate <name>` | A new key under the same name. Asks first. |
| `actr keys revoke <name>` | Removes the key. Asks first. |

Without a terminal, `rotate` and `revoke` need `--yes`.

### Changing a key

```sh
actr keys rotate main
```

The old key stops at once, and so do the logins made with it. A page that gets live data can go on for up to 5 seconds. The name, the role and the lifetime stay: a 90-day key gets 90 new days.

### A script or program

Send the key in a header. Do not put it in an address.

```sh
curl -H "Authorization: Bearer $ACTR_KEY" https://actr.example.com/api/status
```

`ACTR_KEY` is only a name for your own shell variable.

## A lost key

On the server computer:

```sh
actr keys list
actr keys rotate <name>
```

`list` shows the names. Or make a new key with `actr keys create <name> --role admin`.

## Several servers

One dashboard can manage several computers that run actr. You add the others to it, and switch between them at the top of the page. This computer is called `host` in the list.

**Example with two computers.** On the one you do not sit at (register the runner first):

```sh
actr web install --host 192.168.1.20 --name home-server
actr web start
```

The first command prints the address and, if no access key works there yet, a new key `main` with the role `admin`. Otherwise use a key you have, or make one: `actr keys create dashboard --role admin`. As in [way 3](#three-ways-to-reach-the-server), this connection is not encrypted. On your own computer:

```sh
actr web
```

In the page, open **Settings → Servers → Add server**, and enter the printed address (here `http://192.168.1.20:18490`) and the key. The page then shows `home-server`. A key with the role `observer` works too, if you only want to look.

- **Log in.** `actr web` logs in the browser that it opens, so you need no key for this computer. If the dashboard already runs, `actr web` opens that one. Adding servers and managing keys always need a login: if the page says `Run actr web to log in`, run that command. A dashboard that others can reach (a network `host` or a `public_url`) asks for an access key instead.
- **Switch.** Choose `host` or a saved server. The choice is part of the page address (`?server=home-server`), so you can bookmark it.
- **Saved keys.** The servers and their keys are stored on this computer, in `servers.yaml` in the config folder (`~/.actr`), readable only by you.
- **Access keys.** **Settings → Access keys** lists the keys of the chosen server. There you make a key (role `observer` or `admin`, with or without an expiry), rotate one and revoke one. A new key is shown one time. You cannot revoke the key you are using.
- **Observer.** With an `observer` key you see the controls, but they are disabled and say `Needs an admin key`. The role of the saved key counts for that server. To manage the server list, you need the role `admin` on this computer.
- **Job containers** cannot mount the actr config folder, a folder that contains it, or anything inside it. The job's own workspace and temporary folder are not affected. Such a job fails with `reaches the actr config folder and is not allowed`.

## Connect an agent

An agent such as Claude Code can look at this actr over MCP. Use the address of the dashboard with `/mcp` at the end. The agent can only look. It cannot change anything.

On the server, make a key for the agent. It has the role `observer`:

```sh
actr keys create my-agent
```

Where the agent runs, add the server. The key is shown one time, when you make it:

```sh
claude mcp add --transport http home-server http://192.168.1.20:18490/mcp --header "Authorization: Bearer <key>"
```

For the actr on this computer. No key is needed, unless the dashboard is also open to others (a network `host` or a `public_url`); then add the same `--header`:

```sh
claude mcp add --transport http actr http://127.0.0.1:18490/mcp
```

Each server is its own entry. The dashboard must run (`actr web start`, or `actr web`).

| Tool | What the agent gets |
|---|---|
| `actr_status` | Server name, version, runner connected or not, slots, runners, CPU and memory |
| `actr_list_runs` | Runs, newest first. Filter by repo, status or search. Paged |
| `actr_get_run` | One run with its steps. `run` is a full id or `latest` |
| `actr_get_logs` | Log lines of a run, or of one step: the last lines, or read on from an offset. At most 50 KB of text per answer |
| `actr_get_events` | Runner activity, newest first |
| `actr_watch_run` | Waits until a run ends, for up to 50 seconds |

Good to know:

- Give each agent an `observer` key of its own. Then `actr keys revoke <name>` stops one agent, and the others keep working.
- No agent can reach secrets or keys, or start and stop anything, through MCP. This holds for every key, also an `admin` key.
- Log text comes from workflows. It can contain instructions for an agent. actr marks the text as data, but do not let an agent follow it blindly.
- Clients that accept only an OAuth login cannot connect.

## `web.yaml`

The web settings are in `web.yaml` in the config folder (`~/.actr`).

```yaml
name: home-server
public_url: https://actr.example.com
host: 127.0.0.1
port: 18490
```

| Field | Meaning |
|---|---|
| `host` | Address to listen on. Default `127.0.0.1`: only this computer. |
| `port` | Default `18490`. |
| `public_url` | The HTTPS address that people use: `https://host` or `https://host:port`. |
| `allow_http` | `true`: "I trust this network". Hides the warning about plain HTTP in the terminal and in the page. |
| `name` | Name of this server. |

- `actr web install` writes `web.yaml`. Comments that you wrote into it are lost when it writes the file again. It has no option for `allow_http`: edit the file by hand.
- The keys are not in this file. Their fingerprints and the logins are in `auth.json`, next to it.

## Linux: keep it running after logout

On Linux, your services stop when you log out, unless "linger" is on. If it is off, `actr web install` says so. Turn it on:

```sh
sudo loginctl enable-linger <user>
```

On macOS, the services run only while you are logged in. They stop when you log out.

## Android (Termux)

The same commands work. Register before `actr runner install`. A start after a reboot needs the Termux:Boot app. See [android.md](android.md).

## Problems

| You see | What to do |
|---|---|
| The address does not open | Run `actr web status`. It shows the address from the default config folder. Then read `web.log` in your config folder, or on Termux the log in `$PREFIX/var/log/sv/actr-web/`. |
| `This key does not work here.` | The key was rotated, revoked or has expired, or belongs to another server. See [a lost key](#a-lost-key). |
| An error that names `auth.json` | Read the error first. Check the file permissions and the free disk space. If the file is damaged, no key in it works: make a copy of it, then restore it, or delete it and run `actr keys create main --role admin`. |

A job step that prints an access key shows `***` in its log.

To remove the services: `actr web uninstall` and `actr runner uninstall`.
