#!/usr/bin/env python3
# Respuestas esperadas del motor para battery.tsv, derivadas de las reglas H1-H4
# del plan 038 y de los tipos FHIR de cada ruta, NO de una corrida del motor.
# Formato: recurso, expresión, versión, esperado; esperado es empty | kept:v1|v2 |
# error:type | value:N (para una fila count()).
import json, os, re, sys

BAT = sys.argv[1]
OUT = sys.argv[2]

SYSTEM = {"boolean": "Boolean", "string": "String", "integer": "Integer", "long": "Long",
          "decimal": "Decimal", "date": "Date", "datetime": "DateTime", "time": "Time",
          "quantity": "Quantity", "any": "Any"}
BARE = {"Boolean", "String", "Integer", "Decimal", "Date", "DateTime", "Time"}  # con mayúscula inicial, sin calificar

# tipo FHIR de cada elemento leído por una ruta plana (None para 0 ítems), por
# archivo de recurso: (ruta) -> (tipo fhir, cantidad de ítems)
PLAIN = {
    ("pat.json", "Patient.gender"): ("code", 1),
    ("pat.json", "Patient.active"): ("boolean", 1),
    ("pat.json", "Patient.birthDate"): ("date", 1),
    ("pat.json", "Patient.name.given"): ("string", 2),
    ("pat.json", "Patient.telecom.rank"): ("positiveInt", 1),
    ("pat.json", "Patient.implicitRules"): ("uri", 1),
    ("pat.json", "Patient.language"): ("code", 1),
    ("pat.json", "Patient.meta.lastUpdated"): ("instant", 1),
    ("pat.json", "Patient.meta.profile"): ("canonical", 1),
    ("obs.json", "Observation.issued"): ("instant", 1),
    ("obs.json", "Observation.value"): ("decimal", 1),   # valueDecimal
    ("media.json", "Media.content.size"): ("unsignedInt", 1),
    ("pat-edge.json", "Patient.name.given"): ("string", 1),
    ("pat-edge.json", "Patient.birthDate"): ("date", 1),   # sin valor: solo lo conservan date y Any
}
# Los tipos de elección de ext-NN.json, según la clave que guarda cada archivo.
EXT = {"00": "oid", "01": "uuid", "02": "markdown", "03": "base64Binary", "04": "unsignedInt",
       "05": "positiveInt", "06": "time", "07": "id", "08": "canonical", "09": "url",
       "10": "instant", "11": "code", "12": "uri", "13": "date", "14": "integer",
       "15": "decimal", "16": "boolean"}

def parse_type(t):
    """-> ('system', X) | ('fhir', name) | ('error',)"""
    if t.startswith("System."):
        n = t[len("System."):].lower()
        return ("system", SYSTEM[n]) if n in SYSTEM else ("error",)
    if "." in t:
        ns, name = t.split(".", 1)
        if ns == "FHIR":
            return ("fhir", name)
        return ("error",)           # system.String, SYSTEM.String: ese espacio no existe
    if t in BARE:
        return ("system", t)
    return ("fhir", t)               # date, string...: un nombre FHIR

HERE = os.path.dirname(os.path.abspath(BAT))
def fixture(name):
    return json.load(open(os.path.join(HERE, name)))

def values(res, path):
    """Los ítems que guarda una ruta conservada, leídos del fixture y en orden: los
    strings como se escriben, un primitivo sin valor como su objeto _x (JSON compacto)."""
    doc = fixture(res)
    if path == "Patient.id":
        return [doc["id"]]
    if path == "Patient.name.id":
        return [n["id"] for n in doc["name"]]
    if path == "Patient.name.given":
        return [g for n in doc["name"] for g in n["given"]]
    if path == "Patient.birthDate" and "birthDate" not in doc:
        return [json.dumps(doc["_birthDate"], separators=(",", ":"))]
    raise KeyError((res, path))

rows = []
for line in open(BAT):
    line = line.rstrip("\n")
    if not line.strip() or line.startswith("#"):
        continue
    res, expr, ver = line.split("\t")
    m = re.fullmatch(r"(.+)\.ofType\(([^)]*)\)(\.count\(\))?", expr)
    path, typ, count = m.group(1), m.group(2), m.group(3)
    kind = parse_type(typ)
    r4 = ver == "4.0.1"
    if kind[0] == "error":
        exp = "error"
    elif path == "Patient.id":
        # Resource.id: en R4 un string (System.String), en R5 un id (FHIR) - H2
        n = 1
        if kind[0] == "system" and kind[1] == "Any":
            exp = "count:1"
        elif kind[0] == "system":
            exp = "count:1" if (r4 and kind[1] == "String") else "count:0"
        else:
            exp = "count:1" if (kind[1] == ("string" if r4 else "id")) else "count:0"
            # el nombre FHIR de un ítem tipado System: el Patient.id de R4 es un System.String,
            # sin tipo FHIR, así que ningún nombre FHIR lo conserva
            if r4: exp = "count:0"
    elif path == "Patient.name.id":
        # HumanName.id: en R4 un string (System.String), en R5 un id (FHIR) - H2
        if kind[0] == "system" and kind[1] == "Any":
            exp = "count:1"
        elif kind[0] == "system":
            exp = "count:1" if (r4 and kind[1] == "String") else "count:0"
        else:
            exp = "count:0"
    elif path == "Patient.descendants().ofType" or "descendants()" in path:
        # pat-edge.json: name.id (System.String en R4, se conserva; id en R5), el resto
        # son primitivos FHIR o sin valor: solo el name.id de R4 sobrevive a System.String
        exp = "value:1" if r4 else "value:0"
    elif path == "Patient.extension.value":
        key = res.split("-")[1].split(".")[0]
        if key == "i64":
            fhir = "integer64"
        else:
            fhir = EXT[key]
        if kind[0] == "system":
            exp = "count:1" if kind[1] == "Any" else "count:0"
        else:
            exp = "count:1" if kind[1] == fhir else "count:0"
    else:
        fhir, n = PLAIN[(res, path)]
        valueless = False
        if res == "pat-edge.json" and path == "Patient.birthDate":
            fhir, n, valueless = "date", 1, True
        if kind[0] == "system":
            exp = ("count:%d" % n) if kind[1] == "Any" else "count:0"
        else:
            exp = ("count:%d" % n) if kind[1] == fhir else "count:0"
    rows.append((res, expr, ver, exp))

# count:N pasa a los valores ordenados que guarda el fixture; error pasa a error:type
fixed = []
for res, expr, ver, exp in rows:
    m = re.fullmatch(r"count:(\d+)", exp)
    if m:
        n = int(m.group(1))
        if n == 0:
            exp = "empty"
        else:
            path = re.fullmatch(r"(.+)\.ofType\([^)]*\)", expr).group(1)
            vals = values(res, path)
            assert len(vals) == n, (res, expr, vals)
            exp = "kept:" + "|".join(vals)
    elif exp == "error":
        exp = "error:type"
    fixed.append((res, expr, ver, exp))
with open(OUT, "w") as f:
    f.write("# Expected engine answers for battery.tsv, written from plan 038's rules\n"
            "# (H1-H4) and the FHIR type of each path, not from a run: resource, expression,\n"
            "# version, expected. empty is no item, kept:v1|v2 the items kept in order as the fixture writes them (a valueless primitive as its _x object), value:N is\n"
            "# the integer a count() row answers, error:type is a type error. A System type other\n"
            "# than Any keeps no FHIR primitive, a valueless one included; Resource.id and\n"
            "# HumanName.id are System.String in R4 and the FHIR type id in R5.\n")
    for r in fixed:
        f.write("\t".join(r) + "\n")
print(len(fixed), "rows")
