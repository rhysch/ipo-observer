# IPO Observer

IPO Observer helps you research Indian IPOs before the market opens. Ask a question about upcoming offers, analyse a public prospectus, or compare two years of company financials. The Go server runs scheduled tasks and saves the latest report for each account.

## Try it without a key

Download the repository ZIP and extract it, or clone the project. Open one of these files in your browser from the extracted folder.

| File | What you can try |
| --- | --- |
| [Preview.html](Preview.html) | Switch between scheduled, researching and ready states using fictional data. No job is submitted. |
| [Offline.html](Offline.html) | Enter figures in ₹ crore and calculate revenue growth, margin and debt-to-equity offline. |

### Run the web app

Install Go 1.22 or later. From a terminal, run

```sh
git clone https://github.com/rhysch/ipo-observer.git
cd ipo-observer
go test ./...
go run . -fresh -open
```

Keep the terminal open. If the browser does not open, copy the exact URL printed after **Local check PASSED**. The port can change each time. Opening `index.html` directly will not start the server.

Expand **Free comparison** and click **Compare figures**. The fictional [sample](inbox/example.txt) shows revenue growth of 32.3% and negative operating cash flow. To compare companies, select multiple text files using the same labels and column order. These calculations run on the Go server without an AI request.

## Research and scheduling

Only the server owner configures [OpenRouter](https://openrouter.ai/settings/keys). If someone hosts IPO Observer for you, open their HTTPS link and sign in with the credentials they provide.

1. Enter a question, for example *Which Indian mainboard IPOs open this week? Compare debt, cash flow and use of proceeds. Cite each filing.*
2. Leave the attachment empty for web search, or upload one public PDF excerpt up to 8 MiB for document-only research. Web search and PDF analysis can incur charges.
3. Choose **Research now** or select a start time within the next 48 hours on your local clock. The scheduled time is when work can begin. For a morning report, schedule it earlier.
4. Return to the same dashboard. **Scheduled** means waiting, **Researching** means processing, and **Ready** means the report appears below the form. Use **Print / Save PDF** before replacing it with another task.

A scheduled task makes one research request. Keep the server awake and online. When using a hosted server, you can close your browser and turn off your laptop. Verify claims against the cited filings. The app does not predict listing gains.

## Owner setup

For a personal Linux, WSL or macOS server, stop the demo with Ctrl+C, then run

```sh
bash setup-owner.sh
bash start.sh
```

The first script prompts for a dedicated key and saves it with owner-only permissions under `~/.config/ipo-observer/openrouter` or `XDG_CONFIG_HOME`. The launcher uses `OPENROUTER_API_KEY` if already set. Personal mode without accounts is for one trusted machine. Do not expose it through port forwarding.

On Windows, configure `OPENROUTER_API_KEY` in the host environment and run [Start.cmd](Start.cmd). It builds `ipo-observer.exe` on first use. See [Windows troubleshooting](Windows.txt). After pulling changes, rebuild with `go build -buildvcs=false -o ipo-observer.exe .` on Windows or `go build -buildvcs=false -o ipo-observer .` on Linux and macOS.

## Night Shift project status

The Go worker saves scheduled jobs, restores pending work after restart and flags interrupted requests for review to avoid duplicate charges. Automated tests use simulated OpenRouter responses. This prototype was developed with OpenAI Codex. There is no Tirion build record, Omega orchestration, verified six-hour unattended run or passing SonarQube gate in this repository.

## Multi-user deployment
Use one always-on Linux instance behind an HTTPS reverse proxy that preserves Host, Origin and Authorization. Do not expose the internal HTTP port publicly. Use persistent storage and one replica only.

1. Create a dedicated standard OpenRouter key at [OpenRouter](https://openrouter.ai/settings/keys). Set a daily reset and a $1 spending limit, or set OBSERVER_DAILY_USD to your chosen positive USD cap and set the key's daily limit no higher than that. The shared server declines research if the key metadata cannot confirm this. The app checks reported daily usage before each call. Provider enforcement is needed because a request can cost more than the remaining budget.
2. Generate a different account for each person with `go run . -invite demo`. The command prints name:password. Keep the password private. Do not reuse a name for another person because reports are stored under that name. To revoke access remove that entry and restart. Keep the data volume private.
3. Set the following on the server using secret settings or a protected .env file excluded from version control. Never distribute the file.
   - OPENROUTER_API_KEY holds the dedicated key.
   - OBSERVER_USERS contains the generated name:password pairs separated by commas.
   - OBSERVER_ORIGIN holds the exact public URL such as https://ipo.example.org with no path.
   - OBSERVER_DAILY_USD defaults to 1.
4. Run `docker compose up -d --build` and route HTTPS to 127.0.0.1 port 8080. For managed container hosting use the Dockerfile with a persistent volume at /data writable by UID 10001, a PORT environment variable and /healthz for health checks. Use a single instance with sleep disabled. Set an upstream request size limit of 12 MiB and login rate limits.
5. Share only the HTTPS URL and individual credentials. The browser uses HTTP Basic authentication. Close the private browser session after use on shared devices. No local installation is required.

## Jobs
A user reserves up to three requests per UTC start date. Cancelling before processing releases a reservation. Failed attempts count. Each account has one active task. Save the latest report before submitting another. The server processes jobs one at a time. A schedule specifies the earliest start, never a guaranteed delivery time. Server restarts recover pending tasks. Interrupted calls are marked for review to avoid duplicate billing.

Use public filings only. The task and optional PDF are sent to OpenRouter. A queued PDF is stored on the private data volume until completion or cancellation. The latest report and request counts remain on disk. The server administrator can access these files. Verify results against original sources. Free comparison sends text excerpts to the server. Offline.html works without a server. Run `go test ./...` for offline tests.
