# IPO Observer

IPO Observer is a Go web app for overnight research on Indian IPOs. Schedule a question, compare two years of financial statements, and review the findings and source links in the morning. Check the underlying filings before making financial decisions.

## Quick demo

Open [Preview.html](Preview.html) in a browser after cloning to explore simulated job states without billing. [Offline.html](Offline.html) runs calculations on a fictional financial excerpt.

For the working server, install Go 1.22 or later and run these commands in the repository root.

```sh
go test ./...
go run . -fresh -open
```

Select **Free comparison** and load [inbox/example.txt](inbox/example.txt). The example shows revenue growth of 32.3% alongside negative operating cash flow. Web research and PDF analysis require a host-configured OpenRouter key and may incur charges. API tests use simulated responses.

For the optional launchers, build the executable first with `go build -o sentinel .` on Linux or `go build -o Sentinel.exe .` on Windows.

## Night Shift project status

The Go worker saves scheduled jobs, restores pending work after restart, and marks interrupted requests for manual review to avoid billing twice. This prototype was developed with OpenAI Codex. It does not include a Tirion build record, Omega orchestration, a verified six-hour unattended run or a passing SonarQube gate.

## Shared access

Users open one HTTPS address and sign in using an account from the host. Only the host supplies an OpenRouter key. The server runs the overnight queue. A fresh local copy does not connect to a shared account by itself.

## Personal use on WSL
Wait for any previous version's active job to finish and save your report before stopping it. The previous queue in runs is separate and is never imported or restarted.

Run bash setup-owner.sh once. Enter the dedicated key at the hidden prompt. The script stores it in a file with owner-only permissions at ~/.config/ipo-observer/openrouter (or under XDG_CONFIG_HOME). Remove this file to forget the saved key. Run bash start.sh. The executable uses OPENROUTER_API_KEY when provided. On Windows use Start.cmd with that environment variable configured. Local mode without accounts is for one trusted computer. Keep it awake. Never expose this mode via port forwarding.

## Multi-user deployment
Use one always-on Linux instance behind an HTTPS reverse proxy that preserves Host, Origin and Authorization. Do not expose the internal HTTP port publicly. Use persistent storage and one replica only.

1. Create a dedicated standard OpenRouter key at https://openrouter.ai/settings/keys. Set a daily reset and a $1 spending limit, or set OBSERVER_DAILY_USD to your chosen positive USD cap and set the key's daily limit no higher than that. The shared server declines research if the key metadata cannot confirm this. The app checks reported daily usage before each call. Provider enforcement is needed because a request can cost more than the remaining budget.
2. Generate a different account for each person with ./sentinel -invite demo or go run . -invite demo. The command prints name:password. Keep the password private. Do not reuse a name for another person because reports are stored under that name. To revoke access remove that entry and restart. Keep the data volume private.
3. Set the following on the server using secret settings or a protected .env file excluded from version control. Never distribute the file.
   - OPENROUTER_API_KEY holds the dedicated key.
   - OBSERVER_USERS contains the generated name:password pairs separated by commas.
   - OBSERVER_ORIGIN holds the exact public URL such as https://ipo.example.org with no path.
   - OBSERVER_DAILY_USD defaults to 1.
4. Run docker compose up -d --build and route HTTPS to 127.0.0.1 port 8080. For managed container hosting use the Dockerfile with a persistent volume at /data writable by UID 10001, a PORT environment variable and /healthz for health checks. Use a single instance with sleep disabled. Set an upstream request size limit of 12 MiB and login rate limits.
5. Share only the HTTPS URL and individual credentials. The browser uses HTTP Basic authentication. Close the private browser session after use on shared devices. No local installation is required.

## Jobs
A user reserves up to three requests per UTC start date. Cancelling before processing releases a reservation. Failed attempts count. Each account has one active task. Save the latest report before submitting another. The server processes jobs one at a time. A schedule specifies the earliest start, never a guaranteed delivery time. Server restarts recover pending tasks. Interrupted calls are marked for review to avoid duplicate billing.

Use public filings only. The task and optional PDF are sent to OpenRouter. A queued PDF is stored on the private data volume until completion or cancellation. The latest report and request counts remain on disk. The server administrator can access these files. Verify results against original sources. Free comparison sends text excerpts to the server. Offline.html works without a server. Run go test . for offline tests.
