package eval

import (
	"strings"
	"testing"
	"time"

	"github.com/gofhir/fhirpath/types"
)

// Plan 030 (docs/plans/030-collection-size-limit.md), §5: los chequeos que
// los sitios de funcs usan. Un contexto que nunca arrancó una evaluación no
// tiene caché y calcula el piso al pedirlo.

const (
	// raíz 1 + resourceType 1 + x(3) + a(3) = 8 nodos
	growthDocH = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3]}`
	// raíz 1 + resourceType 1 + x(3) + a(3) + b(5) = 13 nodos
	growthDocK = `{"resourceType":"Basic","x":[1,2,3],"a":[1,2,3],"b":[1,2,3,4,5]}`
)

func growthContext(t *testing.T, doc string, limit int) *Context {
	t.Helper()
	ctx := NewContext([]byte(doc))
	ctx.SetLimit("maxCollectionSize", limit)
	return ctx
}

func wantSizeError(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: expected the collection size error", what)
		return
	}
	if !strings.Contains(err.Error(), "collection size") || !strings.Contains(err.Error(), "exceeds maximum allowed") {
		t.Errorf("%s: error %q is not the collection size error", what, err)
	}
}

func TestCheckGrowthAnswersUpToTheLargerOfLimitAndNodes(t *testing.T) {
	ctx := growthContext(t, growthDocH, 3) // piso 8
	for _, count := range []int{0, 3, 4, 8} {
		if err := ctx.CheckGrowth(count); err != nil {
			t.Errorf("CheckGrowth(%d) = %v, want nil", count, err)
		}
	}
	wantSizeError(t, "CheckGrowth(9)", ctx.CheckGrowth(9))

	// el límite sobre el piso manda
	ctx = growthContext(t, growthDocH, 20)
	if err := ctx.CheckGrowth(20); err != nil {
		t.Errorf("CheckGrowth(20) at limit 20 = %v", err)
	}
	wantSizeError(t, "CheckGrowth(21) at limit 20", ctx.CheckGrowth(21))

	// un límite de cero o negativo desactiva
	for _, limit := range []int{0, -1} {
		ctx = growthContext(t, growthDocH, limit)
		if err := ctx.CheckGrowth(1_000_000); err != nil {
			t.Errorf("CheckGrowth at limit %d = %v", limit, err)
		}
		if err := ctx.CheckTextGrowth(1_000_000); err != nil {
			t.Errorf("CheckTextGrowth at limit %d = %v", limit, err)
		}
		if err := ctx.CheckCombineGrowth(1_000_000, 1_000_000); err != nil {
			t.Errorf("CheckCombineGrowth at limit %d = %v", limit, err)
		}
	}
}

func TestCheckTextGrowthAnswersUpToTheBytes(t *testing.T) {
	ctx := growthContext(t, growthDocH, 3)
	bytes := len(growthDocH)
	if err := ctx.CheckTextGrowth(bytes); err != nil {
		t.Errorf("CheckTextGrowth(%d) = %v, want nil", bytes, err)
	}
	wantSizeError(t, "CheckTextGrowth(bytes+1)", ctx.CheckTextGrowth(bytes+1))
}

func TestCheckCombineGrowthUsesBytesOnlyWhenAnOperandAloneIsPastTheNodes(t *testing.T) {
	ctx := growthContext(t, growthDocH, 3) // nodos 8, bytes len(doc)
	bytes := len(growthDocH)

	// ambos operandos dentro de max(limit, nodos): rige el piso de nodos
	if err := ctx.CheckCombineGrowth(4, 4); err != nil {
		t.Errorf("CheckCombineGrowth(4, 4) = %v, want nil", err)
	}
	wantSizeError(t, "CheckCombineGrowth(5, 4)", ctx.CheckCombineGrowth(5, 4))
	// un operando de 9, solo, ya pasa los nodos (8): rigen los bytes
	if err := ctx.CheckCombineGrowth(0, 8+1); err != nil {
		t.Errorf("CheckCombineGrowth(0, 9) = %v, want nil", err)
	}

	// un operando solo por encima de max(limit, nodos): vino de split() o
	// toChars(), y rigen los bytes
	if err := ctx.CheckCombineGrowth(10, 1); err != nil {
		t.Errorf("CheckCombineGrowth(10, 1) = %v, want nil", err)
	}
	if err := ctx.CheckCombineGrowth(bytes-1, 1); err != nil {
		t.Errorf("CheckCombineGrowth(%d, 1) = %v, want nil", bytes-1, err)
	}
	wantSizeError(t, "CheckCombineGrowth(bytes, 1)", ctx.CheckCombineGrowth(bytes, 1))
	if err := ctx.CheckCombineGrowth(1, bytes-1); err != nil {
		t.Errorf("CheckCombineGrowth(1, %d) = %v, want nil", bytes-1, err)
	}
	wantSizeError(t, "CheckCombineGrowth(1, bytes)", ctx.CheckCombineGrowth(1, bytes))
}

func TestTheFloorCountsTheRootAndTheCallersVariablesNotDefinedOnes(t *testing.T) {
	ctx := growthContext(t, `{"resourceType":"Basic"}`, 2) // raíz: 2 nodos
	if err := ctx.CheckGrowth(2); err != nil {
		t.Fatal(err)
	}
	wantSizeError(t, "root alone, 3", ctx.CheckGrowth(3))

	vars, err := types.JSONToCollection([]byte(growthDocH)) // 8 nodos
	if err != nil {
		t.Fatal(err)
	}
	ctx.SetVariable("r", vars)
	if checkErr := ctx.CheckGrowth(10); checkErr != nil { // 2 + 8
		t.Errorf("with the variable, CheckGrowth(10) = %v, want nil", checkErr)
	}
	wantSizeError(t, "with the variable, 11", ctx.CheckGrowth(11))

	// defineVariable no sube el piso
	defined, err := types.JSONToCollection([]byte(growthDocK))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DefineVariable("d", defined); err != nil {
		t.Fatal(err)
	}
	wantSizeError(t, "with a defined variable, 11", ctx.CheckGrowth(11))
}

func TestTheFloorOfAPrimitiveRootCountsItsElement(t *testing.T) {
	// "a" y su elemento _a: la raíz cuenta 1 + el objeto del elemento (1) +
	// su valor (1) = 3
	root := types.Collection{types.NewString("a").WithElement(types.NewObjectValue([]byte(`{"id":"x"}`)))}
	ctx := NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 1)
	if err := ctx.CheckGrowth(3); err != nil {
		t.Errorf("CheckGrowth(3) = %v, want nil", err)
	}
	wantSizeError(t, "CheckGrowth(4)", ctx.CheckGrowth(4))
}

// Los bytes del elemento de un primitivo cuentan en el piso de bytes: "a" (1) y
// su elemento {"id":"x"} (10 bytes) son 11.
func TestTheByteFloorOfAPrimitiveRootCountsItsElementBytes(t *testing.T) {
	root := types.Collection{types.NewString("a").WithElement(types.NewObjectValue([]byte(`{"id":"x"}`)))}
	ctx := NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 1)
	if err := ctx.CheckTextGrowth(11); err != nil {
		t.Errorf("CheckTextGrowth(11) = %v, want nil", err)
	}
	wantSizeError(t, "CheckTextGrowth(12)", ctx.CheckTextGrowth(12))
}

// Member sigue sin revisar (API pública); MemberChecked responde el error.
func TestMemberCheckedErrsWhereMemberDoesNot(t *testing.T) {
	ctx := growthContext(t, growthDocH, 3) // piso 8
	root := ctx.Root()
	input := types.Collection{root[0], root[0], root[0]}

	if got := ctx.Member(input, "a"); len(got) != 9 {
		t.Errorf("Member answered %d items, want 9 (unchecked)", len(got))
	}
	got, err := ctx.MemberChecked(input, "a")
	wantSizeError(t, "MemberChecked of 9 against 8", err)
	if len(got) > 8+3 {
		t.Errorf("MemberChecked built %d items before erring", len(got))
	}

	// a lo sumo el piso: responde
	got, err = ctx.MemberChecked(types.Collection{root[0], root[0]}, "a")
	if err != nil || len(got) != 6 {
		t.Errorf("MemberChecked of 6 = %d items, %v; want 6, nil", len(got), err)
	}
}

// Una raíz hecha con NewContextForRoot, sin caché: el piso se calcula al pedirlo.
func TestAContextWithNoCacheComputesTheFloorOnDemand(t *testing.T) {
	root, err := types.JSONToCollection([]byte(growthDocH))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 3)
	if err := ctx.CheckGrowth(8); err != nil {
		t.Errorf("CheckGrowth(8) = %v, want nil", err)
	}
	wantSizeError(t, "CheckGrowth(9)", ctx.CheckGrowth(9))
}

// Los bytes de la raíz de un Document no cambian: lo que mide se calcula una
// vez, por mucho que lo pidan evaluaciones distintas (plan 030 §9).
// Un contexto que no usa un RootSizes mide en cada evaluación.
func TestASharedRootSizesMeasuresTheRootOnce(t *testing.T) {
	root, err := types.JSONToCollection([]byte(growthDocH))
	if err != nil {
		t.Fatal(err)
	}
	scans := 0
	defer SetScanHook(func() { scans++ })()

	sizes := &RootSizes{}
	for i := range 3 {
		ctx := NewContextForRoot(root) // otro contexto cada vez, la misma raíz
		ctx.UseRootSizes(sizes)
		ctx.SetLimit("maxCollectionSize", 3)
		ev := startEvaluation(ctx)
		if checkErr := ctx.CheckGrowth(8); checkErr != nil {
			t.Fatalf("evaluation %d: %v", i, checkErr)
		}
		wantSizeError(t, "CheckGrowth(9)", ctx.CheckGrowth(9))
		ev.end()
	}
	if scans != 1 {
		t.Errorf("the shared root was scanned %d times, want 1", scans)
	}

	// Una variable nueva y más grande sí sube el piso: solo la raíz se guarda.
	big, err := types.JSONToCollection([]byte(growthDocK))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContextForRoot(root)
	ctx.UseRootSizes(sizes)
	ctx.SetLimit("maxCollectionSize", 3)
	ctx.SetVariable("r", big)
	ev := startEvaluation(ctx)
	defer ev.end()
	if err := ctx.CheckGrowth(21); err != nil { // 8 + 13
		t.Errorf("CheckGrowth(21) = %v, want nil", err)
	}
	wantSizeError(t, "CheckGrowth(22)", ctx.CheckGrowth(22))
	if scans != 2 { // la variable, que no se guarda; la raíz sigue en 1
		t.Errorf("after the new variable %d scans, want 2", scans)
	}

	// sin RootSizes, cada evaluación mide la raíz
	scans = 0
	for range 3 {
		c := NewContextForRoot(root)
		c.SetLimit("maxCollectionSize", 3)
		e := startEvaluation(c)
		_ = c.CheckGrowth(9)
		e.end()
	}
	if scans != 3 {
		t.Errorf("without a shared RootSizes, %d scans in 3 evaluations, want 3", scans)
	}
}

// countNodes cuenta los valores JSON que no son arreglos, con cuentas a mano:
// cadenas con comillas escapadas y una barra al final, unicode, espacios
// alrededor de los dos puntos, resourceType incluido y arreglos anidados.
func TestCountNodesByHand(t *testing.T) {
	for _, tc := range []struct {
		json string
		want int
	}{
		{`{}`, 1},
		{`{"a":1}`, 2},
		{`{"a":"x\"y"}`, 2},                    // la comilla escapada no cierra la cadena: raíz + valor
		{`{"a":"\\"}`, 2},                      // una barra: la comilla que sigue sí cierra
		{`{"a":"x\"y","b":"\\","c":1}`, 4},     // raíz + 3 valores
		{`{"k\"ey":1}`, 2},                     // un nombre de campo con comilla escapada
		{`{"é":"ñ","日":["本","語"]}`, 4},         // raíz + ñ + 2 elementos
		{"{ \"a\" : 1 , \"b\"\n:\t\"s\" }", 3}, // espacios alrededor de los dos puntos
		{`{"resourceType":"X","a":null}`, 3},   // resourceType y null cuentan
		{`{"a":[[1,2],[3]]}`, 4},               // los arreglos no, sus elementos sí
		{`{"a":"b:c","d":true,"e":false}`, 4},  // dos puntos dentro de una cadena
		{`{"a":{"b":{}}}`, 3},
		{`{"a":""}`, 2},
	} {
		if got := countNodes([]byte(tc.json)); got != tc.want {
			t.Errorf("countNodes(%s) = %d, want %d", tc.json, got, tc.want)
		}
	}
}

// Un contexto con un instante fijo por SetNow, sin Document: la evaluación
// sigue teniendo su caché del piso, así que varios sitios que pasan el límite
// escanean la raíz una sola vez.
func TestAFixedClockStillCachesTheFloorForTheEvaluation(t *testing.T) {
	root, err := types.JSONToCollection([]byte(growthDocH))
	if err != nil {
		t.Fatal(err)
	}
	scans := 0
	defer SetScanHook(func() { scans++ })()

	ctx := NewContextForRoot(root)
	ctx.SetLimit("maxCollectionSize", 3)
	ctx.SetNow(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	ev := startEvaluation(ctx)
	defer ev.end()
	for range 4 {
		if checkErr := ctx.CheckGrowth(8); checkErr != nil {
			t.Fatal(checkErr)
		}
		wantSizeError(t, "CheckGrowth(9)", ctx.CheckGrowth(9))
	}
	if scans != 1 {
		t.Errorf("%d scans in one evaluation with a fixed clock, want 1", scans)
	}
}
