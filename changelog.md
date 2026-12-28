# circumscribe 0.6.6
> December 28, 2026

Resolve a bug with an inverted purity
check on some implications and
introduce the 'status' command. 

- The 'status' subcommand is a way to
  determine whether your context files
  contain any errors before you perform
  any work.

# circumscribe 0.6.5
> December 28, 2026

Resolve an unwanted fallthrough
in the codebase, leading to 
context files not being loaded.

# circumscribe 0.6.4
> December 28, 2026

Resolve a handful of bugs in the codebase,
leading to a better overall experience.

- Revert the introduction of dots in
  identifiers due to their conflict
  with the ellipsis operator.

- Type narrowing now only works against
  a literal, resolving a bunch of related
  bugs.

- The standard library is now loaded
  together with userspace code; you
  may no longer shadow crucial patterns.

# circumscribe 0.6.3
> December 28, 2026

Resolve a crucial pattern bug.

# circumscribe 0.6.2
> December 27, 2026

Substitution of files w/o an extension
no longer produces a trailing dot.

# circumscribe 0.6.1
> December 27, 2026

Alter the standard library compilation
and correct the 'length()' macro.

- The standard 'length()' macro now
  properly counts UTF-8 characters 
  instead of bytes.

- The standard library is now compiled
  upon being loaded separately from
  user files, then recompiled again.

- Fix the '@since' annotation of the
  standard 'bar' macro.

# circumscribe 0.6.0
> December 27, 2026

Rewrite the inner architecture for
better tail call optimization,
improve on the standard library
and rethink the syntax.

- The 'with' expression was replaced with
  a postfix 'where' expression, similar to
  other functional languages. The syntax is
  as follows:

  (body) where var1: (expr1), var2: (expr2), ...

- The 'default' branch in switch expressions
  is now called 'else' to align with all
  other expressions in the language. We propose
  the following syntax for formatting switch
  expressions with an 'else' clause:

  switch (expr):
      case (grammar1): (branch1) 
      case (grammar2): (branch2)
      case (grammar3): (branch3)
  else (body)

  With the 'else' branch being indented
  identically to the 'switch' keyword.

- Introduce the standard 'evaluate()'
  function that evaluates the given expression
  in the root environment.

- A literal dot may now appear as part of
  an identifier, allowing for namespacing
  of macros and patterns.

- Introduce the postfix '(expr)?' operator
  in pattern expressions as sugar for
  typing '(expr) + e'.

- The '-c' flag no longer supports URLs:
  The request takes too much time to
  complete, making the usage inadequate.

- Resolved some notable bugs with infer.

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

