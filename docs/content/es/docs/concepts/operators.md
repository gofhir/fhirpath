---
title: "Operadores"
linkTitle: "Operadores"
description: "Referencia completa de todos los operadores FHIRPath: aritméticos, de comparación, igualdad, equivalencia, Boolean (con tablas de verdad de tres valores), colección, tipo y operadores de cadena, más reglas de precedencia."
weight: 3
---

FHIRPath define un amplio conjunto de operadores para aritmética, comparación, lógica y manipulación de colecciones. Esta página documenta cada operador soportado por la biblioteca FHIRPath para Go, junto con su comportamiento bajo lógica de tres valores (propagación vacía).

## Operadores Aritméticos

Los operadores aritméticos trabajan con valores `Integer`, `Decimal` y (donde se indica) `Quantity`, `String`, `Date` y `DateTime`.

| Operador | Nombre | Tipos Izquierda | Tipos Derecha | Tipo Resultado |
|----------|------|------------|-------------|-------------|
| `+` | Suma | Integer, Decimal, String, Date, DateTime, Quantity | Integer, Decimal, String, Quantity | Varía (ver abajo) |
| `-` | Resta | Integer, Decimal, Date, DateTime, Quantity | Integer, Decimal, Quantity | Varía |
| `*` | Multiplicación | Integer, Decimal, Quantity | Integer, Decimal, Quantity | Integer, Decimal o Quantity |
| `/` | División | Integer, Decimal, Quantity | Integer, Decimal, Quantity | Decimal o Quantity |
| `div` | División entera | Integer, Decimal | Integer, Decimal | Integer o Decimal |
| `mod` | Módulo | Integer, Decimal | Integer, Decimal | Integer o Decimal |

**Promoción de tipo:** Cuando un operando es `Integer` y el otro es `Decimal`, el `Integer` se promueve a `Decimal` automáticamente.

**La división siempre retorna Decimal:** Incluso `6 / 3` retorna el Decimal `2.0`, no Integer `2`. Esto coincide con la especificación FHIRPath. Utilice `div` para la división entera.

**Concatenación de cadenas:** El operador `+` concatena dos cadenas de texto: `'Hello' + ' World'` produce `'Hello World'`. Si alguno de los operandos está vacío, el resultado es vacío. Para concatenación segura frente a nulos, utilice el operador `&` en su lugar (ver [Operadores de Cadena](#operadores-de-cadena)).

**Aritmética de Date/DateTime:** Se puede sumar o restar una `Quantity` con una unidad temporal a/de un `Date` o `DateTime`:

```text
@2024-01-15 + 30 days        --> @2024-02-14
@2024-01-15T10:00:00Z - 2 hours  --> @2024-01-15T08:00:00Z
```

**Aritmética de Quantity:** Las cantidades pueden sumarse, restarse, multiplicarse y dividirse:

```text
10 'mg' + 5 'mg'      --> 15 'mg'
3 'm' + 3 'cm'        --> 303 'cm'      (la unidad más granular)
60 's' + 2 minutes    --> 180 seconds   (una duración de calendario y una UCUM: unidades de calendario)
12 'cm' * 3 'cm'      --> 36 'cm2'      (las unidades de los propios operandos)
12 'cm2' / 3 'cm'     --> 4 'cm'
2 'm' * 3 'cm'        --> 600 'cm2'     (conmensurables: se leen en la unidad más fina)
10 'mg/mL' * 5 'L'    --> 50 'mg.L/mL'  (no conmensurables: se componen como están escritas)
120 'm' / 60 's'      --> 2 'm/s'
2 + 2 '1'             --> 4 '1'         (un número junto a una cantidad tiene la unidad '1')
```

- Las unidades que no se combinan dan vacío: `2 'mg' + 3 'm'`, una duración de calendario en `*` o `/` (`12 day * 45 'm'`), una unidad "especial" como `'Cel'` con otra unidad, y una cantidad dividida por cero.
- Una Quantity FHIR escrita con unidad y sin valor es vacía.

**Propagación vacía:** Si alguno de los operandos está vacío, los operadores aritméticos retornan vacío.

### Ejemplos

```text
2 + 3           --> 5          (Integer)
2.0 + 3         --> 5.0        (Decimal, due to promotion)
10 / 3          --> 3.3333...  (Decimal)
10 div 3        --> 3          (Integer)
10 mod 3        --> 1          (Integer)
'Hello' + ' '   --> 'Hello '   (String)
```

## Operadores de Comparación

Los operadores de comparación trabajan con dos valores del mismo tipo `Comparable` (Integer, Decimal, String, Date, DateTime, Time, Quantity). Retornan una colección singleton Boolean.

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `<` | Menor que | Verdadero si el izquierdo es estrictamente menor que el derecho |
| `>` | Mayor que | Verdadero si el izquierdo es estrictamente mayor que el derecho |
| `<=` | Menor o igual | Verdadero si el izquierdo es menor o igual al derecho |
| `>=` | Mayor o igual | Verdadero si el izquierdo es mayor o igual al derecho |

**Propagación vacía:** Si alguno de los operandos está vacío, los operadores de comparación retornan vacío.

**Comparación entre tipos:** Integer y Decimal pueden compararse directamente (el Integer se promueve). Comparar tipos incompatibles (por ejemplo, String vs Integer) retorna un error.

**Precisión parcial:** Comparar fechas u horas con diferentes precisiones puede ser **ambiguo**. Por ejemplo, `@2024 < @2024-06-15` no puede determinarse porque `@2024` podría representar cualquier día en 2024. En este caso, la comparación retorna vacío (señalando ambigüedad) en lugar de un resultado incorrecto.

### Ejemplos

```text
3 < 5              --> true
'apple' < 'banana' --> true   (lexicographic)
@2024-01 > @2023-12 --> true
10 'kg' > 5 'kg'   --> true
{} < 5             --> {}     (empty propagation)
```

## Igualdad y Equivalencia

FHIRPath distingue entre **igualdad** y **equivalencia**.

### Igualdad (`=`, `!=`)

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `=` | Igual | Comparación estricta de valor |
| `!=` | No igual | Negación de `=` |

**Propagación vacía:** Si alguno de los operandos está vacío, `=` retorna **vacío** (no `false`). Esta es una diferencia crítica con la mayoría de los lenguajes de programación.

```text
5 = 5         --> true
5 = 6         --> false
{} = 5        --> {}      (empty, NOT false)
{} = {}       --> {}      (empty)
5 != 6        --> true
5 != {}       --> {}      (empty)
```

**Colecciones:** La igualdad compara las colecciones elemento por elemento, en orden. Colecciones de distinto tamaño no son iguales, así que `(1 | 2) = 1` es `false`, y `(1 | 2) = (2 | 1)` también es `false`. Si alguno de los operandos es vacío, el resultado es vacío.

### Equivalencia (`~`, `!~`)

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `~` | Equivalente | Comparación flexible de valor |
| `!~` | No equivalente | Negación de `~` |

La equivalencia difiere de la igualdad en varios aspectos importantes:

1. **Manejo de vacío:** Dos colecciones vacías son **equivalentes** (`{} ~ {}` retorna `true`). Una colección vacía y una no vacía no son equivalentes (`{} ~ 5` retorna `false`). La equivalencia nunca retorna vacío.
2. **Comparación de cadenas:** Insensible a mayúsculas, con cualquier carácter de espacio equivalente a cualquier otro, sin colapsar espacios repetidos ni recortar extremos (FHIRPath 3.0.0). `'Hello World' ~ 'hello\tworld'` es `true`; `'Hello World' ~ 'hello  world'` es `false`.
3. **Comparación de cantidades:** Utiliza normalización UCUM. `1000 'mg' ~ 1 'g'` es `true`, sea cada una un literal o una Quantity FHIR.

```text
5 ~ 5               --> true
{} ~ {}             --> true   (unlike = which returns {})
{} ~ 5              --> false  (unlike = which returns {})
'Hello' ~ 'hello'   --> true   (case-insensitive)
1000 'mg' ~ 1 'g'   --> true   (UCUM normalization)
```

### Resumen de Igualdad vs Equivalencia

| Escenario | `=` (Igualdad) | `~` (Equivalencia) |
|----------|:--------------:|:------------------:|
| `5 = 5` / `5 ~ 5` | `true` | `true` |
| `5 = 6` / `5 ~ 6` | `false` | `false` |
| `{} = {}` / `{} ~ {}` | `{}` (vacío) | `true` |
| `{} = 5` / `{} ~ 5` | `{}` (vacío) | `false` |
| `'Hi' = 'hi'` / `'Hi' ~ 'hi'` | `false` | `true` |
| `1000 'mg' = 1 'g'` / `1000 'mg' ~ 1 'g'` | `true` | `true` |

## Operadores Boolean

Los operadores Boolean implementan **lógica de tres valores** donde los tres estados son `true`, `false` y `{}` (vacío/desconocido). Esto es requerido por la especificación FHIRPath para manejar correctamente los datos faltantes en recursos de salud.

### and

Retorna `true` solo si ambos operandos son `true`.

| `and` | **true** | **false** | **{}** |
|-------|:--------:|:---------:|:------:|
| **true** | `true` | `false` | `{}` |
| **false** | `false` | `false` | `false` |
| **{}** | `{}` | `false` | `{}` |

Punto clave: `false and {}` es `false` (no vacío), porque sin importar cuál sea el valor desconocido, el resultado debe ser `false`.

### or

Retorna `true` si al menos un operando es `true`.

| `or` | **true** | **false** | **{}** |
|------|:--------:|:---------:|:------:|
| **true** | `true` | `true` | `true` |
| **false** | `true` | `false` | `{}` |
| **{}** | `true` | `{}` | `{}` |

Punto clave: `true or {}` es `true` (no vacío), porque sin importar cuál sea el valor desconocido, el resultado debe ser `true`.

### xor

Retorna `true` si exactamente un operando es `true`.

| `xor` | **true** | **false** | **{}** |
|-------|:--------:|:---------:|:------:|
| **true** | `false` | `true` | `{}` |
| **false** | `true` | `false` | `{}` |
| **{}** | `{}` | `{}` | `{}` |

### implies

Implicación lógica: `A implies B` es equivalente a `(not A) or B`.

| `implies` | **true** | **false** | **{}** |
|-----------|:--------:|:---------:|:------:|
| **true** | `true` | `false` | `{}` |
| **false** | `true` | `true` | `true` |
| **{}** | `true` | `{}` | `{}` |

Punto clave: `false implies X` siempre es `true`, independientemente de `X`. Esta es la tabla de verdad estándar para la implicación material.

### not()

La negación es una función, no un operador: `true.not()`, `Patient.active.not()`.

| Entrada | Resultado de `not()` |
|-------|:------------:|
| `true` | `false` |
| `false` | `true` |
| `{}` | `{}` |

Un único elemento que no es Boolean cuenta como `true`, así que `5.not()` es `false`. Más de un elemento es un error.

### Ejemplos

```text
true and false       --> false
true and {}          --> {}
false and {}         --> false
true or {}           --> true
true xor false       --> true
false implies false  --> true
true.not()           --> false
```

Cuando el operando izquierdo decide el resultado por sí solo, el derecho no se evalúa: `true or X` es `true`, `false and X` es `false` y `false implies X` es `true`, aunque `X` produjera un error. Así, `false and (true | false).not()` es `false`. Solo un Boolean único decide un resultado: un operando izquierdo vacío, o que no es Boolean, deja que se evalúe el derecho, y `xor` necesita los dos.

Un operando de más de un elemento es un error, como en `not()`: con dos telecoms, `telecom or endpoint` genera `ErrSingletonExpected` en vez de responder. Un operando izquierdo de varios elementos se rechaza antes de evaluar el derecho, en los cuatro operadores, `xor` incluido.

Es lo que hace el validador de HL7, y los invariantes publicados de FHIR dependen de ello (`tim-9` en R4, `eld-11` en R5). La especificación lo permite pero advierte que no hay que depender de él, y fhirpath.js evalúa los dos operandos, así que una expresión pensada para correr en otros motores debería proteger igual el lado derecho con `iif()`. Ver CONFORMANCE.md.

## Operadores de Colección

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `\|` | Unión | Retorna la unión de dos colecciones con duplicados eliminados |
| `in` | Pertenencia | Retorna `true` si el singleton izquierdo está en la colección derecha |
| `contains` | Contiene | Retorna `true` si el singleton derecho está en la colección izquierda |

### Unión (`|`)

Fusiona dos colecciones y elimina valores duplicados. Esta es la forma de operador de `Collection.Union()`.

```text
(1 | 2 | 3) | (2 | 3 | 4)  --> (1 | 2 | 3 | 4)
```

### in

Verifica si un solo valor (izquierda) existe en una colección (derecha). El operando izquierdo debe ser un singleton.

```text
2 in (1 | 2 | 3)     --> true
5 in (1 | 2 | 3)     --> false
{} in (1 | 2 | 3)    --> {}     (empty propagation)
```

### contains

Lo inverso de `in`. Verifica si una colección (izquierda) contiene un solo valor (derecha). El operando derecho debe ser un singleton.

```text
(1 | 2 | 3) contains 2    --> true
(1 | 2 | 3) contains 5    --> false
(1 | 2 | 3) contains {}   --> {}   (empty propagation)
```

## Operadores de Tipo

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `is` | Prueba de tipo | Retorna `true` si el valor es del tipo dado |
| `as` | Conversión de tipo | Retorna el valor si es del tipo dado, de lo contrario vacío |

### is

Prueba si un valor es de un tipo específico:

```text
5 is Integer         --> true
5 is String          --> false
'hello' is String    --> true
@2024-01 is Date     --> true
```

### as

Convierte un valor a un tipo específico. Si el valor no es de ese tipo, retorna vacío:

```text
5 as Integer         --> 5
5 as String          --> {}
'hello' as String    --> 'hello'
```

El operador `as` es útil en cláusulas `where` para filtrar y convertir simultáneamente.

## Operadores de Cadena

| Operador | Nombre | Descripción |
|----------|------|-------------|
| `&` | Concatenación | Concatenación de cadenas segura frente a nulos |
| `+` | Suma | Concatenación de cadenas (con propagación vacía) |

El operador `&` difiere de `+` en su manejo de colecciones vacías. El operador `+` propaga el vacío (si cualquier lado está vacío, el resultado es vacío), mientras que `&` trata el vacío como una cadena vacía:

```text
'Hello' + {}      --> {}            (empty propagation)
'Hello' & {}      --> 'Hello'       (empty treated as '')
{} & {}           --> ''            (both treated as '')
'Hello' & ' ' & 'World'  --> 'Hello World'
```

Esto hace que `&` sea el operador preferido para construir cadenas de visualización donde algunas partes pueden estar ausentes.

## Precedencia de Operadores

Los operadores se listan desde la precedencia **más alta** a la **más baja**:

| Precedencia | Operadores | Asociatividad |
|:----------:|-----------|:-------------:|
| 1 | `.` (navegación de ruta) | Izquierda |
| 2 | `[]` (indexador) | Izquierda |
| 3 | Unario `+`, `-` | Derecha |
| 4 | `*`, `/`, `div`, `mod` | Izquierda |
| 5 | `+`, `-` | Izquierda |
| 6 | `&` (concatenación de cadenas) | Izquierda |
| 7 | `is`, `as` | Izquierda |
| 8 | `\|` (unión) | Izquierda |
| 9 | `<`, `>`, `<=`, `>=` | Izquierda |
| 10 | `=`, `!=`, `~`, `!~` | Izquierda |
| 11 | `in`, `contains` | Izquierda |
| 12 | `and` | Izquierda |
| 13 | `xor` | Izquierda |
| 14 | `or` | Izquierda |
| 15 | `implies` | Izquierda |

Utilice paréntesis para sobreescribir la precedencia predeterminada cuando sea necesario:

```text
2 + 3 * 4          --> 14     (multiplication first)
(2 + 3) * 4        --> 20     (addition first)
true or false and true  --> true  (and binds tighter than or)
```
