# Encoding and line endings

## Default input

The default `--input-encoding=auto` accepts strict UTF-8 with an optional BOM and BOM-marked UTF-16LE or UTF-16BE. It rejects malformed UTF-8, invalid UTF-16 length or surrogate pairs, UTF-32, and legacy encodings.

## CP932 and CP949 input

```sh
erafmt --input-encoding=cp932 --utf8 -w cp932-files/
erafmt --input-encoding=cp949 --utf8 -w cp949-files/
erafmt --input-encoding=cp949-fallback --utf8 --check scripts/
```

All four profiles require `--utf8` in every mode, including `--check` and `-l`. Output uses UTF-8 with a BOM. A UTF-8 or UTF-16 BOM always takes precedence. Invalid input fails without writing the file.

| Input profile | Interpretation of BOM-less files |
| --- | --- |
| `cp932` | Windows-932, including vendor extensions and user-defined characters. |
| `cp949` | Windows-949, including extended Hangul syllables. |
| `cp932-fallback` | UTF-8 if valid, otherwise CP932. |
| `cp949-fallback` | UTF-8 if valid, otherwise CP949. |

Use an exact profile when the encoding is known. Some byte sequences are valid in multiple encodings and represent different text. The fallback profiles never guess between CP932 and CP949.

## Output encoding

```sh
erafmt --utf8 -w scripts/
erafmt --utf8 --select=none -w scripts/
```

UTF-8/UTF-16 encoding and BOM are restored after formatting by default. `--utf8` outputs UTF-8 with a BOM for files and stdin, including empty decoded content. The BOM allows legacy Emuera 1.824 to recognize UTF-8 rather than use its Shift-JIS default. Use `--utf8 --select=none` to convert encoding without changing formatting. Encoding differences count as changes for `--check`, `-l`, and `-w`; `--explain` reports only formatting rule edits. The option does not bypass encoding validation or fatal formatting errors.

## Line endings

By default, existing LF, CRLF, and CR terminators are preserved, including mixed line endings. Newly inserted lines use a nearby or last surviving terminator, falling back to LF.

Use `--eol=lf` or `--eol=crlf` to normalize the file. Normalization requires F002 and an explicit style. Selecting F002 alone preserves existing terminators. With F002 disabled, the explicit style applies only to new line breaks inserted by L004, L007, and F001.

## BOM boundaries

UTF-16LE output that would start with `FF FE 00 00` is rejected before writing because that prefix is indistinguishable from a UTF-32 BOM. Use `--utf8` for such content. Leading indentation and blank lines are retained when removing them would expose a content U+FEFF as an encoding BOM.

See [Formatting behavior](formatting.md#partial-formatting-and-errors) for partial formatting and fatal errors.
