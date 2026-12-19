# Formatting rules

All [rules](../internal/format/rules.go) are enabled by default. IDs are stable. See [Formatting behavior](formatting.md) for supported syntax and preservation boundaries.

## Indentation and structure

| ID | Name | Purpose | Example |
| --- | --- | --- | --- |
| I001 | `function-indent` | Place trusted function headers at column zero. | `  @F` → `@F` |
| I002 | `declaration-indent` | Indent ERB declarations inside functions and keep ERH declarations at column zero. | `#DIM UserVar` → `    #DIM UserVar` |
| I003 | `label-indent` | Indent labels at the current statement depth. | `$L` → `    $L` |
| I004 | `instruction-indent` | Indent ordinary instructions and block boundaries with four spaces per level. SIF targets belong to I005. | `IF X` → `    IF X` |
| I005 | `sif-indent` | Indent the complete physical instruction targeted by SIF one level deeper. | `@F` / `    SIF X` / `        RETURN` remains canonical |
| I006 | `comment-indent` | Indent standalone comments at the current statement depth. | `; note` → `    ; note` |
| I007 | `continuation-indent` | Indent continuation delimiters with their logical statement. | `{` / `}` → `    {` / `    }` |
| I008 | `preprocessor-indent` | Place trusted standalone bracket preprocessor directives at column zero. | `    [IF FEATURE]` → `[IF FEATURE]` |

## Expression and token spacing

S010 and S011 adjust only the spaces around the assignment operator. Expression rules also apply inside [numeric assignments](formatting.md#assignments-and-variable-roles).

| ID | Name | Purpose | Example |
| --- | --- | --- | --- |
| S001 | `command-spacing` | Use one space between a recognized command and its argument. | `IF\tA` → `IF A` |
| S002 | `binary-spacing` | Use one space around binary operators. | `A+B` → `A + B` |
| S003 | `ternary-spacing` | Use one space around ternary `?` and `#` operators. | `A?B#C` → `A ? B # C` |
| S004 | `unary-spacing` | Attach unary operators without merging distinct operator tokens. | `- A` → `-A` |
| S005 | `comma-spacing` | Remove spaces before commas and add one after them while preserving omitted arguments. | `F(A , B)` → `F(A, B)` |
| S006 | `delimiter-spacing` | Remove spaces before opening delimiters, inside opening delimiters, and before closing delimiters. | `F ( A )` → `F(A)` |
| S007 | `index-spacing` | Remove spaces around index colons. | `FLAG : 0` → `FLAG:0` |
| S008 | `case-spacing` | Use one space around CASE `IS` and `TO` keywords. | `CASE IS   +1, 2   TO   3` → `CASE IS +1, 2 TO 3` |
| S009 | `token-spacing` | Normalize remaining expression token gaps while retaining required word separators. | `USR_A  USR_B` → `USR_A USR_B` |
| S010 | `assignment-left-spacing` | Use one space immediately before a proven assignment operator. | `A=1` → `A =1` |
| S011 | `assignment-right-spacing` | Use one ASCII space immediately after a proven assignment operator. | `A =  1` → `A = 1` |
| S012 | `declaration-word-spacing` | Use one space between recognized declaration keywords, modifiers, names, and object #DEFINE body separators. | `#DIM  UserVar` → `#DIM UserVar` |
| S013 | `declaration-default-spacing` | Use one space around declaration and parameter default equals signs. | `ARG:0=1` → `ARG:0 = 1` |
| S014 | `inline-comment-spacing` | Use one ASCII space before a proven attached ordinary comment. | `IF A; note` → `IF A ; note` |
| S015 | `comment-prefix-spacing` | Use one space after an ordinary standalone or inline comment prefix when its code end is proven. | `;note` → `; note` |
| S016 | `preprocessor-field-spacing` | Use one space between a trusted bracket directive and its operand. | `[IF   FEATURE]` → `[IF FEATURE]` |
| S017 | `form-placeholder-padding` | Remove edge padding inside proven FORM placeholders. | `PRINTFORM { A+1 }` → `PRINTFORM {A+1}` |
| S018 | `label-marker-spacing` | Remove ASCII padding between a trusted `@` or `$` marker and its identifier. | `@  F` → `@F` |
| S019 | `form-condition-spacing` | Normalize the condition-side spacing of a FORM conditional. | `\@A?yes#no\@` → `\@ A ?yes#no\@` |
| S020 | `pixel-unit-spacing` | Use one ASCII space between a proven EMEE graphical numeric expression and its terminal `px` unit, preserving unit case. | `PRINT_SPACE (W+1)px` → `PRINT_SPACE (W+1) px` |

## Line and file layout

| ID | Name | Purpose | Example |
| --- | --- | --- | --- |
| L001 | `blank-line-whitespace` | Remove grammar whitespace from surviving ordinary blank lines. | spaces → empty line |
| L002 | `code-trailing-whitespace` | Remove trailing grammar whitespace from proven ordinary code. | `RETURN 1   ` → `RETURN 1` |
| L003 | `comment-trailing-whitespace` | Remove trailing ASCII spaces and tabs from ordinary comments. | `; note   ` → `; note` |
| L004 | `function-separation` | Keep exactly one blank line before each subsequent trusted function and its attached ordinary comment group. | `RETURN 0` / `@G` → `RETURN 0` / blank / `@G` |
| L005 | `blank-line-runs` | Reduce ordinary blank-line runs to one blank line outside function boundaries. | `A` / blank / blank / `B` → `A` / blank / `B` |
| L006 | `file-boundary-blank-lines` | Remove ordinary blank-line runs at the beginning and end of a file. | blank / `@F` / blank → `@F` |
| L007 | `declaration-body-separation` | Insert one blank line between a trusted leading ERB `#DIM`/`#DIMS` prologue and the function body. | `#DIM UserVar` / `RETURN 0` → `#DIM UserVar` / blank / `RETURN 0` |
| F001 | `final-newline` | Add a final newline to a nonempty rendered file. | `@F` → `@F\n` |
| F002 | `line-ending-normalization` | Normalize physical line endings only when LF or CRLF is explicitly selected. | `A\r\nB\n` with LF → `A\nB\n` |

## Selection and explanations

`--select=all`, `--select=none`, or a comma-separated ID list controls selection. `--ignore` excludes selected rules. `--rules` prints the catalog and `--explain` reports committed changes. See the [CLI guide](cli.md#rule-selection) and [Core API](api.md).
