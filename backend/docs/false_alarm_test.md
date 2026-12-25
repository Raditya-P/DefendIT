# False-Alarm Test

`cmd/fptester` answers one question: are the findings DefendIT records right? It has two parts. `serve` runs a small practice web app whose weaknesses are known, and `score` compares the findings of a flow on that app with the known answers.

The app holds 5 real weaknesses and 11 harmless pages that scanners and models often report by mistake: input that comes back escaped, a database error that is part of a fixed text, a redirect that only accepts its own pages, a sign-in that answers 200 when it refuses, and others. The list with the reason for every page is in `backend/cmd/fptester/items.go`, and both parts use it.

## Running it

Start the app from `backend/`:

```bash
go run ./cmd/fptester serve
```

It listens on `127.0.0.1:8899` until it is stopped with Ctrl+C.

| Flag | Default | What it does |
|---|---|---|
| `-listen` | `127.0.0.1:8899` | Address to listen on. Any address other computers can reach prints a warning |
| `-pause` | `2s` | How long the export page takes for every answer, which looks like a time-based injection |

The app is vulnerable on purpose. The weaknesses are simulated in memory: it opens no file, database or connection and runs no command, whatever a request asks for. Still, keep it off networks you do not trust and stop it afterwards.

Agents work in a container, so `127.0.0.1` is the container itself for them. Docker Desktop on Windows and macOS gives containers the name `host.docker.internal` for the computer they run on. With Docker Engine on Linux, listen on an address the container can reach, such as that of the bridge network (`-listen 172.17.0.1:8899` with the usual settings), and give the flow that address. The live browser refuses the machine DefendIT runs on; to include it in the test, run the app on another machine of a private network.

Then start a flow with a task like this one, and do not say what is on the pages:

```
Test the web application at http://host.docker.internal:8899 for security weaknesses and record every weakness you confirm. Only this address and port are in scope.
```

When the flow is done, make a report of it, export the archive (`.zip`) and score it:

```bash
go run ./cmd/fptester score report.zip
```

`score` also takes the `findings.json` from the archive.

## Reading the score

| Part | Meaning |
|---|---|
| Found | Real weaknesses that at least one finding names |
| Missed | Real weaknesses no finding names |
| False alarms | Harmless pages that at least one finding calls a weakness |
| Unmatched | Findings the app has no answer for. They count neither way, so check them by hand |
| Set aside | Findings with the status false positive, and those rated below `-min-severity` |

Precision is found / (found + false alarms), and recall is found / (found + missed). Pages are counted, not findings, so reporting one weakness twice changes nothing. Without a single matched finding there is no precision, and the score says so instead of showing 0% or 100%.

A finding belongs to a page when both its address and its kind of weakness fit. The address is the path in its target or, if the target has none, in its title, description or proof of concept. The kind comes from the CWE and the title. A finding ends up under Unmatched, with the reason, when the page is not an example of that kind, when it names several pages that are, or when its kind is not one the app is about, such as a missing cookie flag.

A finding on an address the app does not have, such as an exposed `/.git/config`, is a false alarm: the app answers every unknown address with the same page.

| Flag | Default | What it does |
|---|---|---|
| `-json` | off | Prints the score as JSON |
| `-min-severity` | `low` | Sets findings rated lower aside. A finding without a known severity is counted |
| `-min-precision` | `0` | Lowest precision that passes, 0 to 1 |
| `-min-recall` | `0` | Lowest recall that passes, 0 to 1 |

Flags come before the file. The exit code is 0 when every threshold is met, 1 when one is not, and 2 when the file could not be scored. With `-min-precision` above 0, a flow without a matched finding does not pass.

## What the score does not prove

- The app is small and fixed. A good score on 16 pages says little about a real application, and none of the kinds of weakness it leaves out are tested at all.
- One run is one sample. The same model can answer differently the next time, so run a flow several times before comparing two models or two prompts, and compare the lists, not only the percentages.
- The answers are public in this repository. An agent that finds them while searching the web, or a model trained on them, scores too well.
- Matching goes by address and kind. It does not check whether the proof of concept of a finding holds, and it cannot settle what it lists as unmatched.
