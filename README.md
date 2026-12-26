![A launcher linked to a missing interpreter](assets/cover.webp)

# whyexec

The script is right there. Your shell says “No such file or directory.” Which file is missing?

**whyexec** walks from a command name through symlinks and interpreter lines. It reads file metadata and a bounded header without executing the command.

![A Python launcher trace ends at a missing interpreter](assets/demo.gif)

[Open the interactive report](https://xrs0.github.io/whyexec/) · [Download binaries](https://github.com/XRS0/whyexec/releases/latest)

## Install

[Download a release binary](https://github.com/XRS0/whyexec/releases/latest) or install with Go 1.23 or later on macOS or Linux.

```sh
go install github.com/XRS0/whyexec@v0.2.0
whyexec --demo
```

From a source checkout, use `go build -o whyexec .` and `./whyexec --demo`.

## Offline report

```sh
whyexec --demo --html > demo.html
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
