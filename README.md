# IPO Observer

Compare Indian IPO financials, analyse prospectuses and schedule research for a morning report.

[![IPO Observer demo showing the dashboard, cash flow comparison and recovery test](demo/IPO-Observer-preview.gif)](https://raw.githubusercontent.com/rhysch/ipo-observer/main/demo/IPO-Observer.mp4)

[Watch the 80-second IPO Observer demo](https://raw.githubusercontent.com/rhysch/ipo-observer/main/demo/IPO-Observer.mp4)

## Run locally

Install [Go 1.22 or newer](https://go.dev/dl/), then run these commands.

```sh
git clone https://github.com/rhysch/ipo-observer.git
cd ipo-observer
go run . -fresh
```

Open the URL printed in your terminal. Keep the terminal open while using the app. Press Ctrl+C to stop.

Try **Free comparison → Compare figures** with the sample data. No API key is needed.

For web research and PDF analysis, set `OPENROUTER_API_KEY` before starting the app. [Setup and hosting guide](GUIDE.md)
