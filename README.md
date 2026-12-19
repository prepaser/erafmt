# erafmt

A standalone Go formatter for EraBasic `.ERB` and `.ERH` source files.

## Features

- Selectable rules for indentation, expression and FORM spacing, declarations, comments, and file layout.
- Common, Emuera 1.824, and EMEE dialects with conservative syntax recognition.
- Preserves literal text, data payloads, macros, and unresolved syntax. Reports incomplete formatting.
- Preserves UTF-8/UTF-16 encoding, BOMs, and existing line endings by default. Supports CP932 and CP949 input with UTF-8 output.
- Formats files or stdin, checks directories, lists changes, and rewrites files in place.
- Text or JSON diagnostics, rule explanations, and text/NUL/JSON path lists for scripts and CI.

## Quick Start

Download prebuilt binaries from [GitHub Releases](https://github.com/prepaser/erafmt/releases), or install Go and build from the repository root:

```sh
go build -buildvcs=false -o erafmt .
```

Preview one file, check a directory, or apply formatting:

```sh
./erafmt script.ERB
./erafmt --check scripts/
./erafmt -w scripts/
```

By default, `-w` can save partial formatting. Use `-w --skip-unsupported` to leave files with unsupported diagnostics untouched, including their encoding.

With no path, erafmt reads ERB from stdin and writes formatted source to stdout. Use `--stdin-kind=erh` for header files. `--check` exits with `1` for formatting differences and `2` for errors or unsupported syntax. Use `--allow-unsupported` to keep diagnostics while checking only the formatting differences. Use `--eol=lf` or `--eol=crlf` to normalize line endings.

Choose a dialect, inspect the rule catalog, or convert legacy files:

```sh
./erafmt --dialect=emee script.ERB
./erafmt --rules
./erafmt --input-encoding=cp932 --utf8 -w cp932-files/
./erafmt --input-encoding=cp949 --utf8 -w cp949-files/
```

All rules are enabled by default. Use `--select=I001,I004` or `--ignore=S002` to adjust them. See the [CLI guide](docs/cli.md) for the complete usage reference and [file handling](docs/cli.md#file-handling) for platform support when rewriting files.
