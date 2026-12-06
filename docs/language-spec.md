# The Stellar Language Specification

> This is the reference for the Stellar language: its syntax, its type system, and its
> rules for values and bindings. It describes the language as decided on branch
> `main` as of 2026-12-02.
>
> **Authority.** Where this document disagrees with `docs/design.md` or
> `docs/value-semantics.md`, this document wins. Those two files are kept as the record of
> how each decision was reached.
>
> **How to read the markers.** Every rule that isn't settled is marked.
>
> | Marker | Meaning |
> |---|---|
> | *(no marker)* | Decided. |
> | **[provisional]** | Used in the reference programs, but not formally agreed. |
> | **[open]** | An unresolved question. Don't rely on the current wording. |
> | **[not implemented]** | Decided, but the lexer, the parser, or the checker does not implement it yet (§15). |
>
> Source files use the extension `.solr`. Reference programs live in `reference_programs/`.

## Contents
1. [Principles](#1-principles)
2. [Lexical structure](#2-lexical-structure)
3. [Types](#3-types)
4. [Declarations](#4-declarations)
5. [Values and bindings](#5-values-and-bindings)
6. [Expressions](#6-expressions)
7. [Statements](#7-statements)
8. [Errors and absence](#8-errors-and-absence)
9. [Operators and conversions](#9-operators-and-conversions)
10. [Built-in functions and methods](#10-built-in-functions-and-methods)
11. [Modules and visibility](#11-modules-and-visibility)
12. [Concurrency](#12-concurrency)
13. [Complete grammar](#13-complete-grammar)
14. [Example programs](#14-example-programs)
15. [Implementation status](#15-implementation-status)
16. [Open questions](#16-open-questions)
17. [To do: planned features](#17-to-do-planned-features)

---

## 1. Principles

- **General purpose and garbage collected.** There is no manual memory management.
- **Values are immutable.** Assigning, passing, or storing a value gives the receiver its
  own value. Nobody can change a value somebody else holds.
- **No mutation.** No value is ever changed in place. A variable can be rebound to a new
  value inside the function that declares it. That is the only kind of change.
- **No null, no exceptions.** A value that might be missing is a `Maybe`. An operation that
  might fail returns a `Result`. The language panics only on programmer errors (`must`,
  out-of-range indexing).
- **No implicit conversions.** `1 + 1.0` is a compile error.
- **Visible change.** Each change of a variable is an assignment with the variable name on
  the left: `x = e;` or `x += e;`. Functions and methods never change their arguments.
- **Structural interfaces.** A type satisfies an interface by having its methods. The
  signature of each method must match the signature in the interface (§3.7).
- **Phases.** Lexer → parser → AST → HIR → compiler. The parser builds the AST, which
  records what was written. The HIR phase (`internal/hir`) resolves names and types and
  enforces the rules in this document. In this document, "the checker" is the HIR phase.

---

## 2. Lexical structure

### 2.1 Source text and comments
- A source file is UTF-8 text **[not implemented]**. Version 1.0 of Stellar will read
  source files as UTF-8. Identifiers and keywords are ASCII.
- Now: the lexer reads bytes, so non-ASCII characters are only safe inside strings and
  comments. A byte above 127 outside a string or comment gives one error token per byte, and
  columns count bytes.
- A comment starts with `//` and ends at the end of the line. There are no block comments.
- Whitespace (space, tab, newline) separates tokens and is otherwise insignificant. Line
  breaks do **not** end a statement (see §7.1).

### 2.2 Identifiers
An identifier starts with an ASCII letter or `_`, followed by letters, digits, or `_`.
`_` alone is an identifier, used by convention for "ignore this".

Built-in type names such as `int`, `str`, `bool`, `float`, and `void` are **not keywords**.
They are ordinary identifiers that the checker resolves in type position. **Built-in names
can't be redeclared or shadowed anywhere**: not as a type, function, variable, parameter, or
loop binding. This covers the built-in types, `Error`, and the built-in functions (`len`).
Struct fields and enum variants aren't declarations in a scope, so a field may be named `str`.

Naming convention **[provisional]**: built-in primitive types are lower case (`int`, `str`).
Every other type, built-in or user-defined, is `PascalCase` (`Result`, `Maybe`, `Error`,
`Todo`).

### 2.3 Keywords
```
if  else  switch  for  in  as  break  continue  return
var  fn  type  impl  struct  enum  interface  pub  import
try  must  and  or  true  false  Ok  Err  Some  None
```
`Ok` and `Err` are keywords because they are constructors of the built-in `Result` type, and
`Some` and `None` because they are constructors of `Maybe`.
**[provisional]** `actor` is planned as a keyword for concurrency (§12). Today it is an ordinary
identifier, so a program can use it as a name.

### 2.4 Literals
| Literal | Examples | Notes |
|---|---|---|
| Integer | `0`, `42` | Decimal digits only. Other bases and `_` separators are planned (§17). |
| Float | `1.5`, `0.25` | Digits, `.`, digits. `1.` and `.5` are errors. |
| String | `"hello"` | On one line. The lexer decodes escape sequences, so the token holds the decoded text: `\n`, `\r`, `\t`, `\"`, `\\`. The full escape set is that of Go string literals **[provisional]**. An invalid escape, or a string that isn't closed on its line, is a lexer error. |
| Bool | `true`, `false` | |
| Sequence | `[1, 2, 3]`, `[]` | Type comes from context or from its elements (§3.3). |
| Map | `["a": 1]`, `[:]` | **[open]** (a `Map` type is not specified yet). |
| Tuple | `#(1, "a")`, `#()` | Fixed size. The elements can have different types (§3.6). |

String interpolation and format strings are **[open]**.

### 2.5 Operators and punctuation
```
+  -  *  /  %                    arithmetic
==  !=  <  <=  >  >=            comparison
and  or  !                      logical
=  +=  -=  *=  /=  %=           assignment
.  ::  :  ,  ;                  member, module path, slice/annotation, separators
->  =>  >>                      return type, switch arm, yield
|  ( )  [ ]  { }                try-binding, grouping
...                              spread
#(                               start of a tuple literal (§3.6)
?                                Maybe suffix in types (`T?`)
```
`!` is logical not as a prefix and the result suffix in types (`T!`). `:` is a type
annotation in declarations, and a range inside `[ ]` (§6.7).

**Maximal munch.** The lexer always takes the longest token. So `int!=Ok(1)`, with no space,
lexes as `int`, `!=`, `Ok(1)`, not as `int`, `!`, `=`. The parser resolves this by context:
after a type, no rule accepts `!=`, so it reads the token as `!` followed by `=`.
Writing `int! = Ok(1)` works too. `T?` has no such problem, because
`?` is not part of any longer token.

---

## 3. Types

### 3.1 Built-in types
| Type | Values | Zero value |
|---|---|---|
| `int` | whole numbers, 64-bit where the platform supports it, otherwise 32-bit | `0` |
| `float` | 64-bit floating point | `0.0` |
| `str` | immutable text | `""` |
| `bool` | `true`, `false` | `false` |
| `void` | the unit type: "nothing". The return type of a function with no `-> T`. Not a null: no other type can hold it. | — |
| `[]T` | slice of `T`, variable length | the empty slice |
| `Result[T]` / `T!` | success with a `T`, or an error | none |
| `Maybe[T]` / `T?` | `Some(x)` or `None()` | `None()` |
| `fn(A, B) -> R` | function | none |
| `Error` | built-in struct for error values, with one field `msg: str` | none |

There are no sized integers or floats. A program that needs another width builds it.

**`void` can't be stored or passed.** A `void` value may only be returned from a `void`
function (§4.2), used as a statement (`print("hi");`), or yielded from a block whose value is
discarded. Everything else is an error: `var x = print("hi");`, `x = print("hi");`,
`f(print("hi"))`, a `void` struct field or parameter, and an `if` without `else` used as a
value (§6.9). `void` as a type argument (`Result[void]`, `void!`) is allowed.

### 3.2 Named types
A type is introduced with `type`. After the name, one of four forms is allowed. A named type
can't have type parameters (§3.8).

```solr
type Point struct { pub x: int, pub y: int }          // a record
type Dir enum { North, South, East, West }            // enum (a tagged union)
type Named interface { fn name(self) -> str }         // interface
type Handler = fn(int) -> bool;                       // alias
```

There is no "new distinct type" form: `type UserID int` is an error. An alias (`=`) names the
same type. Type names are `PascalCase` **[provisional]**.

### 3.3 Slices
`[]T` is a growable sequence. Operations are in §10. A sequence literal `[a, b, c]` has the
type `[]T` where `T` is the type of its elements, or the declared type if there is one.
`[]` needs an expected type: `var xs: []int = [];`.

Fixed-length arrays `[N]T` are **[not implemented]**. Their length is an integer literal
and is part of the type. They are **[provisional]**.

### 3.4 Structs
A struct is a record of named fields.
```solr
type Todo struct {
    pub id: int,
    pub title: str,
    status: Status        // private field
}
```
- Fields are separated by commas. A trailing comma is allowed.
- `pub` makes a field visible outside the module (§11).
- **Construction** uses the type name as a function, with **named** arguments:
  `Todo(id=1, title="x", status=Status.Open)`. Positional arguments are an error.
- **A constructor is not a value.** The type name can only be called: `Todo` alone can't be
  passed as an argument, stored in a variable, or returned. To pass construction as a
  function, write a closure: `fn(i: int) -> Todo: Todo(id=i)`.
- **Omitted fields [working]:** a field of primitive or container type may be omitted and takes
  its zero value. A `Maybe` field may be omitted and is `None()`. A field of any other type
  must be given. Per-field defaults may be added later.
- **Updated copies:** `todo.with(title="y")` returns a copy with the listed fields replaced.
  Use `with` for all updates.
- **Struct spread [open]:** `Todo(...todo, title="y")` is not implemented, and it needs a
  decision. The parser accepts it, and the checker has no rule for it (§15). It can become a
  second form of update beside `with` later.
- Fields are read with `.`: `todo.title`. A field cannot be assigned: `todo.title = "y";` is
  an error. Use `with` to make an updated value (§5.3).

### 3.5 Enums
An enum is a tagged union. Each variant may carry named fields.
```solr
type Action enum {
    Add(title: str),
    Complete(id: int),
    Quit
}
```
- Variants are listed with commas, and a trailing comma is allowed.
- **Construction:** `Action.Add(title="x")`, `Action.Quit`. Fields are named, and positional
  arguments are an error.
- A variant without fields (`Action.Quit`) is a value of type `Action`, and can be used
  anywhere a value can.
- A variant with fields is a constructor, and like a struct constructor (§3.4) it is not a
  value: `Action.Add` alone can only be called (`Action.Add(title="x")`) or named as a
  `switch` arm (§6.10). `f(Action.Add)` and `var a = Action.Add;` are errors.
- A variant's fields are read through an `as` binding in a `switch` arm (§6.10). There is no
  pattern matching or destructuring.
- Comparing enum values with `==`: §9.1.
- `Result` and `Maybe` are built-in enums with special support in the checker (§8).

### 3.6 Tuples
Tuples are fixed-size and immutable. The elements can have different types.
```solr
var e = #();                       // empty
var one = #(1);                    // one element
var t: (int, str) = #(1, "hello"); // type syntax is (A, B)
var n = #(2, #(1, 2));             // nested
```
- A tuple literal starts with the `#(` token. `#` alone is a lexer error.
- In a type position, `(A, B)` is a tuple type. `()` is the empty tuple type and `(A)` is a
  tuple type with one element. Types have no grouping parentheses.
- The parser accepts tuple literals and tuple types. Type checking is **[not implemented]**.
- Element access uses a dot and an integer literal: `t.0`, `t.1`. Nested access is `t.1.0`.
  The index is always a literal, so the checker can reject an index that is out of range.
  There is no subscript access (`t[0]`) for tuples.
- After a `.`, the lexer reads digits as an `INT`, never as a float. Thus `t.0.1` lexes as
  `t . 0 . 1`.
- A tuple index is a decimal literal with no leading zeros. `t.01` is a parse error.
- Destructuring is **[open]**.

### 3.7 Interfaces
```solr
type Shape interface {
    fn area(self) -> float
    fn name(self) -> str
}
```
- An interface is a list of method signatures, with no bodies and no separators.
- **Structural:** a type satisfies an interface by having methods with these names and
  signatures. There is no `implements` declaration, and the consumer declares the interface.
- Interface methods are always public, so `pub` is not allowed on them.
- Every interface method takes `self`, written without a type (§4.3).
- **`Self`** is the type that implements the interface. It can be a parameter type or the
  result type, also inside other types (`[]Self`, `Self?`):
  ```solr
  type Comparable interface {
      fn eq(self, other: Self) -> bool
      fn lt(self, other: Self) -> bool
  }
  ```
  `Rect` satisfies `Comparable` with `fn eq(self, other: Rect) -> bool`. To check a method, the
  checker replaces `Self` with the implementing type, then compares the signatures.
- In an `impl` block, `Self` is the type of the block: in `impl Rect`, `Self` means `Rect`.
  `Self` anywhere else (a function outside `impl`, a field, a `var`) is an error.
- An interface can't have type parameters, and its methods can't have type parameters
  (§3.8).
- Whether the checker also requires `pub` on the implementing methods is **[open]**.

### 3.8 Generics
**Only functions and methods can be generic.** Type parameters are listed in square brackets
after the name:
```solr
fn first[T](xs: []T) -> T?: xs.get(0);
fn map[A, B](xs: []A, f: fn(A) -> B) -> []B { ... }
fn max[T: Comparable](a: T, b: T) -> T: if b.lt(a) { >> a; } else b;
```
- **Built-in generic types:** `[]T`, `Result[T]` (`T!`), `Maybe[T]` (`T?`), and function
  types. Maps and tuples will also be built-in generic types (§17). Only the compiler can
  declare a generic type.
- **User types can't be generic.** Structs, enums, interfaces, and aliases have no type
  parameters: `type Pair[A, B] struct { ... }` is an error. Use a tuple, or declare one
  concrete type for each element type.
- **Methods** on a concrete type can be generic (`fn mapTitles[U](self, f: fn(str) -> U) -> []U`).
  An interface method can't be generic. Thus a generic method never satisfies an interface
  method.
- **Inference:** type arguments at a call are always inferred from the arguments. There is
  no explicit-argument syntax in expressions, because `[` after an expression always means
  indexing. Each type parameter must appear in the type of at least one parameter, or the
  function can't be called.
- **Inside a generic body**, a value of type `T` can be passed, stored, and returned. It can
  also call the methods of the bound of `T`. Nothing else is allowed: `x + 1` with `x: T` is
  an error. Errors are reported at the declaration, not at each call.
- **Bounds:** `[T: Comparable]` means that `T` must satisfy the interface `Comparable`. The
  bound is an interface **[provisional]**. Several bounds on one parameter are **[open]**.
- **Compilation:** each set of type arguments gets its own compiled copy of the function
  (monomorphization). A recursive generic function that needs an endless number of copies
  (`fn f[T](x: T) -> int: f([x]);`) is an error.
- Checking generic code is **[not implemented]** (§15.2).

### 3.9 Function types
`fn(int, str) -> bool` is the type of a function taking an `int` and a `str` and returning a
`bool`. Parameter names are optional in a function type, and ignored when types are compared.
A function with no `-> T` returns `void`. Functions are first-class: they can be passed,
stored, and returned.

### 3.10 Type equality
Two types are the same type when:
- both are the same built-in type;
- both are slices, results, or maybes of the same element type;
- both are function types with the same parameter types and return type;
- both are the **same declaration** (a struct, enum, or interface is identified by its
  declaration, not by its shape).

---

## 4. Declarations

### 4.1 Top level
A file is a sequence of: `import`, `fn`, `type`, `impl`, and `var`. `pub` may prefix `fn`,
`type`, and `var`. Declaration order doesn't matter at the top level: a function can call one
defined below it, and a type can refer to one defined below it. The exception is a constant
that refers to another constant, which must come after it (§4.6).

Nothing else is allowed at the top level: an assignment, a rebinding, or any other statement
there is an error. A top-level `var` is a compile-time constant (§4.6).

### 4.2 Functions
```solr
fn pick[T](a: T, b: T, first: bool) -> T {
    if first { return a; }
    return b;
}
pub fn inc(x: int) -> int: x + 1;       // expression body
```
- **Parameter types are required**, and so is the return type unless the function returns
  `void`. The parser accepts the omission, and the checker reports it.
- A function whose return type isn't `void` must return a value on every path. A block body
  that can reach its closing `}` is a "missing return" error. A `for` with no condition and no
  `break` counts as never finishing (§6.11).
- A function body is a block with `return`, or `: expression;`. An expression body means
  `{ return expression; }`, for every return type.
- `void` is a value (§3.1), so a `void` function can return one: `fn greet(): print("hi");`
  is the same as `fn greet() { return print("hi"); }`. `return 1;` in a `void` function is a
  type error.
- A function expression (a lambda) is written the same way, with no name:
  `fn(x: int) -> int: x + 1`. Its type comes from its signature.
- Parameters **cannot be rebound** (`x = ...` is an error). To work on a changed version,
  bind the new value to a local: `var y = x.with(f=v);` (§5).

### 4.3 Methods
Methods are defined in `impl` blocks:
```solr
impl Point {
    pub fn add(self, other: Point) -> Point {
        return Point(x=self.x + other.x, y=self.y + other.y);
    }
}
```
- A method's first parameter is `self`, **written without a type**: the `impl` block already
  names the receiver's type, and inside an interface it is the implementing type.
  `self: Point` is an error, and so is `self` anywhere but the first parameter of a method.
  Otherwise `self` behaves like an ordinary parameter. A method **can't change its receiver**. A method that
  "changes" a value returns a new one.
- `impl` can appear anywhere at the top level. Several `impl` blocks for one type are allowed.
- Methods follow the same terminator rule as top-level functions (§7.1). A method with a block
  body needs nothing after its `}`. A method with an expression body ends with `;`:
  ```solr
  impl Point {
      pub fn sum(self) -> int: self.x + self.y;
      pub fn origin(self) -> bool { return self.x == 0 and self.y == 0; }
  }
  ```
- The target is a concrete struct or enum, with no type arguments. `impl` on a built-in type
  (`impl []int`) is an error. The methods of built-in types come from the compiler (§10.2).
- The target must be declared in the same module. An `impl` on a foreign type, a type
  declared in another module, is an error, even when the type is `pub`.
- A method can have type parameters (§3.8). `Self` in a method means the target type (§3.7).
- A method is called with `value.method(args)`.
- Static functions (no `self`) called as `Type.fn(...)` are needed **[provisional]**.
- A method and a field with the same name on one type are an error **[provisional]**.

### 4.4 Variables
```solr
var x = 1;                  // immutable binding, type inferred
var y: float = 2.0;         // with a type annotation
x = x + 1;                  // rebinding (§5.1)
```
- An initializer is **required**. `var x: int;` is an error.
- The annotation is optional. When present, the initializer must match it.
- A name can be declared once per scope. An inner scope may shadow an outer name, except a
  built-in name (§2.2). A function's parameters and the top level of its body are one scope,
  so `fn f(x: int) { var x = 1; }` is a redeclaration.
- Names are introduced **after** their initializer, so `var x = x + 1;` refers to an outer `x`.

### 4.5 Imports
`import std::fmt;` imports a module by path. Path elements are separated by `::`. The module's
name is its last element. What a module is (a file or a directory) is **[open]**.

### 4.6 Package-level constants
```solr
var key = "somekey";
var seconds = 60 * 60;      // computed by the compiler
var divisor = 1.5;
pub var debug = true;
```
- A top-level `var` is a **constant**. The compiler computes its value and stores it in the
  binary. Functions can read it. Nothing can rebind it, and assigning to it from a function is
  an error. A `const` keyword may replace `var` here **[provisional]**.
- Its type is a primitive (`int`, `float`, `str`, `bool`) or a container of primitives.
- The initializer is built from literals, other constants, and the operators of §9.1 only,
  including `+` on `str` (concatenation). It is evaluated with the same rules as at run time,
  including floor division (§9.2).
- A constant may refer to another constant (`var day = seconds * 24;`), but this is
  discouraged. As with variables in a function body, the constant it refers to must be
  declared **above** it. A function can read any constant, wherever it is declared.
- Anything that needs evaluation at run time is an error: function calls (`env("key")`),
  struct construction (`User(name="Tim")`), enum variants (`Action.List`), and control flow
  (`if`, `switch`, `for`, blocks, `try`).
- Dividing by zero and integer overflow in an initializer are compile errors.

---

## 5. Values and bindings

This section is the core of the language.

> Every value is immutable. No operation changes a value in place. Assigning, passing, or
> storing a value gives the receiver its own value, so nobody else can change what you hold.
> A variable can be rebound to a new value inside the function that declares it. To get a
> changed value, you make a new one (`with`, a sequence spread, `append`) and bind it to a name.

### 5.1 Bindings
`var x = e;` declares a variable. Inside the function that declares it, the variable can be
**rebound**: `x = e2;` points the name at a different value. Rebinding changes no value.

| Can be rebound | Cannot be rebound |
|---|---|
| a `var` declared in the current function | a parameter (§4.2) |
| | a package-level constant (§4.6) |
| | a `for` binding (§6.11) and an `as` binding (§6.10) |
| | a variable of a parent function, from inside a closure (§5.4) |

- `x += e` (and `-=`, `*=`, `/=`, `%=`) is a rebind: it means `x = x + e`.
- The target of an assignment is always a variable name. A field (`s.f = v`) or an element
  (`xs[i] = v`) is not a valid target (§5.3).
- Blocks (`if`, `for`, `switch` arms) are **not** boundaries. Rebinding inside an inner block
  rebinds the outer variable:
  ```solr
  var s = State(todos=[]);
  for _, cmd in commands {
      s = update(s, cmd);        // rebinds the outer `s`
  }
  ```

### 5.2 Copies
- Assigning (`var b = a;`), passing (`f(a)`), storing (`State(todos=xs)`), and binding a loop
  variable (`for _, t in xs`) each give the receiver an independent value.
- This is a **semantic** rule. Values never change, so in memory they can share storage. The
  compiler can also make a new value in place of an old one when nothing else refers to the
  old one. That is an optimization, and it does not change what a program means.
- A value passed to another function (or another concurrent actor) is a snapshot. A later
  rebind by the sender does not reach it.

### 5.3 Updated values
To "change" a value, make a new value and rebind the name:
```solr
fn rename(todo: Todo, title: str) -> Todo {
    return todo.with(title=title);
}

fn bump(s: State) -> State {
    var next = s.with(count=s.count + 1);
    next = next.with(user=next.user.with(name="tommy"));   // a nested update
    return next;
}

fn grow(xs: []int) -> []int {
    var out = xs.append(4);
    out = out.replace(0, 9);
    return [...out, 5];
}
```
- `x.with(field=value, ...)` returns a copy of a struct or enum variant with the fields
  replaced (§10.3).
- Slices are updated with `append`, `prepend`, `replace` (§10.2), and spreads in sequence
  literals (`[...xs, 5]`).
- `s.f = v` and `xs[i] = v` are errors. They may become short forms of the rebinds above
  later **[open]**.

### 5.4 Closures
A function expression is its own scope. It reads its parent's variables through a **copy taken
when the closure is created**. It cannot rebind a parent's variable. This keeps a closure that
outlives its parent safe.
```solr
fn counterAdder(base: int) -> fn(int) -> int {
    return fn(n: int) -> int: base + n;     // reads a copy of `base`
}
```
Inside a closure, its own variables can be rebound as usual.

### 5.5 Methods
A method receives `self` as an immutable value. `todo.complete()` can only return a new
`Todo`. The built-in methods also return new values (§10.2). Thus a method call never changes
a variable: `xs.append(4);` alone has no effect. Write `xs = xs.append(4);`.

### 5.6 Compile errors, in summary
```solr
var limit = 10;

fn main() {
    var first = Todo(id=1, title="a", status=Status.Open);
    first.title = "b";                // error: a field cannot be assigned; use `with`
    var xs = [1, 2];
    xs[0] = 3;                        // error: an element cannot be assigned; use `replace`
    xs = xs.replace(0, 3);            // ok: rebinding
    limit = 20;                       // error: a constant cannot be rebound

    var h = fn() { xs = []; };        // error: a closure cannot rebind a parent variable
}

fn f(t: Todo) { t = t.with(title="x"); }   // error: a parameter cannot be rebound
```

### 5.7 Costs
- A function cannot change its caller's values. A helper that "changes" something returns the
  new value, and the caller rebinds: `s = update(s, msg);`.
- Shared mutable resources (a database connection, a cache) can't be values. They need a
  context parameter or a dedicated actor (§12). Package-level handles are not possible, because
  package-level values are compile-time constants (§4.6).
- Graph-shaped data (cycles, back-references) uses IDs into a collection.
- A shared mutable reference type (`ref`) may be added later **[open]**. It would be explicit
  and discouraged.

---

## 6. Expressions

Almost everything is an expression: `if`, `switch`, `for`, blocks, function literals, and `try`.

### 6.1 Precedence
From loosest to tightest binding. Binary operators associate to the left.

| Level | Operators |
|---|---|
| 1 | `or` |
| 2 | `and` |
| 3 | `==` `!=` |
| 4 | `<` `<=` `>` `>=` |
| 5 | `+` `-` |
| 6 | `*` `/` `%` |
| 7 | prefix `-` `!` `try` `must` |
| 8 | call `f(x)`, index `a[i]`, slice `a[i:j]`, member `a.b` |

`try` and `must` are prefix operators at the same level as unary `-`. So `try f() + 1` is
`(try f()) + 1`, and `must f().x` is `must (f().x)`, because call and member access bind
tighter than a prefix operator.

The `else` part of `try` is the exception: its value extends as far right as possible, so
`try f() else 0 + 1` is `try f() else (0 + 1)`.

### 6.2 Literals and names
Literals are in §2.4. An identifier names a variable, function, or type. `(e)` groups.

### 6.3 Calls
`f(a, b)`, or with names `f(x=a, y=b)`. Named arguments are required when constructing structs
and enum variants. Ordinary functions accept positional arguments, named arguments, or both:
- Positional arguments fill the parameters in order. Named arguments fill the parameter with
  that name.
- Named arguments can never come before positional arguments: for `fn add(a: int, b: int)`,
  `add(1, b=2)` is allowed and `add(a=1, 2)` is an error.
- Every parameter must be given exactly once. A name that isn't a parameter, or a parameter
  given twice (`add(1, a=2)`), is an error.
A trailing comma is allowed. A call whose callee is a type is a construction (§3.4) or a
conversion (§9.3).

### 6.4 Member access
`a.b` reads a field, calls a method (`a.b(x)`), or picks an enum variant (`Action.Quit`).
Calling a function stored in a field is written the same way as calling a method **[open]**.

### 6.5 Unary operators
`-x` negates an `int` or `float`. `!b` negates a `bool`.

### 6.6 Binary operators
Typing rules are in §9.

### 6.7 Indexing and slicing
- `xs[i]` reads an element. An out-of-range index **panics**. `xs.get(i)` returns `T?`:
  `None()` when the index is out of range. Maps will follow the same rule: `m[k]` panics for a
  missing key, and `m.get(k)` returns a `Maybe`.
- `xs[a:b]`, `xs[:b]`, `xs[a:]` take a sub-sequence, and also work on `str`.
  The result is a value, as always. An implementation may share storage with the original.
- An element cannot be assigned: `xs[i] = v;` is an error. Use `xs.replace(i, v)` (§10.2).
- Indexing a `str` gives a one-character `str`.

### 6.8 Blocks and yield
A block `{ ... }` is an expression. It has its own scope. Its value is what a `>>` statement
inside it yields:
```solr
var label = {
    var n = len(items);
    >> "count: " + str(n);
};
```
- `>>` yields the value of the **innermost** enclosing block. In `if c { >> x; }` used as a
  statement, `x` is discarded, and does not leave the outer block. This is easy to get wrong.
- A block with no `>>` has the type `void`.
- `return` leaves the enclosing **function**, not the block.
- `>>` is only valid inside a block that is used as a value (an `if`, `switch`, or `try`
  branch, or a bare block). A `>>` directly in a function body is an error: use `return`.

### 6.9 `if`
```solr
if n > 0 { log.print("positive"); } else if n < 0 { log.print("negative"); } else { log.print("zero"); }
var sign = if n < 0 { >> -1; } else { >> 1; };
```
- The condition must be a `bool`. It isn't parenthesized.
- The `then` part is always a braced block. The `else` part may be a block, another `if`, or
  any expression.
- **As a value**, both branches must have the same type. A branch that diverges (`return`, or
  `break`/`continue` aimed at a loop outside the `if`) takes the other branch's type. Without
  `else`, the type is `void`, so the `if` can't be stored or passed (§3.1).
- **As a statement**, the type is `void` and the branch types aren't compared, because their
  values are discarded.

### 6.10 `switch`
`switch` selects by comparing values. It doesn't destructure, and it isn't pattern matching.
```solr
var name = switch dir {
    Dir.North => "n",
    Dir.South => "s",
    _ => "other"
};

var text = switch action {
    Action.Add as a => "add " + a.title,   // `a` is the subject, typed as `Action.Add`
    Action.Complete as c => "complete " + str(c.id),
    Action.Quit => "quit"
};

switch {                               // no subject: each case is a bool
    n < 0 => log.print("negative"),
    n == 0 => log.print("zero"),
    _ => log.print("positive")
}
```
- **Arms** are `case [as name] => value`, separated by commas. A trailing comma is allowed.
  After an arm whose value is a block, the comma is optional.
- **The subject** is evaluated once. Its type must be `int`, `str`, `bool`, or an enum. A
  `float` subject is an error: write `switch { x == 1.0 => … }`. A struct subject is an error
  until struct equality exists (§9.1).
- **Cases, with a subject,** must be compile-time constants of the subject's type: literals,
  package-level constants (§4.6), or enum variants. For a dynamic test, use the form without a
  subject. The parser accepts any expression; the checker rejects the rest.
- **Enum cases** are written qualified (`Action.Add`, not `Add`) and match by variant only.
  The payload is ignored. A variant with fields is allowed here even though it isn't a value
  (§3.5). Type tests (`is`) are **[open]**.
- **Without a subject**, each case is a `bool` expression. Cases are evaluated in order, and
  the first true one wins.
- `_` matches anything and is the default arm. It must be last.
- **Duplicate cases** are an error.
- **Exhaustiveness** is required, as a value and as a statement. An enum subject must list
  every variant or have `_`. Every other subject, and the form without a subject, must have
  `_`. A default that does nothing is written `_ => {}`.
- **`as name`** binds the subject's value in that arm. The binding is immutable, and it is a
  copy, so assigning the subject inside the arm doesn't change it.
  - With an enum-variant case, its type is that variant, so its fields are readable
    (`a.title`). This is the only way to read a variant's fields. The subject itself is not
    narrowed: `switch action { Action.Add => action.title }` is an error.
  - With any other case, including `_`, its type is the subject's type. This names the value
    of a subject that is not a variable, such as `switch f() { _ as v => … }`.
  - `as` in a `switch` without a subject is an error: there is no subject value.
- **Scopes:** like a function's parameters (§4.2), an arm's binding and the top level of its
  block are one scope. An expression arm (`Action.Add as a => a.title`) gets a scope for its
  binding, as an expression-bodied function does.
- **As a value**, all arms must have the same type. An arm that diverges (`return`, or
  `break`/`continue` aimed at a loop outside the `switch`) takes the other arms' type. A
  `break` aimed at a loop *inside* the arm doesn't make the arm diverge.
- **As a statement**, the type is `void` and the arm types aren't compared.
- Several values per arm (`1 | 2 =>`) is **[deferred]**.

### 6.11 `for`
Three forms, all expressions:
```solr
for i, x in xs { log.print(str(i) + ": " + str(x)); }   // index and element. `_` ignores the index.
for n > 0 { n -= 1; }                                    // while
for { if done { break; } }                               // loop until `break`
```
- The index binding is required in the first form: `for _, x in xs`.
- Loop bindings are copies of the element. They are immutable.
- Like a function's parameters, the loop bindings and the top level of the loop body are one
  scope, so `for _, x in xs { var x = 1; }` is a redeclaration. The same holds for the error
  binding of `try … else |err| { }` (§8.3).
- The loop iterates over the value that the expression has when the loop starts. Rebinding
  that variable in the body does not change the iteration.
- A `for` used as a value collects each `>>` in its body into a slice (a comprehension):
  ```solr
  var ids = for _, t in todos { >> t.id; };
  ```
- A `for` with no condition and no `break` never terminates, which the checker accounts for
  when it checks that a function returns.

### 6.12 Function literals
`fn(a: int) -> int { return a + 1; }` or `fn(a: int) -> int: a + 1`. See §4.2 and §5.4.

### 6.13 `try` and `must`
See §8.

### 6.14 Constructor expressions
`Ok(x)`, `Err(e)`, `Some(x)`, `None()`. See §8.

---

## 7. Statements

### 7.1 Terminators
A `;` ends every statement and every top-level `import`, `var`, or alias. It is required even
before a closing `}`.

**Exception:** an item whose last token is `}` doesn't need one. That covers `fn`, `type`, and
`impl` declarations, `if`, `for`, `switch`, and block statements, and also a `var` or assignment
whose value ends in a block (`if ... { } else { }`, `try ... else { }`, or a function literal
with a block body). A `;` is allowed after any of these, and is ignored.
```solr
var x = 1;
if x > 0 { log.print("positive"); }                 // no `;` needed after the closing brace
var y = if x > 0 { >> 1; } else { >> 2; }           // also fine: the last token is `}`
var z = try parse(s) else { return; }               // same
var w = x + 1;                                      // needs `;`: the last token is `1`
```
Line breaks have no meaning.

### 7.2 Statement forms
| Statement | Form |
|---|---|
| Binding | `var name [: Type] = expr;` |
| Assignment (rebinding) | `name = expr;` and `name op= expr;` for `+ - * / %` |
| Return | `return;` or `return expr;` |
| Yield | `>> expr;` |
| Break, continue | `break;` `continue;` |
| Expression | `expr;` (a call, `if`, `for`, `switch`, a block, or `try`/`must` of a call) |

An assignment target is a variable declared in the current function (§5.1). `x op= e` means
`x = x op e`. A field (`s.f = v`) or an element (`xs[i] = v`) is not a valid target.

**Unreachable code is an error.** A statement that never falls through to the next one ends
its block, and any statement after it in the same block is reported as unreachable:
- `return`, `break`, and `continue`;
- `>>`, which leaves its own block the way `return` leaves the function (§6.8);
- an `if` or `switch` whose every branch leaves the function.

A `>>` inside a nested branch only leaves that branch, so it doesn't end the outer block:
```solr
var n = {
    if c { >> 1; } else { >> 2; }   // each `>>` leaves its branch block
    >> 3;                             // reachable: the block's value is 3
};
fn f() -> int {
    return 1;
    print("x");                       // error: unreachable code
}
```

---

## 8. Errors and absence

### 8.1 `Result`
`Result[T]`, written `T!`, is either `Ok(value)` or `Err(error)`, where `error` is an
`Error`. It is used when an operation can **fail with a reason**. `void!` is a result with no
payload: `Ok()`, `Err(e)`. A bare `Result`, with no type argument, means `Result[void]`, so
`fn save() -> Result` and `fn save() -> void!` are the same. `Maybe` always needs its type
argument.
```solr
fn parseAge(s: str) -> int! {
    if s == "" { return Err(Error(msg="empty input")); }
    return Ok(42);
}
```
`Error` is a built-in struct with one field:
```solr
type Error struct { pub msg: str }
```
`Error(msg="message")` creates an error. As for each struct, the argument must have its name
(§3.4). `Error` is not an interface. A user type cannot be an `Error`. Thus a `switch` on a
`Result` can be exhaustive without a default arm. A program does not need type switches or
error kinds. The compiler can attach more built-in methods to `Error`.

### 8.2 `Maybe`
`Maybe[T]`, written `T?`, is either `Some(value)` or `None()`. It is used when a value may
**legitimately be absent**:
```solr
type Profile struct {
    pub name: str,
    pub email: str?              // may be absent. Defaults to None().
}
```
Which absences are `Maybe` and which are `Result` is **[open]**. A lookup that can miss
(`xs.get(i)`, and later `m.get(k)`) returns a `Maybe`.

### 8.3 `try`
`try e` unwraps a `Result` (or `Maybe` **[provisional]**).
| Form | Meaning |
|---|---|
| `try e` | If `e` is `Ok(v)`, the value is `v`. If it is `Err`, the **enclosing function returns that `Err`** immediately. The function must return a `Result`. |
| `try e else v` | On failure, the value is `v`. |
| `try e else { ... }` | On failure, run the block. It either yields a value (`>>`) or leaves the function (`return`, `break`, `continue`). |
| `try e else \|err\| { ... }` | Same, with the error bound to `err`. |

The `else` value extends as far right as possible (§6.1).
```solr
fn loadAge(s: str) -> int! {
    var n = try parseAge(s);                       // returns the Err to the caller
    return Ok(n);
}
fn ageOrZero(s: str) -> int {
    return try parseAge(s) else 0;
}
```

### 8.4 `must`
`must e` unwraps a `Result` or `Maybe`, and **panics** if it failed. Use it where a failure
means a bug. `must` on a value that isn't a `Result` or `Maybe` is a compile error.

### 8.5 Panics
A panic stops the program with a message. They come from `must`, from indexing out of range,
and from integer division by zero. There is no recovery mechanism.

---

## 9. Operators and conversions

### 9.1 Typing rules
Operand types must be the same. There is no implicit conversion.

| Operators | Operands | Result |
|---|---|---|
| `+ - *` | `int, int` or `float, float` | the same type |
| `/` | `int, int` | `int`, **floor division** |
| `/` | `float, float` | `float` |
| `%` | `int, int` | `int` |
| `+` | `str, str` | `str` (concatenation) |
| `== !=` | two values of the **same type** | `bool` |
| `< <= > >=` | `int`, `float`, or `str` pairs | `bool` |
| `and or` | `bool, bool` | `bool` |
| unary `-` | `int` or `float` | the same type |
| unary `!` | `bool` | `bool` |

- `1 + 1.0` and `7.0 / 2` are errors. Write `7.0 / 2.0`.
- `==` between different types is a **compile error**, not `false`.
- **Enums:** `==` and `!=` compare variants, and are allowed only where that is the whole
  value: when no variant of the enum has fields (`d1 == d2` on a `Dir`), or when one side is a
  variant without fields (`a == Action.Quit`). Any other enum comparison is an error, including
  `a == b` on two `Action`s and `a == Action.Add`: use `switch` (§6.10).
- **Structs:** `==` and the ordering operators are errors. **[planned]** A type will support
  them by implementing a built-in `Comparable` interface (`eq`, `lt`, `gt`). The same will
  apply to enums with payloads. This depends on built-in interfaces (§3.7).
- The order of `str` values (bytes or code points) is **[open]**.

### 9.2 Division and remainder
`int / int` rounds toward negative infinity: `7 / 2 == 3` and `-7 / 2 == -4`.
`%` on `int`s takes the sign of the divisor, so `a / b * b + a % b == a`. Dividing by zero is a
panic.

### 9.3 Conversions
`int(x)`, `float(x)`, and `str(x)` are the built-in conversion functions, and the only way to
combine different numeric types. The checker knows the argument's type, so each conversion is
chosen at compile time.
```solr
var ratio = float(3) / 2.0;
var label = "n=" + str(3);
```
What each conversion accepts and how it fails (for example `int(3.7)`, `int("42")`, `str(true)`)
is **[open]**.

---

## 10. Built-in functions and methods

The standard library isn't specified yet. This section lists what the reference programs use.
All of it is **[provisional]**.

### 10.1 Functions
| Name | Meaning |
|---|---|
| `len(x)` | length of a slice or `str`, as `int` |
| `int(x)`, `float(x)`, `str(x)` | conversions (§9.3) |
| `Error(msg=m)` | creates an error (§8.1) |

### 10.2 Slice and string methods
Every method returns a new value. No method changes its receiver.

| Method | Meaning |
|---|---|
| `xs.append(x)` | new slice with `x` added at the end |
| `xs.prepend(x)` | new slice with `x` added at the front |
| `xs.replace(i, x)` | new slice with element `i` replaced by `x`. An out-of-range index panics. |
| `xs.get(i)` | `T?`: the element, or `None()` if the index is out of range |
| `xs.contains(x)` | `bool` |
| `xs.find(f)` | `T?`: the first element for which `f` is true **[open]** |
| `s.get(i)` | `str?` for a `str` |

Sorting is **[not implemented]**. It will probably take a comparison function
`fn(a: T, b: T) -> int`. Removing an element (`pop`) is **[open]**.

### 10.3 Structs
`x.with(field=value, ...)` returns a copy with the fields replaced. It is built in for every
struct and enum variant. Its arguments are checked against the field names and types.

### 10.4 Modules
`std::fmt`, `std::log`, `std::errors`, and `std::io` appear in the reference programs. Their
contents are **[open]**.

---

## 11. Modules and visibility

- Everything is private to its module unless it is marked `pub`.
- `pub` applies to: top-level `fn`, `type`, and `var`; methods in an `impl`; and struct fields.
- Interface methods are always public.
- Whether enum variants share their type's visibility, and whether a module is a file or a
  directory, are **[open]**.

---

## 12. Concurrency

**[open]**. The direction:
- Concurrency is done with **actors**, declared with `actor fn` **[provisional]**.
- Everything an actor receives is an immutable value, so there are no data races. An actor that
  wants a changed value makes a new one, then returns it or sends a message.
- Shared mutable state does not exist. State that has to be shared is owned by one actor, and
  others send it messages.
- How an actor is started, how it is called, and how results come back are not decided.

---

## 13. Complete grammar

Notation: `a b` sequence; `a | b` choice; `[a]` optional; `{a}` zero or more; `'x'` a token.
Where the grammar says `list(x)`, items are separated by commas, with an optional trailing
comma. The rule for `;` is in §7.1.

```
program      = { topItem } ;
topItem      = importDecl | [ 'pub' ] ( fnDecl | typeDecl | varDecl ) | implDecl ;

importDecl   = 'import' ident { '::' ident } ';' ;
varDecl      = 'var' ident [ ':' type ] '=' expr ';' ;
fnDecl       = 'fn' ident [ typeParams ] '(' list(param) ')' [ '->' type ] ( block | ':' expr ';' ) ;
param        = ident ':' type | 'self' ;      (* `self` only first, in a method or interface *)
typeParams   = '[' list(ident [ ':' type ]) ']' ;
implDecl     = 'impl' ident '{' { [ 'pub' ] fnDecl } '}' ;

typeDecl     = 'type' ident ( '=' type ';'
                                           | 'struct' '{' list(field) '}'
                                           | 'enum' '{' list(variant) '}'
                                           | 'interface' '{' { 'fn' sig } '}' ) ;
field        = [ 'pub' ] ident ':' type ;
variant      = ident [ '(' list(field) ')' ] ;
sig          = ident '(' list(param) ')' [ '->' type ] ;

type         = typeAtom [ '!' | '?' ] ;
typeAtom     = ident { '.' ident } [ '[' list(type) ']' ]
             | '[' ']' typeAtom
             | 'fn' '(' list([ ident ':' ] type) ')' [ '->' type ]
             | '(' list(type) ')' ;                  (* a tuple type *)

block        = '{' { stmt } '}' ;
stmt         = 'var' ident [ ':' type ] '=' expr ';'
             | ident assignOp expr ';'
             | 'return' [ expr ] ';'
             | '>>' [ expr ] ';'
             | 'break' ';' | 'continue' ';'
             | expr ';' ;
assignOp     = '=' | '+=' | '-=' | '*=' | '/=' | '%=' ;

expr         = prefix { infix } ;
prefix       = literal | ident | '(' expr ')' | '[' list(expr | '...' expr) ']'
             | '#(' list(expr) ')'
             | '-' expr | '!' expr
             | 'try' expr [ 'else' [ '|' ident '|' ] ( block | expr ) ]
             | 'must' expr
             | 'Ok' '(' [ expr ] ')' | ( 'Err' | 'Some' ) '(' expr ')' | 'None' '(' ')'
             | 'if' expr block [ 'else' expr ]
             | 'switch' [ expr ] '{' list(arm) '}'
             | 'for' [ ident ',' ident 'in' ] [ expr ] block
             | 'fn' '(' list(param) ')' [ '->' type ] ( block | ':' expr )
             | block ;
arm          = expr [ 'as' ident ] '=>' ( block | expr ) ;
infix        = binop expr
             | '(' list(arg) ')'
             | '[' [ expr ] [ ':' [ expr ] ] ']'
             | '.' ident
             | '.' int ;                            (* a tuple element, no leading zeros *)
arg          = [ ident '=' ] expr | '...' expr ;
binop        = 'or' | 'and' | '==' | '!=' | '<' | '<=' | '>' | '>='
             | '+' | '-' | '*' | '/' | '%' ;
```

The grammar above is the **target** language. In `type`, the suffix `!` or `?` applies to the
whole type before it: `[]int!` is a `Result` of `[]int`, not a slice of results. The lexer and
parser differ from the grammar in the ways listed in §15.3.

---

## 14. Example programs

The examples are checked: each one parses as written with the current parser. The block in
§5.6 shows programs that are rejected. It parses, and the checker must report its errors
(§15.2).

### 14.1 Values and rebinding
```solr
type Status enum { Open, Done }

type Todo struct {
    pub id: int,
    pub title: str,
    pub status: Status
}

type State struct {
    pub todos: []Todo
}

// A new State: nothing is changed.
fn add(s: State, title: str) -> State {
    var todo = Todo(id=len(s.todos) + 1, title=title, status=Status.Open);
    return s.with(todos=s.todos.append(todo));
}

// `done` is rebound in the loop. No value is changed.
fn completeAll(s: State) -> State {
    var done: []Todo = [];
    for _, t in s.todos {
        done = done.append(t.with(status=Status.Done));
    }
    return s.with(todos=done);
}

// A new value with one field replaced.
fn rename(t: Todo, title: str) -> Todo: t.with(title=title);

fn main() {
    var s = State(todos=[]);
    s = add(s, "write the spec");       // rebinding
    s = add(s, "review the spec");
    var before = s;                     // a copy: it never changes
    s = completeAll(s);
    // before.todos are still Open. s.todos are Done.
}
```

### 14.2 Structs, methods, and interfaces
```solr
type Shape interface {
    fn area(self) -> float
}

type Rect struct { pub w: float, pub h: float }
type Circle struct { pub r: float }

impl Rect {
    pub fn area(self) -> float {
        return self.w * self.h;
    }
}

impl Circle {
    pub fn area(self) -> float {
        return 3.14159 * self.r * self.r;
    }
}

// Accepts anything that has an `area` method.
fn total(shapes: []Shape) -> float {
    var sum = 0.0;
    for _, s in shapes {
        sum += s.area();
    }
    return sum;
}
```

### 14.3 Enums and `switch`
```solr
type Action enum {
    Add(title: str),
    Complete(id: int),
    Quit
}

fn describe(a: Action) -> str {
    return switch a {
        Action.Add as add => "add " + add.title,
        Action.Complete as c => "complete " + str(c.id),
        Action.Quit => "quit"
    };
}

fn classify(n: int) -> str {
    return switch {
        n < 0 => "negative",
        n == 0 => "zero",
        _ => "positive"
    };
}
```

### 14.4 Errors
```solr
fn find(todos: []Todo, id: int) -> Todo! {
    for _, t in todos {
        if t.id == id {
            return Ok(t);
        }
    }
    return Err(Error(msg="todo " + str(id) + " not found"));
}

// `try` returns the error to the caller.
fn titleOf(todos: []Todo, id: int) -> str! {
    var t = try find(todos, id);
    return Ok(t.title);
}

// `try ... else` handles the error here.
fn titleOrDefault(todos: []Todo, id: int) -> str {
    var t = try find(todos, id) else {
        return "(missing)";
    };
    return t.title;
}

// `must` panics. Use it only where a failure is a bug.
fn firstTitle(todos: []Todo) -> str {
    var t = must find(todos, 1);
    return t.title;
}
```

### 14.5 Closures and generics
```solr
fn makeAdder(base: int) -> fn(int) -> int {
    return fn(n: int) -> int: base + n;
}

fn map[A, B](xs: []A, f: fn(A) -> B) -> []B {
    var out: []B = [];
    for _, x in xs {
        out = out.append(f(x));
    }
    return out;
}

fn main() {
    var addTen = makeAdder(10);
    var doubled = map([1, 2, 3], fn(n: int) -> int: n * 2);
    log.print(str(addTen(5)));
}
```

### 14.6 A small lexer
```solr
type Kind enum { Plus, Minus, Int, Eof, Illegal }

type Token struct {
    pub kind: Kind,
    pub lit: str
}

fn isDigit(ch: str) -> bool: ch >= "0" and ch <= "9";

fn lex(input: str) -> []Token {
    var tokens: []Token = [];
    var pos = 0;
    for pos < len(input) {
        var ch = input[pos];
        if ch == " " {
            pos += 1;
            continue;
        }
        if isDigit(ch) {
            var start = pos;
            for pos < len(input) and isDigit(input[pos]) {
                pos += 1;
            }
            tokens = tokens.append(Token(kind=Kind.Int, lit=input[start:pos]));
            continue;
        }
        var tok = switch ch {
            "+" => Token(kind=Kind.Plus, lit=ch),
            "-" => Token(kind=Kind.Minus, lit=ch),
            _ => Token(kind=Kind.Illegal, lit=ch)
        };
        tokens = tokens.append(tok);
        pos += 1;
    }
    return tokens.append(Token(kind=Kind.Eof, lit=""));
}
```
Every helper that would need to change the lexer's position would instead have to return it.
This version keeps the whole loop in one function, so `tokens` and `pos` are local variables
that the loop rebinds.

---

## 15. Implementation status

This section gives the status on 2026-12-05. The lexer and parser are ahead of the checker.

### 15.1 Checkers
`internal/hir` is the canonical checker. The old `internal/analyzer` is removed.
`cmd/compile` and `internal/compile` are kept as reference only.

`internal/hir` does two passes. The first pass collects names:
- It collects the declarations of each module into scopes: types, struct fields, enum
  variants and their fields, interface methods, aliases, functions with their type
  parameters, bounds, and parameters, top-level constants, `impl` blocks, and imports.
- The universe scope holds the built-in types `int`, `str`, `float`, `bool`, `Result`,
  `Maybe`, `void`, and `Self`.
- The prelude module `lib/prelude/main.solr` declares `Stringable`. Each user module can see
  the public names of the prelude.
- In a function body, it records all expressions and statements. It records each name as
  resolved or unresolved.
- It records type expressions by name.

The second pass resolves types. This pass is not complete:
- It makes a type for each struct, enum, interface, and alias. `Error` is a struct.
- It resolves the types of struct fields, enum variant fields, interface method
  signatures, function signatures, and alias targets.
- It folds the package-level constants (§4.6) and records the folded value of each.
- It does not resolve the types of expressions.

`internal/hir` reports no other errors. These conditions stop the checker with a Go panic:
- A name that is declared two times in one scope.
- A positional argument after a named argument.
- A type name that does not resolve in the second pass.
- An interface method with type parameters.
- A constant initializer that is not a compile-time constant (§4.6).

### 15.2 Rules that the checker does not enforce
`internal/hir` enforces the constant rules of §4.6. It enforces no other rule of this
document yet. It must enforce all the rules below.

**Names and scopes**
- Built-in names cannot be redeclared or shadowed (§2.2).
- Type names are `PascalCase` **[provisional]** (§2.2, §3.2).
- A name is declared one time in each scope. The parameters and the top level of the body
  are one scope. The same rule applies to loop bindings, `as` bindings, and the error binding
  of `try … else |err|` (§4.4, §6.10, §6.11). Now a second declaration is a panic.
- A name is visible only after its initializer (§4.4).
- A name that does not resolve is an error.

**Types**
- Resolution of type expressions, and type equality (§3.10).
- `void` cannot be stored or passed (§3.1).
- `type UserID int` is an error (§3.2).
- Struct construction: only named arguments, omitted fields, and zero values. A constructor
  is not a value (§3.4).
- Enum variant construction. A variant with fields is not a value (§3.5).
- Tuple types, and a tuple index that is out of range (§3.6).
- Structural interface satisfaction. `Self` is replaced by the type that implements the
  interface (§3.7).
- `Self` is permitted only in an `impl` block or an interface (§3.7).
- Generics (§3.8):
  - User types and interface methods cannot have type parameters.
  - Each type parameter must occur in the type of a parameter.
  - Type arguments are inferred at each call.
  - A generic body can use only the methods of the bound.
  - A type argument must satisfy its bound.
  - Recursion that needs an endless number of copies is an error.

**Declarations**
- Parameter types and return types are required (§4.2).
- A missing return is an error, and `return 1;` in a `void` function is an error (§4.2).
- `self` is permitted only as the first parameter of a method, without a type (§4.3).
- The target of `impl` is a concrete struct or enum. It cannot be a built-in type, and it
  cannot be a foreign type (§4.3).
- A method and a field with the same name on one type are an error **[provisional]** (§4.3).
- An initializer must agree with its annotation (§4.4).
- Constants: rebinding a constant is an error (§4.6).

**Values and bindings**
- Parameters, constants, `for` bindings, `as` bindings, and parent variables in a closure
  cannot be rebound (§5.1).
- Only a variable can be the target of an assignment (§5.1, §7.2).
- `mut` is an error (§15.4).
- A closure reads a copy of the variables of its parent (§5.4).

**Expressions and statements**
- Call arguments: the order, the names, and one value for each parameter (§6.3).
- Member access to fields, methods, and enum variants (§6.4).
- The operands of index and slice expressions. An element cannot be assigned (§6.7).
- The rules for `>>`, and the `void` type of a block without `>>` (§6.8).
- `if`: a `bool` condition, the branch types, and branches that leave (§6.9).
- `switch` (§6.10):
  - The type of the subject, and cases that are constants.
  - Qualified enum cases, `_` as the last arm, and duplicate cases.
  - Exhaustiveness.
  - The type of an `as` binding, and `as` in a `switch` without a subject.
  - The arm types.
- `for`: the operand of the loop, immutable bindings, comprehensions, and loops that never
  finish (§6.11).
- The permitted expression statements, and unreachable code (§7.2).

**Errors and absence**
- The types of `Ok`, `Err`, `Some`, and `None`. The value of `Err` is an `Error` (§8.1,
  §8.2).
- `try` is permitted only in a function that returns a `Result`. The `else` block yields a
  value or leaves (§8.3).
- `must` on a value that is not a `Result` or a `Maybe` is an error (§8.4).

**Operators, built-in names, and modules**
- The operator types, `==` on different types, and enum and struct comparison (§9.1).
- Conversions (§9.3).
- Built-in functions and methods, and `with` (§10).
- A name that is not `pub` is private to its module (§11).

### 15.3 Lexer and parser
**Not implemented:**

| Feature | Status |
|---|---|
| Fixed arrays `[N]T`, map literals | See §3.3, §2.4, and §17. |
| Other integer bases, `_` in numbers, `'` characters | See §17. |
| UTF-8 source | See §2.1. |
| `actor fn` | `actor` is an ordinary identifier. There is no keyword and no parse rule. |
| `is` in `switch` arms | **[open]** as a feature. |

**The parser accepts more than the grammar, or parses it differently.** The checker, or a
later change to the parser, must reject or correct these:

| Input | Behavior now | Spec |
|---|---|---|
| `Err()` | accepted | `Err` needs a value (§8.1) |
| `a:b`, `xs[a:b:c]` | `:` is a general infix operator, accepted anywhere an expression is | only `xs[a:b]`, `xs[:b]`, `xs[a:]` inside `[ ]` (§6.7) |
| `fn f();` | a function with no body is accepted | a body is required (§4.2) |
| `fn f(x) {}` | a parameter with no type is accepted | types are required (§4.2) |
| `pub impl A {}`, `pub import a;`, `pub var x = 1;` inside a function | accepted | `pub` applies to `fn`, `type`, and top-level `var` (§11) |
| `type Pair[A, B] struct {}`, `type I interface { fn f[T]() }`, `impl Pair[A, B] {}` | type parameters and type arguments are accepted | only functions and methods can be generic (§3.8) |
| `type UserID int` | accepted | an error (§3.2) |
| `Todo(...todo, title="y")` | `...` is accepted in all call arguments | struct spread is **[open]** (§3.4) |
| `s.f = v;`, `xs[i] = v;` | any expression is accepted as an assignment target | only a variable (§7.2) |
| `1 + 2;` as a statement | accepted | expression statements are calls, `if`, `for`, `switch`, blocks, and `try`/`must` of a call (§7.2) |

### 15.4 Removed from the language
`mut` declarations and the `@` copy operator were removed on 2026-11-10 (§5).
- `@`: the lexer rejects it ("Unexpected character"). `ast.CopyExpr` and `parseCopyExpr`
  remain, but no source text can reach them.
- `mut`: it is still a keyword. The parser reads `mut x = e;` as an `ast.VarStmt` with `IsMut`
  set. The checker must reject it.

### 15.5 Changes in the current lexer and parser
For reference: `T?`; `Some` and `None`; `...` in sequence literals and call arguments; `!=`
after a type read as `!` then `=`; `try` at the unary level; expression-bodied `impl` methods
ending in `;`; string escapes decoded in the lexer, with lexer errors reported separately from
parse errors; tuple literals `#(…)`, tuple types `(A, B)`, and tuple access `t.0`; `@` removed
from the lexer.

---

## 16. Open questions

Consolidated from the markers above.

**Values and bindings**
- Do omitted struct fields follow §3.4? Will per-field defaults be added?
- Field and element assignment as short forms of a rebind: `s.f = v` for `s = s.with(f=v)`,
  and `xs[i] = v` for `xs = xs.replace(i, v)` (§5.3).
- Struct spread `T(...x, f=v)` as a second form of update beside `with` (§3.4).
- Sorting with a comparison function, and `pop` (§10.2).
- A `ref` type for shared mutable state, if ever.

**Types**
- Tuple destructuring (§3.6).
- `Maybe` vs `Result`: which absences are which?
- Several bounds on one type parameter (§3.8).
- Built-in interfaces: `Comparable` for `==` and ordering on structs and enums (§9.1), and
  how built-in interfaces are declared (in the universe scope, like `print`).
- Is a struct that contains itself directly (`type N struct { next: N }`, with no `?` or slice
  in between) an error? It can never be constructed.
- Map type and literal syntax. Fixed-length arrays.

**Syntax**
- Calling a function stored in a field.
- `switch`: `is` type tests, and several values per arm (`1 | 2 =>`).
- Format strings and interpolation. The exact escape set.
- Static functions (`Type.fn`). Whether a module is a file or a directory.

**Library and runtime**
- Conversion semantics: what `int()`, `float()`, and `str()` accept and how they fail.
- Ordering of `str`. The standard library surface. In-place `pop`.
- Persistent trees or copy-on-write arrays. A generational collector assumes Stellar owns the
  runtime, which conflicts with a Go transpilation target (#141).
- Actor syntax, creation, and messaging.

---

## 17. To do: planned features

Features that are not supported now but are likely to be added. Nothing here is decided. The
current behavior is noted for each one, so a program doesn't depend on it by accident.

**Number literals**
- Hexadecimal (`0xFF`), binary (`0b101`), and octal (`0o7`) integers, and `_` as a digit
  separator (`1_000`).
- Now: `0xFF` lexes as the integer `0` followed by the identifier `xFF`, and `1_000` as `1`
  followed by `_000`.

**Tuples**
- Destructuring in `var`, assignment, and `for`. The literal syntax, the type syntax, and
  element access are decided (§3.6).
- Tuples are required by the language (`Result[(A, B)]`, iterator steps, map entries).

**Characters**
- A character type and single-quoted literals (`'a'`).
- Now: `'` is a lexer error, and indexing a `str` gives a one-character `str` (§6.7).

**Others already listed in the open questions (§16)**
- Fixed-length arrays and the map type.
- String interpolation and format strings.
- A `ref` type for shared mutable state.
