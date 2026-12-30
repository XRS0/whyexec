[![whyexec — An expedition rover follows a path along the rim of a volcanic canyon](assets/cover.webp)](https://xrs0.github.io/whyexec/)

<h3 align="center">Which copy of the command did your shell find?</h3>

<p align="center"><strong><a href="https://xrs0.github.io/whyexec/">Open report</a></strong> &nbsp; · &nbsp; <a href="https://github.com/XRS0/whyexec/releases/download/v0.3.0/whyexec.html">Offline HTML</a> &nbsp; · &nbsp; <a href="#install">Install</a> &nbsp; · &nbsp; <a href="examples/path-order.json">Sample JSON</a> &nbsp; · &nbsp; <a href="https://github.com/XRS0/whyexec/releases/tag/v0.3.0">Binaries v0.3.0</a></p>

A script can exist and still fail with “No such file or directory.” Follow PATH, symlinks and the shebang to the missing interpreter without running the script.

[![Three launchers in PATH. The selected copy points to a missing interpreter and shadows a working copy.](assets/terminal.gif)](https://xrs0.github.io/whyexec/)

## Install

[Download a release binary](https://github.com/XRS0/whyexec/releases/latest) or install with Go 1.23 or later on macOS or Linux.

```sh
go install github.com/XRS0/whyexec@v0.3.0
whyexec --demo --all
```

From a source checkout, use `go build -o whyexec .` and `./whyexec --demo`.

## Which copy wins?

A stale launcher can still have execute permission. Moving a working copy later in PATH will not fix the first copy's missing interpreter. Print every candidate and compare them before changing anything.

```sh
whyexec --demo --all
whyexec --all poetry
whyexec --path "$HOME/.local/bin:/usr/bin" --all poetry
```

The demo traces three launchers on a synthetic filesystem.

| PATH position | Selection | Finding |
| --- | --- | --- |
| 1 | selected | The launcher is executable. Its interpreter is missing. |
| 2 | skipped | The file lacks execute permission. |
| 3 | shadowed | The interpreter chain resolves to an ELF header. |

`--path` replaces the search path for this invocation only, including the lookup behind `/usr/bin/env NAME`. Empty segments represent the current directory. An unset PATH supplies no search directories. Use a slash to inspect an explicit path instead.

`--all` preserves repeated entries and their one-based positions, leaving gaps for absent files. It expands the initial command only. Interpreters keep ordinary first-match behavior. The selected entry controls the exit code, even when a later copy has a clean trace. When no entry qualifies, the first rejection explains the failure. If no files match, the report contains one missing result.

## JSON for scripts

```sh
whyexec --demo --all --json > trace.json
jq -r '.entries[] | [.selection, .status, .source] | @tsv' trace.json
```

The [complete sample](examples/path-order.json) shows the `whyexec/v1` document. Each entry includes its source, selection, status, summary and ordered steps. The position is present for PATH hits. The top-level status is `ok`, `broken` or `unknown`. The demo exits successfully while preserving its simulated `broken` status in the report.

Treat paths and step details as diagnostic strings. Non-printable characters are escaped for display. Choose either `--json` or `--html` and put flags before the command name.

## Offline report

```sh
whyexec --demo --all --html > demo.html
whyexec --html ./scripts/start > report.html
```

Open the file in a browser. Press `/` to filter rows, switch between the table and text, or save the visible results. The report embeds its own styles, scripts and [fonts](assets/FONTS.txt). It runs offline without a local server.

Try filtering for `python` to isolate the interpreter chain. A real report includes local paths and may contain your username.

The usual exit codes still apply. A finding can produce a complete report and a nonzero exit code. Review the contents before sharing. Terminal emphasis on macOS and Linux respects `NO_COLOR` and is disabled when output is redirected.

[![Interactive report with a searchable table](assets/report.png)](https://xrs0.github.io/whyexec/)

## A broken launcher

After a Python upgrade, a launcher can survive while the interpreter it names disappears. This is the built-in synthetic example.

```text
whyexec  poetry
  ↳ symlink    /home/demo/.local/bin/poetry → /home/demo/.local/share/uv/tools/poetry/bin/poetry
    ↳ executable /home/demo/.local/share/uv/tools/poetry/bin/poetry
      ↳ shebang    /home/demo/.local/share/uv/tools/poetry/bin/python
        ↳ symlink    /home/demo/.local/share/uv/tools/poetry/bin/python → /opt/python/3.12/bin/python3.12
          ↳ blocked    /opt/python/3.12/bin/python3.12  ·  missing

Broken interpreter: python3.12 is missing.
```

The Python installation behind the environment is the first place to investigate. The entry point itself still exists.

## Usage

| Command | What it inspects |
| --- | --- |
| `whyexec poetry` | First executable candidate in the current PATH |
| `whyexec ./scripts/start` | Exactly this path, even if an earlier name exists on PATH |
| `whyexec /usr/local/bin/tool` | An absolute path and any final symlinks |
| `whyexec -- -example` | A command whose name starts with a dash |
| `whyexec --demo` | An in-memory example with no dependency on a Python installation |

An absolute interpreter path continues the trace. For `#!/usr/bin/env node`, whyexec first inspects the launcher and then searches PATH for `node`. If no usable PATH candidate exists, the first rejected candidate can explain why.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | No obvious resolution problem, or successful demo/help |
| 1 | Missing path, denied execute access, non-regular file, cycle, empty interpreter or CRLF shebang |
| 2 | Invalid invocation, inspection limit, unreadable header or unsupported format |

## Scope

- Supports absolute shebangs and the simple `/usr/bin/env NAME` form. It does not evaluate shell aliases, functions, activation scripts, interpreter flags or `env -S`.
- Reports the final symlinks in a path. The OS resolves links in parent directories. Inspection stops at 32 transitions and limits the shebang to 4 KiB. Kernels may enforce shorter limits.
- A CRLF warning is a portability finding. Platforms differ in how they parse the carriage return.
- ELF and Mach-O recognition uses magic bytes only. A matching signature says nothing about the CPU, loader, libraries, code signing or whether a program will actually start. Execute access is evaluated with the caller's real IDs.
- The tool prints local paths. Review them before sharing a trace. Use it on your own filesystem and avoid inspecting files being replaced concurrently.
