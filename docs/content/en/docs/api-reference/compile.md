---
title: "Compile and Expression"
linkTitle: "Compile"
weight: 2
description: >
  Pre-compile FHIRPath expressions for efficient repeated evaluation.
---

The compile functions parse a FHIRPath expression once and return an `Expression` object that can be evaluated many times against different resources. This is the "compile once, evaluate many" pattern and offers the best performance for hot paths.

## Compile

Parses a FHIRPath expression string and returns a compiled `Expression`. Returns an error if the expression is syntactically invalid.

```go
func Compile(expr string) (*Expression, error)
```

**Parameters:**

| Name | Type | Description |
|------|------|-------------|
| `expr` | `string` | A FHIRPath expression to compile |

**Returns:**

| Type | Description |
|------|-------------|
| `*Expression` | A compiled, reusable expression object |
| `error` | Non-nil if the expression has syntax errors |

**Example:**

```go
expr, err := fhirpath.Compile("Patient.name.where(use = 'official').family")
if err != nil {
    log.Fatalf("invalid expression: %v", err)
}

// Use expr.Evaluate() against many resources
for _, patient := range patients {
    result, err := expr.Evaluate(patient)
    if err != nil {
        log.Printf("evaluation error: %v", err)
        continue
    }
    fmt.Println(result)
}
```

### Limits

Nesting and depth are bounded, and an expression past either limit is an ordinary error of `Compile`:

| Limit | What counts | Error |
|-------|-------------|-------|
| 256 levels of nesting | Each open parenthesis, bracket or brace, and each sign that follows another sign, counted on the text | `expression nests more than 256 levels deep` |
| 10000 nodes of depth | The parse tree from its root to a leaf, which a chain of operators, dots or indexers reaches at some 10000 links | `expression is more than 10000 levels deep` |

The FHIRPath specification sets no limit. The length of the text is not limited: if expressions come from others, bound it before compiling. Of the parser's syntax errors only the first is reported; the lexer's, such as a comment that is not closed, come before and are reported together.

---

## MustCompile

Like `Compile`, but panics on error. Ideal for package-level variables or initialization where a bad expression is a programming error.

```go
func MustCompile(expr string) *Expression
```

**Parameters:**

| Name | Type | Description |
|------|------|-------------|
| `expr` | `string` | A FHIRPath expression to compile |

**Returns:**

| Type | Description |
|------|-------------|
| `*Expression` | A compiled, reusable expression object |

**Panics** if the expression is syntactically invalid.

**Example:**

```go
// Package-level compiled expressions -- compiled once at startup.
var (
    exprFamilyName = fhirpath.MustCompile("Patient.name.family")
    exprBirthDate  = fhirpath.MustCompile("Patient.birthDate")
    exprActive     = fhirpath.MustCompile("Patient.active")
)

func getPatientInfo(resource []byte) (string, error) {
    result, err := exprFamilyName.Evaluate(resource)
    if err != nil {
        return "", err
    }
    if first, ok := result.First(); ok {
        return first.String(), nil
    }
    return "", nil
}
```

---

## Expression Type

`Expression` represents a compiled FHIRPath expression. It holds the parsed AST (abstract syntax tree) and can be evaluated against any FHIR® resource.

```go
type Expression struct {
    // unexported fields
}
```

### Expression.Evaluate

Executes the compiled expression against a JSON FHIR® resource.

```go
func (e *Expression) Evaluate(resource []byte) (Collection, error)
```

**Parameters:**

| Name | Type | Description |
|------|------|-------------|
| `resource` | `[]byte` | Raw JSON bytes of a FHIR® resource |

**Returns:**

| Type | Description |
|------|-------------|
| `Collection` | The evaluation result |
| `error` | Non-nil if evaluation fails |

**Example:**

```go
expr := fhirpath.MustCompile("Patient.telecom.where(system = 'phone').value")

patient := []byte(`{
    "resourceType": "Patient",
    "telecom": [
        {"system": "phone", "value": "555-0100"},
        {"system": "email", "value": "john@example.com"}
    ]
}`)

result, err := expr.Evaluate(patient)
if err != nil {
    log.Fatal(err)
}
fmt.Println(result) // [555-0100]
```

---

### Expression.EvaluateWithContext

Executes the expression with a custom evaluation context. This is a lower-level method that gives full control over the evaluation environment.

```go
func (e *Expression) EvaluateWithContext(ctx *eval.Context) (Collection, error)
```

**Parameters:**

| Name | Type | Description |
|------|------|-------------|
| `ctx` | `*eval.Context` | An evaluation context created by `eval.NewContext` |

**Returns:**

| Type | Description |
|------|-------------|
| `Collection` | The evaluation result |
| `error` | Non-nil if evaluation fails |

This method is intended for advanced use cases where you need direct access to the internal evaluation context (for example, setting variables or limits at a lower level). For most cases, prefer `EvaluateWithOptions`.

---

### Expression.EvaluateWithOptions

Executes the expression against a JSON resource with configurable options. Options are applied using the functional options pattern.

```go
func (e *Expression) EvaluateWithOptions(resource []byte, opts ...EvalOption) (Collection, error)
```

**Parameters:**

| Name | Type | Description |
|------|------|-------------|
| `resource` | `[]byte` | Raw JSON bytes of a FHIR® resource |
| `opts` | `...EvalOption` | Zero or more functional options |

**Returns:**

| Type | Description |
|------|-------------|
| `Collection` | The evaluation result |
| `error` | Non-nil if evaluation fails |

When no options are provided, `DefaultOptions()` values are used (5-second timeout, max depth 100, max collection size 10000).

**Example:**

```go
expr := fhirpath.MustCompile("Patient.name.family")

result, err := expr.EvaluateWithOptions(patient,
    fhirpath.WithTimeout(2*time.Second),
    fhirpath.WithMaxDepth(50),
)
if err != nil {
    log.Fatal(err)
}
fmt.Println(result)
```

See [Evaluation Options](../options/) for the full list of available options.

---

### Expression.String

Returns the original FHIRPath expression string that was compiled.

```go
func (e *Expression) String() string
```

**Returns:**

| Type | Description |
|------|-------------|
| `string` | The original expression source text |

**Example:**

```go
expr := fhirpath.MustCompile("Patient.name.family")
fmt.Println(expr.String()) // Patient.name.family
```

---

### Expression.Calls

Returns the functions the expression calls, at any depth and in source order, including those an evaluation would skip. Nothing is evaluated and the registry is not read.

```go
func (e *Expression) Calls() []Call

type Call struct {
    Name      string   // delimiters removed, escapes decoded
    Receivers []string // variables, without "%", the input may come from
}
```

`Receivers` is conservative: it can name a variable the input does not come from. It omits none the input may come from, as far as the expression writes it; what a registered function does to the context by itself, or what `resolve()` reads from contained resources, is not in the expression.

**Example:** report every `resolve()`, and each `read()` whose input may come from `%server`.

```go
expr := fhirpath.MustCompile("%server.select(read('Patient', '1')) | resolve()")

for _, call := range expr.Calls() {
    fmt.Println(call.Name, call.Receivers)
}
// select [server]
// read [server]
// resolve []

for _, call := range expr.Calls() {
    if call.Name == "resolve" || call.Name == "read" && slices.Contains(call.Receivers, "server") {
        fmt.Println("not allowed:", call.Name)
    }
}
```

---

## Compile Once, Evaluate Many

The recommended pattern for production code is to compile expressions at package initialization time and reuse them throughout the application lifetime:

```go
package patient

import "github.com/gofhir/fhirpath"

// Compiled once when the package loads.
var (
    nameExpr   = fhirpath.MustCompile("Patient.name.where(use = 'official').family")
    phoneExpr  = fhirpath.MustCompile("Patient.telecom.where(system = 'phone').value")
    activeExpr = fhirpath.MustCompile("Patient.active")
)

// GetOfficialName evaluates the pre-compiled expression against any Patient resource.
func GetOfficialName(patient []byte) (string, error) {
    result, err := nameExpr.Evaluate(patient)
    if err != nil {
        return "", err
    }
    if first, ok := result.First(); ok {
        return first.String(), nil
    }
    return "", nil
}

// GetPhoneNumbers returns all phone numbers for a Patient.
func GetPhoneNumbers(patient []byte) ([]string, error) {
    result, err := phoneExpr.Evaluate(patient)
    if err != nil {
        return nil, err
    }
    phones := make([]string, 0, result.Count())
    for _, v := range result {
        phones = append(phones, v.String())
    }
    return phones, nil
}
```

This avoids the overhead of parsing and compiling the expression on every call, which is especially important in request handlers, data pipelines, and anywhere expressions are evaluated at high frequency.
