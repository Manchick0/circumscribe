# The circumscribe language manual

Describes circumscribe **0.6.3**. Behaviour was taken from the implementation and
checked by running it; where the implementation and the evident intent disagree,
the manual says so (see [Quirks](#10-quirks) and [Known bugs](#11-known-bugs)).

In the examples, `=>` marks the result of evaluating an expression. It isn't part
of the language.

1. [Overview](#1-overview)
2. [Circumscribed files](#2-circumscribed-files)
3. [Lexical structure](#3-lexical-structure)
4. [Definitions](#4-definitions)
5. [Expressions](#5-expressions)
6. [Patterns](#6-patterns)
7. [Grammars: `match` and `switch`](#7-grammars-match-and-switch)
8. [Static checking](#8-static-checking)
9. [Best patterns](#9-best-patterns)
10. [Quirks](#10-quirks)
11. [Known bugs](#11-known-bugs)
12. [Standard library](#12-standard-library)
13. [Command line](#13-command-line)
14. [Syntax summary](#14-syntax-summary)

## 1. Overview

Circumscribe is a macro tool with a small functional language inside it.

- **Every value is a string**, called a *snippet*. Numbers and booleans are just
  snippets such as `|42|` and `|true|`.
- **Types are patterns.** A pattern is a regular language, that is, a set of
  strings. `natural` is the set of decimal numerals; `|a| + |b|` is the set
  containing `a` and `b`.
- **Checking happens before evaluation.** An argument is accepted if every string
  its expression could produce belongs to the parameter's pattern.
- There are no loops, mutable variables or first-class functions. Use recursion.

```circumscribe
def greeting: greet(|Marie|)

def greet(name):
    |Bonjour, <name>!|

# greeting => Bonjour, Marie!
```

## 2. Circumscribed files

A file is *circumscribed* if its name is wrapped in angle brackets, with the
extension outside: `<main>.c` produces `main.c`, `<a>.tar.gz` produces `a.tar.gz`.

Inside it, `<expression>` is replaced by the expression's value and everything else
is copied verbatim:

```c
// <main>.c
#include <lt>stdio.h<gt>
<# This comment does not reach the output. >
int main(void) {
    puts(<cescape(greeting)>);
    return 0;
}
```

Rules worth remembering:

- **Every `<` opens a placeholder.** There is no backslash escape at file level.
  Write `<lt>` for a literal `<`, including in `#include` lines, comparisons,
  shifts, generics and HTML.
- A lone `>` is ordinary text; `<gt>` is optional.
- `<#...>` is a comment. It ends at the *first* `>`, so it can't contain one.
- Placeholders may span lines and may hold any expression.
- A bare `<` or `>` comparison isn't allowed directly in a placeholder.
  Parenthesize it: `<(a > b)>`.

Definitions live in a *context file*, by default `.circumscribe` in the current
working directory. A context file holds only definitions; a circumscribed file
holds only text and placeholders.

## 3. Lexical structure

**Whitespace** (space, tab, CR, LF) separates tokens and is otherwise
insignificant. Indentation is purely cosmetic.

**Comments** run from `#` to the end of the line. Within a literal, `#` is text.

**Identifiers** consist of ASCII letters, `'`, `_` and `.`. **Digits aren't
allowed**: `f1` is not an identifier. A dot has no meaning of its own and serves
as a naming convention for namespaces (`html.escape`). By convention, a trailing
`'` marks an internal helper.

**Keywords** (`def pat match in switch case if else raise not and or satisfies
where`) aren't reserved by the parser, but naming a macro after one will generally
make it impossible to call. Avoid it.

**Literals** are written between vertical bars, and may span lines:

```circumscribe
|hello|              => hello
|1 + 1 is <|1| + |1|>|   => 1 + 1 is 2
|a # b > c|          => a # b > c
||                   =>
```

An unescaped `<` in an expression literal starts an interpolation. Escapes:

| Escape | Meaning | Escape | Meaning |
|---|---|---|---|
| `\|` | vertical bar | `\n` | line feed |
| `\<` | less-than | `\r` | carriage return |
| `\\` | backslash | `\t` | tab |
| `\uXXXX` | code point | `\b` | backspace |

Anything else after a backslash is an error, `\>` and `\"` included.

`\u` needs at least four hexadecimal digits but consumes **as many as follow**, so
`|\u0041BC|` is U+41BC and not `ABC`. Break the run with an interpolation:

```circumscribe
|\u0041|             => A
|\u0041<|BC|>|       => ABC
```

There are no bare numbers. Write `|5|`, never `5`.

## 4. Definitions

### Macros

```circumscribe
def name: |Marie|

def surround(source: any, by: w) -> any:
    |<by><source><by>|

# name => Marie
# name() => Marie
# surround(|a|, |*|) => *a*
```

- A parameter without an annotation is `any`.
- The return pattern (`->`) is optional and inferred, **except for recursive
  macros** (including mutually recursive ones), where it's required.
- A macro without parameters can be applied with or without `()`, unless it is
  [impure](#purity).
- The number of arguments must match exactly. There is no overloading, and no
  default arguments.
- Order doesn't matter: definitions may refer to later ones, also across several
  context files.
- Defining a name twice in user context is an error. Macros and patterns have
  separate namespaces.

### Patterns

```circumscribe
pat digit: |0|-|9|
pat hex: digit + |a|-|f| + |A|-|F|
pat color: |#| * hex * hex * hex

def is_color(source: any) -> boolean:
    source satisfies color

# is_color(|#fA0|) => true
# is_color(|#xyz|) => false
```

Pattern definitions take no parameters and can't be recursive, directly or not:
recursion would make the language non-regular.

### Scope

Scoping is lexical. A body sees its parameters, its local bindings and the global
definitions, never the locals of its caller. Locals shadow globals.

## 5. Expressions

### Conditionals

`else` is mandatory, since everything has to produce a value.

```circumscribe
def max(a: natural, b: natural) -> natural:
    if a > b: a else b

# max(|3|, |12|) => 12
```

### Bindings

`where` is a postfix: it binds names for the expression to its left.

```circumscribe
def rectangle(w: natural, h: natural):
    |area <area>, perimeter <perimeter>| where
        area: w * h,
        perimeter: (w + h) * |2|

# rectangle(|2|, |3|) => area 6, perimeter 10
```

Bindings are evaluated eagerly, before the body, and **can't see each other**.
Chain a second `where` if one depends on another; the later one is the outer one:

```circumscribe
x where x: y + |1| where y: |3|     => 4
x where y: |3|, x: y                => error: Could not resolve identifier 'y'
```

`where` binds loosest of all, so after an `if`, `match` or `switch` it covers the
whole construct, condition included.

### Errors

`raise` aborts with a message. Its pattern is `never`, so it fits anywhere. Errors
can't be caught.

```circumscribe
def half(n: natural) -> natural:
    if n > |1|: n / |2| else raise |<n> is too small|

# half(|9|) => 4
# half(|1|) => error: 1 is too small
```

### Operators

From the tightest to the loosest:

| Operators | Operands | Result | Notes |
|---|---|---|---|
| `f(...)`, `(...)`, `not` | | | `not` applies to the next *operand* only |
| `*` `/` | `natural` | `natural` | `/` truncates |
| `+` `-` | `natural` | `natural` | `-` stops at `0` |
| `<` `>` | `natural` | `boolean` | no `<=`, `>=` |
| `=` `satisfies` | any | `boolean` | string equality / membership; no `!=` |
| `and` | `boolean` | `boolean` | short-circuits |
| `or` | `boolean` | `boolean` | short-circuits; see the warning below |
| `where` | | | |

`if`, `match`, `switch` and `raise` extend as far right as they can:
`if c: a else b + |1|` parses as `if c: a else (b + |1|)`.

Arithmetic is arbitrary-precision over naturals. `natural` has no leading zeros
and no sign.

```circumscribe
|2| + |3| * |4|         => 14
|10| - |3| - |2|        => 5
|3| - |5|               => 0
|7| / |2|               => 3
|007| + |1|             => error: Pattern '|007|' is not assignable to 'natural'
```

> **Warning: parenthesize around `or` and after `not`.** The right side of `or`
> stops before `=`, `<`, `>`, `satisfies` and `and`, so the rest is applied to the
> *whole* `or`. `not` takes just one operand.

```circumscribe
|a| = |b| or |a| = |a|          => error: Pattern '|a|' is not assignable to 'boolean'
|a| = |b| or (|a| = |a|)        => true
|true| or |true| and |false|    => false
|true| or (|true| and |false|)  => true
not |a| = |b|                   => error: Pattern '|a|' is not assignable to 'boolean'
not (|a| = |b|)                 => true
```

The second pair is the dangerous one: it type-checks and gives a different answer.

## 6. Patterns

| Syntax | Meaning |
|---|---|
| `\|abc\|` | exactly this string; `<` needs no escape here |
| `\|a\|-\|z\|` | one character in an inclusive range |
| `name` | a named pattern |
| `p...` | zero or more repetitions |
| `p?` | `p` or nothing |
| `!p` | complement: any string *not* in `p` |
| `p & q` | intersection |
| `p * q` | concatenation |
| `p + q` | union |
| `p \ q` | difference, the same as `p & !q` |

Precedence, tightest first: postfix `...` `?`, then `!`, `&`, `*`, and finally `+`
and `\` together. Note that the algebra reads as in formal language theory: `*` is
"then", `+` is "or". There's no "one or more"; write `p * p...`.

```circumscribe
pat identifier: (letter + |_|) * (letter + |_| + |0|-|9|)...
pat letter: |a|-|z| + |A|-|Z|
pat version: natural * |.| * natural * (|-| * letter...)?

# |foo_1| satisfies identifier => true
# |1foo| satisfies identifier => false
# |1.20-beta| satisfies version => true
```

### Built-in patterns

| Name | Definition | Role |
|---|---|---|
| `w` | any one character | |
| `e` | `\|\|` | identity of `*` |
| `never` | `w & e` | the empty set, identity of `+`; the pattern of `raise` |
| `any` | `!never` | every string |
| `s` | one ASCII whitespace character | |
| `boolean` | `\|true\| + \|false\|` | |
| `natural` | `0`, or digits without a leading zero | |

### Traps

- **`!p` complements over all strings, not over characters.** `!s` contains `||`
  and `|abc|`. For "a character other than", write `w & !s`.
- **`!s...` is `!(s...)`**, as postfix binds tighter.
- **`p...` requires `p` not to match the empty string.** `any...` and `(!s)...`
  are rejected; `w...` and `(w & !s)...` are fine.
- **`\` groups to the right and shares its level with `+`.** `a \ b \ c` means
  `a \ (b \ c)`, and `a \ b + c` means `a \ (b + c)`. Always parenthesize.
- **Don't put anything after `any` in a pattern expression**; use `w...`.
  See [Known bugs](#11-known-bugs).

```circumscribe
|c| satisfies |a|-|z| \ |b| + |c|       => false
|c| satisfies (|a|-|z| \ |b|) + |c|     => true
|a b| satisfies (w & !s)...             => false
```

## 7. Grammars: `match` and `switch`

A grammar tests a string and takes it apart. It looks like a literal whose
interpolations are patterns, optionally named:

```circumscribe
def key(pair: any) -> any:
    match |<name: w...>=<any>| in pair:
        name
    else raise |'<pair>' is not a pair|

# key(|color=red|) => color
# key(|color|) => error: 'color' is not a pair
```

- `<name: pattern>` binds the matched part, `<pattern>` only checks it.
- The grammar must match the **whole** string.
- `else` is mandatory.

`switch` tries several grammars and takes the first that matches. Cases aren't
separated by commas, and at least one is required.

```circumscribe
def describe(source: any) -> any:
    switch source:
        case ||: |nothing|
        case |<n: natural>|: |the number <n>|
        case |<a: natural>-<b: natural>|: |from <a> to <b>|
    else |something else|

# describe(||) => nothing
# describe(|42|) => the number 42
# describe(|1-9|) => from 1 to 9
# describe(|x|) => something else
```

**Matching is greedy, left to right, with backtracking.** Each segment takes the
longest part that still lets the rest match. Constrain the segment to stop at the
first separator:

```circumscribe
match |<a: any>,<b: any>| in |1,2,3|: |[<a>] [<b>]| else ||              => [1,2] [3]
match |<a: (w & !|,|)...>,<b: any>| in |1,2,3|: |[<a>] [<b>]| else ||    => [1] [2,3]
```

**A grammar may also be a bare pattern**, but if it starts with `|` it's read as a
grammar literal, so an operator can't follow it. Wrap it:

```circumscribe
match natural in |12|: |yes| else |no|              => yes
match |a| + |b| in |a|: |yes| else |no|             => error: Expected 'in'
match (|a| + |b|) in |a|: |yes| else |no|           => yes
match |<|a| + |b|>| in |a|: |yes| else |no|         => yes
```

If a name is bound twice, the last binding wins; the two aren't required to be
equal. Grammars are static: a runtime value can't be spliced into one.

## 8. Static checking

An expression of pattern `P` is accepted where `Q` is expected if `P & !Q` is
empty. The inferred patterns are structural:

| Expression | Pattern |
|---|---|
| `\|a<x>b\|` | `\|a\| * X * \|b\|` |
| `if`, `match`, `switch` | union of all branches |
| comparisons, `and`, `or`, `not` | `boolean` |
| arithmetic | `natural` |
| `raise` | `never` |
| `f(...)` | the return pattern of `f` |

Inspect a macro with `circumscribe infer <name>`:

```console
$ circumscribe infer greet
greet :: (any) -> |Bonjour, | * any * |!|
```

### Narrowing

Conditions refine what is known about a parameter, a local or a pure, argumentless
macro. `=` and `satisfies` contribute facts; `and`, `or`, `not` combine them. Both
branches of `if` are refined, as is the right operand of `and` / `or`.

```circumscribe
def double(source: any) -> natural:
    if source satisfies natural:
        source * |2|
    else |0|

def big(source: any) -> boolean:
    source satisfies natural and source > |100|

# double(|21|) => 42
# double(|x|) => 0
# big(|500|) => true
# big(|x|) => false
```

**`match` and `switch` don't narrow their subject**, only the names they bind.
This is rejected, as `source` remains `any`:

```circumscribe
def number(source: any) -> natural:
    match natural in source: source else |0|

# number(|1|) => error: is not assignable to 'natural'
```

Bind the name instead: `match |<n: natural>| in source: n else |0|`. Likewise the
checker doesn't know when a `switch` is exhaustive; end it with a `raise`.

### Purity

A macro is *impure* if it calls `shell`, `read`, `env`, `evaluate`, or another
impure macro. An impure macro without parameters must be applied with explicit
parentheses, which makes the effect visible:

```circumscribe
def user: env(|USER_THAT_IS_UNSET|)

# user => error: Bare application of an impure macro 'user'
# |[<user()>]| => []
```

Results aren't cached. Bind one with `where` if it's needed more than once.

### Recursion

**Tail calls run in constant stack**; other nested calls are limited to a depth of
1024. Tail positions are the branches of `if`, `match` and `switch`, and the body
of `where`. A call inside a literal, an argument, or an operand of any operator
(`and` and `or` too) isn't a tail call.

```circumscribe
def zeros(n: natural) -> any:
    if n = |0|: || else |0<zeros(n - |1|)>|

def fast(n: natural, buffer: any) -> any:
    if n = |0|: buffer else fast(n - |1|, |<buffer>0|)

# length(zeros(|100|)) => 100
# length(zeros(|3000|)) => error: Encountered an extensively deep recursion chain (>=1024)
# length(fast(|3000|, ||)) => 3000
```

## 9. Best patterns

### Accumulate in a helper

The idiom of the standard library: a public macro plus a primed, tail-recursive
helper carrying a `buffer`.

```circumscribe
def repeat(source: any, n: natural) -> any:
    repeat'(source, n, ||)

def repeat'(source: any, n: natural, buffer: any) -> any:
    if n = |0|: buffer
    else repeat'(source, n - |1|, |<buffer><source>|)

# repeat(|ab|, |3|) => ababab
```

### Walk a string by character

```circumscribe
def replace(source: any, from: w, to: any) -> any:
    replace'(source, from, to, ||)

def replace'(source: any, from: w, to: any, buffer: any) -> any:
    match |<head: w><tail: any>| in source:
        if head = from:
            replace'(tail, from, to, |<buffer><to>|)
        else replace'(tail, from, to, |<buffer><head>|)
    else buffer

# replace(|a-b-c|, |-|, |::|) => a::b::c
```

### Treat a separated string as a list

There are no lists; pick a separator and peel off one item at a time.

```circumscribe
pat item: (w & !|,|)...

def fields(list: any) -> any:
    fields'(list, ||)

def fields'(list: any, buffer: any) -> any:
    match |<head: item>,<tail: any>| in list:
        fields'(tail, |<buffer>int <head>; |)
    else |<buffer>int <list>;|

# fields(|x,y,z|) => int x; int y; int z;
```

### Describe data with patterns and unpack it with grammars

```circumscribe
pat integer: |(| * natural * |-| * natural * |)|

def iadd(n: integer, m: integer) -> integer:
    match |(<a: natural>-<b: natural>)| in n:
        match |(<c: natural>-<d: natural>)| in m:
            |(<a + c>-<b + d>)|
        else ...
    else ...

def ...: raise |unreachable|

# iadd(|(1-2)|, |(3-4)|) => (4-6)
# iadd(|1|, |2|) => error: is not assignable to 'integer'
```

`...` is **not** built in. It's a valid identifier, being made of dots, and has to
be defined as above. `example/(iii) integer.circumscribe` uses it without doing so,
and therefore doesn't load on its own.

### Trim or strip by forcing backtracking

Demand something specific at the edge, so the greedy segment has to stop there:

```circumscribe
def strip(source: any) -> any:
    match |<s...><head: any><tail: w & !s><s...>| in source:
        |<head><tail>|
    else ||

# |[<strip(|  a b  |)>]| => [a b]
```

### Pass "functions" as source

`evaluate` runs a string in the global scope. Supply arguments through `where` and
**always `escape` them**:

```circumscribe
def apply(expression: any, it: any) -> any:
    evaluate(|(<expression>) where it: <escape(it)>|)

# apply(|uppercase(it)|, |a\|b|) => A|B
```

It bypasses static checking and makes its callers impure, so use it sparingly.

### In short

- Annotate parameters as narrowly as you can, and annotate public return patterns.
- Prefer `match` with bound names to `head` / `tail` / `contains` juggling.
- Parenthesize each comparison in a compound condition.
- Bind compound arguments with `where` rather than nesting them.
- Use `cescape` for C-like string literals, `escape` for circumscribe ones.
- Never interpolate untrusted text into `shell(...)`: it's run by `sh -c`, and
  neither `escape` nor `cescape` quotes for a shell.

## 10. Quirks

Surprising, yet consistent with the implementation. Those covered above: `or` and
`not` ([5](#5-expressions)), `\` and `!` ([6](#6-patterns)), `\u`
([3](#3-lexical-structure)), and `match` not narrowing ([8](#8-static-checking)).

**Call arguments inherit the surrounding precedence.** To the right of an operator,
arguments can't contain an operator that binds looser. Parenthesize the call, the
argument, or reorder:

```circumscribe
|2| * ord(chr(|60| + |5|))          => error: Expected ')'
|2| * ord(chr((|60| + |5|)))        => 130
|2| * (ord(chr(|60| + |5|)))        => 130
ord(chr(|60| + |5|)) * |2|          => 130
```

Most often this bites in non-tail recursion, `|1| + f(n - |1|)`, and after `not`.

**No whitespace before the `)` of a grouping.** Calls and patterns do allow it.

```circumscribe
( |1| + |2|)         => 3
(|1| + |2| )         => error: Expected ')'
length(|abc| )       => 3
```

**`<` and `>` need parentheses within an interpolation**, since `>` closes it.
This extends to call arguments there.

```circumscribe
|<|1| < |2|>|        => error: Expected '>'
|<(|1| < |2|)>|      => true
```

**`evaluate` on the command line ignores trailing input.** It reads one expression
and drops the rest, which can hide a typo:

```circumscribe
|a| oops (((         => a
```

**User definitions override the standard library from within.** Library macros look
names up in your global scope, so redefining `length` changes `meaningful`, and
redefining `natural` can stop the library from compiling at all. Prefix your names.

```circumscribe
def length(source: any) -> natural: |0|

# meaningful(|abc|) => false
```

## 11. Known bugs

Defects in 0.6.3, with workarounds.

| Trigger | Effect | Workaround |
|---|---|---|
| `any * p`, or any complement followed by `*` | the complement stops at the first point it could; `any` matches only the empty string | use `w...` in place of `any` |
| `a / \|0\|` | crashes with a Go panic | test the divisor first |
| `\|0\| / a` | reports "Division by zero"; the *dividend* is tested | test for a zero dividend |
| `if a = b: ... else ...` with a non-literal `b` | wrong narrowing in `else`, see below | don't rely on it |
| unknown or invalid pattern after `satisfies` | crashes instead of reporting an error | check the spelling; name it with `pat` |
| `pat a.b: ...` | can be defined but not referenced | no dots in pattern names |
| a file ending amid a token, e.g. `x satisfies w.` | crashes | end files with a newline |
| invalid UTF-8 in a circumscribed file | never terminates, memory grows | substitute UTF-8 text only |
| `<Makefile>` in directory mode | writes `Makefile.` with a trailing dot | substitute the file alone with `-o` |

**Concatenation after a complement.** Grammars match properly, as their segments
are run separately, but `satisfies`, annotations and *inferred* patterns are
affected:

```circumscribe
|abc!| satisfies any * |!|                      => false
|abc!| satisfies w... * |!|                     => true
match |<any>!| in |abc!|: |true| else |false|   => true
```

The README's `who(greeting: |Hello| * any * |!|)` thus rejects `|Hello, Marie!|`.
Write `|Hello| * w... * |!|`.

**Unsound narrowing on `=`.** In the `else` branch, `a` is assumed to lie outside
the entire *pattern* of `b`, rather than to differ from its value. If `b` is `any`,
nothing remains, and the checker will accept `a` as anything:

```circumscribe
def wrong(a: any, b: any) -> natural:
    if a = b: |0| else a

# wrong(|x|, |y|) => x
```

Comparisons with a literal, `if a = |x|`, are sound.

## 12. Standard library

Impure macros are marked with †.

| Macro | Returns | Description |
|---|---|---|
| `lt`, `gt`, `bar` | | `<`, `>`, `\|` |
| `ord(w)` | `natural` | code point of a character |
| `chr(point)` | `w` | character of a code point |
| `head(source)` | `w + e` | first character, or nothing |
| `tail(source)` | `any` | everything but the first character |
| `trim(source)` | `any` | without surrounding whitespace |
| `length(source)` | `natural` | number of code points |
| `reverse(source)` | `any` | reversed by code point |
| `lowercase(source)`, `uppercase(source)` | `any` | change of case |
| `contains(source, snippet)` | `boolean` | substring test |
| `meaningful(source)` | `boolean` | whether non-empty |
| `either(a, b)` | `any` | `a` if non-empty, otherwise `b`; evaluates both |
| `cescape(source)` | inferred | quoted, escaped C-style string |
| `escape(source)` | inferred | circumscribe literal, bars included |
| `shell(expression)` † | `any` | stdout of `sh -c`, without trailing newlines; raises stderr on failure |
| `read(path)` † | `any` | file content, relative to the working directory |
| `env(name)` † | `any` | environment variable, or nothing if unset |
| `evaluate(expression)` † | `any` | evaluates source in the global scope |

```circumscribe
either(env(|SURELY_UNSET|), |default|)    => default
length(|héé|)                             => 3
cescape(|say "hi"|)                       => "say \"hi\""
shell(|printf 'a\\n\\n'|)                 => a
```

The primed counterparts (`length'` and so on) are intrinsics; don't call them.

## 13. Command line

| Command | Description |
|---|---|
| `substitute <path>` | substitute a file (to stdout) or a directory, recursively |
| `evaluate <expression>` | print the value of an expression |
| `infer <macro>` | print a macro's parameter and return patterns |
| `init` | create `.circumscribe`; `-e` for an empty one, `-f` to overwrite |
| `version`, `help` | |

| Flag | Applies to | Description |
|---|---|---|
| `-c`, `--context <path>` | `substitute`, `evaluate`, `infer` | context file in place of `.circumscribe`; repeatable |
| `-std`, `-awk`, `--standard` | the same | standard library only; **`-c` is then ignored** |
| `-o`, `--output <path>` | `substitute` | output file or directory |
| `-m`, `--mirror` | `substitute` | with `-o`, also copy the other files |
| `-s`, `--silent` | `substitute` | don't report progress |

- Without `-o`, a directory is substituted **in place**: `main.c` is written next
  to `<main>.c`, overwriting an existing file without asking.
- Only file names are circumscribed. Directory names are kept as they are.
- `--mirror` copies hidden files too, `.circumscribe` and `.git` included.
- Quote names and expressions in a shell: `circumscribe substitute '<main>.c'`.
- The standard library is loaded from the directory of the binary, or from
  `CIRCUMSCRIBE_ROOT` if set.

## 14. Syntax summary

Approximate; precedence is given in sections [5](#operators) and [6](#6-patterns).

```ebnf
context    = { macro | pattern-def } ;
macro      = "def" ident [ "(" [ param { "," param } ] ")" ] [ "->" pattern ] ":" expr ;
param      = ident [ ":" pattern ] ;
pattern-def = "pat" ident ":" pattern ;

expr       = literal | ident [ "(" [ expr { "," expr } ] ")" ] | "(" expr ")"
           | "if" expr ":" expr "else" expr
           | "match" grammar "in" expr ":" expr "else" expr
           | "switch" expr ":" case { case } "else" expr
           | "raise" expr | "not" expr
           | expr ( "*" | "/" | "+" | "-" | "<" | ">" | "=" | "and" | "or" ) expr
           | expr "satisfies" pattern
           | expr "where" ident ":" expr { "," ident ":" expr } ;
case       = "case" grammar ":" expr ;
literal    = "|" { char | escape | "<" expr ">" } "|" ;

grammar    = "|" { char | escape | "<" [ ident ":" ] pattern ">" } "|" | pattern ;

pattern    = plain | plain "-" plain | ident | "(" pattern ")" | "!" pattern
           | pattern ( "..." | "?" )
           | pattern ( "&" | "*" | "+" | "\" ) pattern ;
plain      = "|" { char | escape } "|" ;

ident      = ( letter | "'" | "_" | "." ) { letter | "'" | "_" | "." } ;
```
