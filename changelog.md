# circumscribe 0.5.1
> December 18, 2026

Resolve a crucial bug with an
improper environment resolution
on macro complication.

# circumscribe 0.5.0
> December 18, 2026

Introduce the 'shell' standard macro
and HTTP context files.

- The '-c' flag may now accept an http(s)
  URL, in which case the contents of the
  URL are fetched and loaded.

- The 'shell' standard macro executes
  an arbitrary shell command.

- The "sequence"-related macros were
  removed, since they felt too niche
  to deserve their place in the stdlib.

# circumscribe 0.4.3
> November 28, 2026

Introduce comments in circumscribed files and
report the progress of 'circumscribe substitute'.
Fix the installation process on MacOS.

- Circumscribed files may now contain inline
  comments in the form of '<#...>'

- The '--no-newline' flag is now the standard behavior,
  the flag was hence removed.

- The '--silent' flag, aliased '-s' was introduced as an
  option to not report the substitution progress.

# circumscribe 0.4.2
> November 22, 2026

Resolve issues with product patterns and complete
the ussage message with circumscribe infer, introduce
the '--standard' flag.

- The standard flag, aliased '-std' or '-awk', forces
  circumscribe to only load the standard library, not
  requiring '.circumscribe' to exist:

  ```bash
  circumscribe evaluate -awk 'length(|abc|) * |5|'
  ```

# circumscribe 0.4.1
> November 22, 2026

Resolve issues with unnamed patterns within a grammar
and alter the standard seqhead and -tail implementation.

# circumscribe 0.4.0
> November 22, 2026

Introduce general TCO, and enhance the standard
library with list primitives.

- Tail-recursive functions may now recurse idefinitely,
  others are still limited by the recursion limit.

- Introduce seqhead and seqtail to the standard library,
  alongside separator aliases for some list support.

# circumscribe 0.3.0
> November 21, 2026

Adjusted 'circumscribe.py' to use 'CIRCUMSCRIBE_ROOT' instead
of a command-line argument, changed the syntax for pattern
subtraction, and colored the gutter in diagnostics.

- The pattern difference syntax was changed from 'a - b'
  to 'a \ b' in order to complement the previous change
  of intervals.

# circumscribe 0.2.0
> November 21, 2026

Overhauled 'circumscribe infer' and enhance error messages
across the codebase.

- The 'circumscribe infer' subcommand now accepts a function
  by an identifier, instead of a general expression, and reports
  its parameters, return pattern, and purity.

- The pattern pretty-printing was enhanced as a result of
  'circumscribe infer' changes. Patterns now only use parentheses
  when necessary, and a redundant 'e' no longer appears in snippet
  product patterns.

- The ':' interval operator was reverted back to '-', due to its
  previously unnoticed conflict with the body of a macro.

# circumscribe 0.1.1
> November 21, 2026

Resolved the issue with incorrectly outputting the machines
on a pattern mismatch instead of the respective patterns.

# circumscribe 0.1.0
> November 21, 2026

The initial, installable version of circumscribe. It's hard to keep
track of everything that was added up to this point, so we'll mark
0.1.0 as the origin, with virtually to no changes.

- The 'circumscribe.py' script should ease the installation process.
  Though, frankly, I have very little experience with both installation
  and Python, so changes will very likely follow.

- The 'circumscribe.tex' manual isn't yet complete! It contains some
  helpful information, but doesn't cover the whole language. Please
  refer to the implementation for now!

