# Something is wrong

```text
  The setup stopped          The setup finished, but
  with a message             the VPN does not connect
         │                              │
         ▼                              ▼
  Find it in the table       1. Is “Almost there” shown?  ──▶ open ports 80 and 443
  and try again.             2. Is the app on the list?   ──▶ clients.md
  Repeating is safe.         3. Is the clock correct?     ──▶ set it to automatic
```

<img src="images/screens/problem-phone.png" alt="The app explains a problem" width="220" align="right">

| Message | What to do |
|---|---|
| Cannot reach … | Check the address. A new server needs a minute to start. |
| The server did not let us in | Check user name and password. Some providers use `ubuntu` or `debian` instead of `root` (**More options**). |
| … needs a password for administrator rights | Enter the password of that user, or log in as `root`. |
| … does not exist yet / points to … | Fix the [DNS record](install.md#your-own-domain) and wait a few minutes. |
| Port 443 is already used by … | Another website runs there. Use a fresh server, or [proxy mode](advanced.md#behind-an-existing-web-server). |
| No certificate for … yet | Open ports **80** and **443** in the firewall of the hosting provider. The certificate then arrives by itself. |
| Your server works, but it cannot be reached | The same: open ports **80** and **443**. |
| This server is already set up for … | Turn on **Replace the existing setup**. Old links stop working. |
| This is not the same server as last time | Only expected after a reinstallation. Remove its line from the [known hosts file](#known-hosts-file). |

<br clear="right">

## Known hosts file

| System | File |
|---|---|
| Windows | `%AppData%\tunnelvision\known_hosts` |
| macOS | `~/Library/Application Support/tunnelvision/known_hosts` |
| Linux | `~/.config/tunnelvision/known_hosts` |
| Android | clear the data of the app |

On computers `~/.ssh/known_hosts` is respected too.

## Still stuck

Press **Show technical details → Copy the details** and
[open an issue](https://github.com/honorens/tunnelvision/issues/new). Check the text first and remove
addresses that you want to keep private. Logs on the server:

```sh
cd /opt/tunnelvision && sudo docker compose logs --tail 50
```
