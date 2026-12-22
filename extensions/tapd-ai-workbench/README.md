# TAPD → Multica AI Workbench

A Chrome / Edge extension that adds an **打开AI工作台** button to TAPD story
and bug pages. The button sits right after the "ID: …" label in the title row. Clicking it opens the issue imported from that TAPD item in the
Multica desktop app, via `multica://open/tapd?kind=<story|bug>&id=<TAPD id>`.

The desktop app looks the item up in every workspace you belong to; the item
must have been imported by TAPD sync first.

## Install

1. Open `chrome://extensions` (or `edge://extensions`) and turn on
   **Developer mode**.
2. Click **Load unpacked** and pick this folder.
3. Open a TAPD story or bug; the button appears next to its ID.

The first click asks the browser for permission to open Multica; tick
"always allow" to skip it next time. The desktop app must have been started
at least once so the `multica://` link is registered.

## Test

```sh
node --test extensions/tapd-ai-workbench/tapd-item.test.mjs
```
