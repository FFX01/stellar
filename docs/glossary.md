# Stellar glossary

Term definitions for users and agents. The language spec (docs/language-spec.md)
is the authority. This file gives one short definition per term and links to
the section that defines it.

Keep entries in alphabetical order. Keep each definition to one or two
sentences.

## B

**binding** — A name and the value it points to in a scope. A `var` binding
can be rebound. A parameter, a package-level constant, a `for` binding,
an `as` binding, and the error binding of `try` cannot (spec §5.1, §8.3).

## C

**constant** — A package-level `var`. The compiler computes its value at
compile time. Nothing can rebind it (spec §4.6).

## R

**rebind** — To point a name at a different value with an assignment. A
rebind changes no value itself (spec §5.1).

## S

**scope** — A region of the source where a name is visible. A name is
declared one time in each scope (spec §2.2, §4.4).