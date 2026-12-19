# Formatting behavior

erafmt formats recognized EraBasic syntax while preserving literal text and unresolved constructs. It does not replace runtime validation or resolve a complete project's symbols. See [Formatting rules](rules.md) for individual rules and [CLI](cli.md) for options.

## Layout and structure

Function headers start at column zero. Statements and block boundaries use four spaces per level. ERB declarations inside functions are indented. ERH directives remain at column zero. The formatter handles common conditionals, loops, SIF, data blocks, function lists, and trusted preprocessor regions.

Blank lines and comments are adjusted only where their role is known. Skipped bodies, continuation interiors, decorative comments, and raw payloads retain their content. Existing line endings are preserved by default. See [Encoding and line endings](encoding.md#line-endings) for explicit normalization.

## Declarations and function headers

The formatter recognizes trusted function headers, labels, DIM and DIMS declarations, and relevant attributes. Duplicate declarations, suspicious dimensions or initializers, and incompatible attributes can produce diagnostics. Macro-bearing, conditional, and otherwise unresolved declarations defer checks. Invalid or uncertain boundaries can preserve a function or the file.

ERH accepts DEFINE, DIM, and DIMS directives. Unsupported directives and uncertain preprocessor state are preserved with diagnostics. Declaration fields and initializers can be spaced. `#DEFINE` bodies retain their literal text.

## Preprocessing and conditional paths

Bracket directives and executable markers can alter which lines are active. The formatter tracks structural state only when it can reconcile the possible paths. Ambiguous branches and skip regions remain preserved. Warnings allow formatting to continue. Structural errors leave the file unchanged.

## Expressions and FORM

Expression rules apply to recognized conditions, returns, calls, declarations, indexes, compound assignments, and FORM expression islands. Operators, commas, delimiters, and index colons receive spacing according to the selected rules. Token spelling and literal text remain unchanged. FORM values, widths, and conditions are formatted only where their boundaries can be established.

Unknown symbols, macros, aliases, markers, and runtime-dependent forms can prevent analysis. Type and shape checks cover proven cases and do not establish whole-program correctness. Uncertain content is preserved.

## Commands and METHOD contracts

The selected dialect controls recognition and argument checks. `common` is the default, `emuera1824` selects the base grammar, and `emee` enables its extensions. Known commands can still contain unresolved fields. Raw output, DATA payloads, macros, and unknown commands retain their literal content.

Some invalid argument shapes are reported as unsupported, while runtime-ignored arguments can produce warnings. For example, `INPUT` accepts up to three numeric fields in common mode and one in Emuera 1.824. Commands such as `CALLSHARP` require EMEE.

## Graphics

PRINT_IMG, PRINT_RECT, and PRINT_SPACE use dialect-specific argument checks. EMEE numeric graphics fields may use a terminal `px` unit. S020 formats its spacing only when the expression is recognized. Unknown image fields and invalid or ambiguous unit forms remain preserved.

## Control flow and data blocks

The formatter tracks trusted IF, SELECTCASE, loop, and DATA boundaries for indentation. Proven invalid structure produces diagnostics. Advisory warnings include loop control outside a loop, nonpositive REPEAT counts, and empty data blocks. Branch-dependent facts are retained only where the possible paths agree.

## Assignments and variable roles

S010 and S011 control the gaps around assignment operators. For a proven writable numeric destination, the expression rules also apply to the right side of `=` and `==`, including comma-separated values. This includes recognized numeric builtins and trusted private numeric declarations in the current function. String destinations, unresolved names, aliases, and uncertain declarations retain their plain assignment payloads. Plain assignments retain trailing whitespace and comment text. A malformed numeric expression can produce `unsupported_expression`. Compound assignment expressions use the expression rules.

A scoped `VARS` or `VARI` name can override a builtin throughout the function, even before its declaration. erafmt matches these names case-insensitively, preserves their plain assignment values, and defers builtin type checks on references to them. Skipped declarations have no effect. If an alias or an unspecified continuation separator can change a declared name, erafmt preserves all plain assignment values in that function. An alias confined to the initializer does not affect other names.

For example, `LOCAL=10/(MYVAR:0-1)` becomes `LOCAL = 10 / (MYVAR:0 - 1)`. `LOCALS=hello  world` becomes `LOCALS = hello  world`, keeping both spaces in the value. Read-only destinations and proven invalid roles can produce diagnostics. Runtime settings, dynamic indexes, and project-wide declarations are not inferred.

## NUL and executable markers

Literal payloads and ignored suffixes retain their bytes. An embedded NUL may belong to an identifier or terminate a field depending on its context. Executable markers and alias syntax can make a statement opaque. Mandatory inline markers retain their bytes and adjacent gaps.

## Continuations

Continuation bodies remain opaque by default. `--continuation-separator=TEXT` opts into analysis of joined rows with a literal separator. The formatter preserves physical row boundaries and skips edits that would cross them. The separator itself is never written. See [CLI](cli.md#fullwidth-spaces-and-continuations).

## Partial formatting and errors

Unsupported syntax can leave a statement, a function, or the entire file unchanged. Other statements in the same file can still be formatted. Use [`-w --skip-unsupported`](cli.md#modes-and-exit-codes) to skip writing the entire file in this case.

Fatal encoding, structural, resource, or edit-conflict errors leave the input unchanged. Diagnostics refer to the original physical source positions. Statements inside a preserved function may not be inspected further.

## Resource limits

Analysis and output are bounded to prevent excessive memory use. The limits include 512 structural or preprocessor levels, 32 MiB of formatter metadata, and 64 MiB per changed output or virtual continuation. Each expression range allows up to 65,536 fields or tokens and 1 MiB of token or nested FORM fingerprint text. A fatal `resource_limit` diagnostic retains the original decoded source and reports no changes. An unchanged larger input can pass through if the selected rules do not require parsing or modification.
