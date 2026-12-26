(* ::Package:: *)
(* GoCompile: translation of typed Wolfram Language functions into Go source. *)
(* Loaded by GoLink.wl inside GoLink`Private`.                                *)
(* MIT License - see LICENSE.                                                  *)

(* The translated subset, as in Compile: numbers and Booleans, arithmetic,
   comparisons, logic, elementary functions, Module, If, Do, While, For and
   assignments. Every expression has a type known at translation time:
   "Integer" (int64), "Real" (float64), "Boolean" (bool) or "Null" (no value).
   Anything else stops the translation with GoCompileSource::unsupported:
   no Go code is better than wrong Go code.

   The expressions are walked held, as Hold[expr], so that symbols with a
   value in the session are never evaluated. *)

$gcTag = "GoLinkGoCompile";

(* GoCompileSource[{{x, _Real}, {n, _Integer}, ...}, body] as Compile: the
   arguments are held, so that the variables are never evaluated *)
Options[GoCompileSource] = {"Name" -> "Compiled"};
SetAttributes[GoCompileSource, HoldAll];

GoCompileSource[params_, body_, opts : OptionsPattern[]] := Module[{name, r},
  name = OptionValue[GoCompileSource, {opts}, "Name"];
  If[! (StringQ[name] && StringMatchQ[name, RegularExpression["[A-Z][A-Za-z0-9]*"]]),
   Message[GoCompileSource::name, name]; Return[$Failed]];
  r = Catch[
    Block[{$gcNames = {}},
     goProgram[Hold[params], Hold[body], name]],
    $gcTag];
  If[StringQ[r], r,
   Message[GoCompileSource::unsupported, r[[1]], r[[2]]]; $Failed]];

(* Pattern variables of rules (:>) inside the definitions below are named
   gc..., so that they never meet the names of the user's variables: the
   scoping of the Wolfram Language renames them in that case, and a rule
   can then stop working (see iterSpec).

   stops the translation: what is a HoldForm, why a string *)
gcFail[what_, why_String] := Throw[{what, why}, $gcTag];

(* ---------------------------------------------------------------------- *)
(* held pieces *)

(* Hold[h[a, b, ...]] or Hold[a, b, ...] -> {Hold[a], Hold[b], ...} *)
heldArgs[Hold[_[args___]]] := List @@ Map[Hold, Hold[args]];
heldSeq[Hold[args___]] := List @@ Map[Hold, Hold[args]];

SetAttributes[fullName, HoldAll];
fullName[s_Symbol] := Context[Unevaluated[s]] <> SymbolName[Unevaluated[s]];

holdForm[Hold[e_]] := HoldForm[e];

(* ---------------------------------------------------------------------- *)
(* Go names *)

$goReserved = {"break", "case", "chan", "const", "continue", "default", "defer",
   "else", "fallthrough", "for", "func", "go", "goto", "if", "import",
   "interface", "map", "package", "range", "return", "select", "struct",
   "switch", "type", "var", "math", "golink", "main", "float64", "int64",
   "bool", "min", "max", "len", "cap", "make", "append", "copy", "new", "clear",
   "true", "false", "nil", "gc", "context", "ctx", "stop", "err", "result", "rng", "gcRETURN"};

(* a new Go identifier from a Wolfram Language name, unique in the program *)
newName[base_String] := Module[{b, n = 1, name},
  b = StringReplace[base, Except[WordCharacter] -> "_"];
  If[b === "" || DigitQ[StringTake[b, 1]], b = "v" <> b];
  name = b;
  While[MemberQ[$goReserved, name] || MemberQ[$gcNames, name], name = b <> ToString[n++]];
  AppendTo[$gcNames, name];
  name];

goType["Integer"] = "int64";
goType["Real"] = "float64";
goType["Boolean"] = "bool";
goType["IntegerVector"] = "[]int64";
goType["RealVector"] = "[]float64";
goType["IntegerMatrix"] = "[][]int64";
goType["RealMatrix"] = "[][]float64";

(* lists: vectors and matrices of numbers *)
listOf["Integer"] = "IntegerVector";
listOf["Real"] = "RealVector";
listOf["IntegerVector"] = "IntegerMatrix";
listOf["RealVector"] = "RealMatrix";
listOf[_] = None;
elementOf["IntegerVector"] = "Integer";
elementOf["RealVector"] = "Real";
elementOf["IntegerMatrix"] = "IntegerVector";
elementOf["RealMatrix"] = "RealVector";
arrayQ[t_String] := StringEndsQ[t, "Vector" | "Matrix"];
arrayQ[_] := False;
rankOf[t_String] := Which[StringEndsQ[t, "Vector"], 1, StringEndsQ[t, "Matrix"], 2, True, 0];
realOf[t_String] := StringReplace[t, "Integer" -> "Real"];

indent[lines_List] := ("\t" <> #) & /@ lines;

(* ---------------------------------------------------------------------- *)
(* the program *)

goProgram[params_Hold, body_Hold, name_String] := Module[{env = <||>, sig = {}, v, lines, rt, loops},
  If[! MatchQ[params, Hold[_List]],
   gcFail[holdForm[params], "the arguments are a list: {{x, _Real}, {n, _Integer}, {v, _Real, 1}, ...}"]];
  Scan[
   Function[h,
    Module[{p = paramSpec[h], go},
     go = newName[p[[1]]];
     env = Append[env, p[[2]] -> <|"Go" -> go, "Type" -> p[[3]]|>];
     AppendTo[sig, {p[[1]], go <> " " <> goType[p[[3]]]}]]],
   heldArgs[params]];
  $gcReturns = {};
  v = val[body, env];
  If[v["Type"] === "Null",
   gcFail[holdForm[body], "the function must end with a value: a number, a Boolean or a list"]];
  (* the type of the result: of the last value and of every Return *)
  rt = resultType[If[v["Type"] === "Return", {}, {v["Type"]}], body];
  lines = Join[v["Pre"], If[v["Type"] === "Return", {}, {returnMarker[res[{}, v["Code"], v["Type"]]]}]];
  (* random numbers: one generator per call, seeded at random *)
  If[usesRandQ[lines], lines = Prepend[lines, "rng := gc.NewRand()"]];
  (* loops: the function takes the context of the call and stops when it is cancelled *)
  loops = AnyTrue[Flatten[lines], StringContainsQ[#, $gcCheck] &];
  lines = returnLines[Flatten[lines], rt, loops, body];
  lines = If[loops,
    Flatten[{
      "func " <> name <> "(" <> StringRiffle[Prepend[sig[[All, 2]], "ctx context.Context"], ", "] <> ") " <>
       "(result " <> goType[rt] <> ", err error) {",
      indent[Join[{"defer gc.Recover(&err)", "stop := gc.NewStop(ctx)"}, lines]],
      "}"}],
    Flatten[{
      "func " <> name <> "(" <> StringRiffle[sig[[All, 2]], ", "] <> ") " <> goType[rt] <> " {",
      indent[lines],
      "}"}]];
  StringRiffle[Flatten[{
     "// Code generated by GoLink GoCompile from a Wolfram Language function. DO NOT EDIT.",
     "",
     "package main",
     "",
     goImports[lines],
     "",
     lines,
     "",
     "func main() {",
     "\tgolink.Export(\"" <> name <> "\", " <> name <>
      If[sig === {}, "", ",\n\t\tgolink.Args(" <> StringRiffle[("\"" <> # <> "\"") & /@ sig[[All, 1]], ", "] <> ")"] <> ")",
     "\tgolink.Run()",
     "}",
     ""}], "\n"]];

(* the check that every loop makes at each iteration: it leaves the function
   when the call is cancelled (Abort Evaluation, TimeConstrained, TimeConstraint) *)
$gcCheck = "stop.Check()";

(* The imports of the program: Go refuses unused ones, so math and the helpers
   (package gocompile of the golink module, as gc) only when the function uses
   them. No variable is called math or gc (both are reserved), and \b leaves
   out names that only end with them. *)
goImports[lines_List] := With[{code = StringRiffle[lines, "\n"]},
   Flatten[{
     "import (",
     Which[
      StringContainsQ[code, "context."] && StringContainsQ[code, RegularExpression["\\bmath\\."]],
      {"\t\"context\"", "\t\"math\"", ""},
      StringContainsQ[code, "context."], {"\t\"context\"", ""},
      StringContainsQ[code, RegularExpression["\\bmath\\."]], {"\t\"math\"", ""},
      True, {}],
     "\t\"github.com/GianlucaProia/golink\"",
     If[StringContainsQ[code, RegularExpression["\\bgc\\."]], "\tgc \"github.com/GianlucaProia/golink/gocompile\"", {}],
     ")"}]];

(* {Wolfram Language name, key in the environment, type} of an argument:
   {x, _Real}, {n, _Integer}, {v, _Real, 1}, {m, _Integer, 2} *)
paramSpec[Hold[{gcSym_Symbol, gcType_}]] := {SymbolName[Unevaluated[gcSym]], fullName[gcSym], paramType[Hold[gcType], 0]};
paramSpec[Hold[{gcSym_Symbol, gcType_, gcRank_Integer}]] := {SymbolName[Unevaluated[gcSym]], fullName[gcSym], paramType[Hold[gcType], gcRank]};
paramSpec[h_] := gcFail[holdForm[h], "give every argument a type: {x, _Real}, {n, _Integer}, {v, _Real, 1} or {m, _Real, 2}"];

paramType[Hold[Verbatim[_Real]], rank_] := withRank["Real", rank];
paramType[Hold[Verbatim[_Integer]], rank_] := withRank["Integer", rank];
paramType[h_, _] := gcFail[holdForm[h], "the supported argument types are _Real and _Integer"];
withRank[t_, 0] := t;
withRank[t_, 1] := listOf[t];
withRank[t_, 2] := listOf[listOf[t]];
withRank[_, rank_] := gcFail[HoldForm[rank], "the supported ranks are 0, 1 and 2"];

(* ---------------------------------------------------------------------- *)
(* values: val[Hold[expr], env] -> <|"Pre" -> statements to run first,
   "Code" -> Go expression, "Type" -> type|> *)

res[pre_List, code_String, type_String] := <|"Pre" -> pre, "Code" -> code, "Type" -> type|>;

val[Hold[n_Integer], _] := If[Abs[n] < 2^63,
   res[{}, If[n < 0, "(" <> ToString[n] <> ")", ToString[n]], "Integer"],
   gcFail[HoldForm[n], "the integer does not fit in int64"]];

val[Hold[r_Real], _] := res[{}, realLiteral[r], "Real"];

val[h : Hold[s_Symbol], env_] := Switch[fullName[s],
   "System`True", res[{}, "true", "Boolean"],
   "System`False", res[{}, "false", "Boolean"],
   "System`Pi", res[{}, "math.Pi", "Real"],
   "System`E", res[{}, "math.E", "Real"],
   "System`Null", res[{}, "", "Null"],
   _, If[KeyExistsQ[env, fullName[s]],
    res[{}, env[fullName[s], "Go"], env[fullName[s], "Type"]],
    gcFail[holdForm[h], "unknown variable: declare it in Module or as an argument"]]];

val[h : Hold[f_Symbol[___]], env_] :=
  If[Context[Unevaluated[f]] === "System`",
   valCall[SymbolName[Unevaluated[f]], h, env],
   gcFail[holdForm[h], "not a built-in function"]];

val[h_, _] := gcFail[holdForm[h], "not supported by GoCompile"];

realLiteral[r_Real] := Module[{s = StringReplace[ToString[N[r], InputForm], "*^" -> "e"]},
  If[! StringContainsQ[s, "." | "e"], s = s <> ".0"];
  If[StringStartsQ[s, "-"], "(" <> s <> ")", s]];

(* conversions between numeric types *)
numericQ[v_] := MemberQ[{"Integer", "Real"}, v["Type"]];
toReal[v_] := Which[
   v["Type"] === "Real", v["Code"],
   StringMatchQ[v["Code"], DigitCharacter ..], v["Code"] <> ".0",
   True, "float64(" <> v["Code"] <> ")"];
convert[v_, t_String, h_] := Which[
   v["Type"] === t, v["Code"],
   t === "Real" && v["Type"] === "Integer", toReal[v],
   t === "RealVector" && v["Type"] === "IntegerVector", "gc.ToRealV(" <> v["Code"] <> ")",
   t === "RealMatrix" && v["Type"] === "IntegerMatrix", "gc.ToRealM(" <> v["Code"] <> ")",
   True, gcFail[holdForm[h], "a " <> v["Type"] <> " where a " <> t <> " is needed"]];
commonType[vs_List] := If[MemberQ[#["Type"] & /@ vs, "Real"], "Real", "Integer"];

requireNumeric[vs_List, h_] := Scan[
   If[! numericQ[#], gcFail[holdForm[h], "the arguments must be numbers"]] &, vs];
requireBoolean[vs_List, h_] := Scan[
   If[#["Type"] =!= "Boolean", gcFail[holdForm[h], "the arguments must be Booleans"]] &, vs];

vals[hs_List, env_] := val[#, env] & /@ hs;
pres[vs_List] := Join @@ (#["Pre"] & /@ vs);

(* a + b + ..., a * b * ...: same type for all, Real if any is Real *)
arith[op_String, vs_List, h_] := Module[{t},
  requireNumeric[vs, h];
  t = commonType[vs];
  res[pres[vs], "(" <> StringRiffle[convert[#, t, h] & /@ vs, op] <> ")", t]];

valCall[name_String, h_, env_] := Module[{hs = heldArgs[h], vs, n},
  n = Length[hs];
  Switch[name,
   "Plus", plusValue[vals[hs, env], h],
   "Times", times[hs, h, env],
   "Power", If[n == 2, power[hs, h, env], gcFail[holdForm[h], "Power needs two arguments"]],
   "Sqrt" | "Exp" | "Sin" | "Cos" | "Tan" | "ArcSin" | "ArcCos" | "Sinh" | "Cosh" | "Tanh",
   math1[name, hs, h, env],
   "Log", Switch[n,
    1, math1["Log", hs, h, env],
    2, Module[{b = val[hs[[1]], env], x = val[hs[[2]], env]},
      requireNumeric[{b, x}, h];
      res[pres[{b, x}], "(math.Log(" <> toReal[x] <> ") / math.Log(" <> toReal[b] <> "))", "Real"]],
    _, gcFail[holdForm[h], "Log needs one or two arguments"]],
   "ArcTan", Switch[n,
    1, math1["ArcTan", hs, h, env],
    2, Module[{x = val[hs[[1]], env], y = val[hs[[2]], env]},
      requireNumeric[{x, y}, h];
      res[pres[{x, y}], "math.Atan2(" <> toReal[y] <> ", " <> toReal[x] <> ")", "Real"]],
    _, gcFail[holdForm[h], "ArcTan needs one or two arguments"]],
   "Abs", one[hs, h, env, Function[v,
     Which[
      arrayQ[v["Type"]],
      res[v["Pre"], If[rankOf[v["Type"]] == 1, "gc.Vmap(", "gc.Mmap("] <>
        If[MemberQ[{"IntegerVector", "IntegerMatrix"}, v["Type"]], "gc.AbsInt, ", "math.Abs, "] <> v["Code"] <> ")", v["Type"]],
      v["Type"] === "Integer", res[v["Pre"], "gc.AbsInt(" <> v["Code"] <> ")", "Integer"],
      True, requireNumeric[{v}, h]; res[v["Pre"], "math.Abs(" <> v["Code"] <> ")", "Real"]]]],
   "Floor" | "Ceiling" | "Round", one[hs, h, env, Function[v,
     If[v["Type"] === "Integer", v,
      requireNumeric[{v}, h];
      res[v["Pre"], "int64(math." <> (name /. {"Floor" -> "Floor", "Ceiling" -> "Ceil", "Round" -> "RoundToEven"}) <>
         "(" <> v["Code"] <> "))", "Integer"]]]],
   "N", one[hs, h, env, Function[v, requireNumeric[{v}, h]; res[v["Pre"], toReal[v], "Real"]]],
   "Min" | "Max", Module[{t},
    vs = vals[hs, env];
    If[vs === {}, gcFail[holdForm[h], name <> " needs arguments"]];
    Which[
     (* the largest or smallest element of a vector *)
     Length[vs] == 1 && rankOf[vs[[1, "Type"]]] == 1,
     res[vs[[1, "Pre"]], "gc." <> name <> "V(" <> vs[[1, "Code"]] <> ")", elementOf[vs[[1, "Type"]]]],
     Length[vs] == 1, requireNumeric[vs, h]; First[vs],
     True,
     requireNumeric[vs, h];
     t = commonType[vs];
     res[pres[vs], ToLowerCase[name] <> "(" <> StringRiffle[convert[#, t, h] & /@ vs, ", "] <> ")", t]]],
   "Mod" | "Quotient", Module[{t},
    If[n != 2, gcFail[holdForm[h], name <> " needs two arguments"]];
    vs = vals[hs, env];
    requireNumeric[vs, h];
    t = commonType[vs];
    Which[
     name === "Mod" && t === "Integer",
     res[pres[vs], "gc.ModInt(" <> vs[[1, "Code"]] <> ", " <> vs[[2, "Code"]] <> ")", "Integer"],
     name === "Mod",
     res[pres[vs], "gc.ModReal(" <> toReal[vs[[1]]] <> ", " <> toReal[vs[[2]]] <> ")", "Real"],
     t === "Integer",
     res[pres[vs], "gc.QuotInt(" <> vs[[1, "Code"]] <> ", " <> vs[[2, "Code"]] <> ")", "Integer"],
     True,
     res[pres[vs], "int64(math.Floor(" <> toReal[vs[[1]]] <> " / " <> toReal[vs[[2]]] <> "))", "Integer"]]],
   "Less" | "LessEqual" | "Greater" | "GreaterEqual" | "Equal" | "Unequal",
   compare[name, hs, h, env],
   "And" | "Or", (
    vs = vals[hs, env];
    requireBoolean[vs, h];
    res[pres[vs], "(" <> StringRiffle[#["Code"] & /@ vs, If[name === "And", " && ", " || "]] <> ")", "Boolean"]),
   "Not", one[hs, h, env, Function[v,
     requireBoolean[{v}, h]; res[v["Pre"], "!" <> v["Code"], "Boolean"]]],
   "Boole", one[hs, h, env, Function[v,
     requireBoolean[{v}, h]; res[v["Pre"], "gc.Boole(" <> v["Code"] <> ")", "Integer"]]],
   "If", ifValue[hs, h, env],
   "Which", whichValue[hs, h, env],
   "Switch", switchValue[hs, h, env],
   "Return", returnValue[hs, h, env],
   "Module", moduleValue[hs, h, env],
   "CompoundExpression", Module[{pre = Join @@ (stmt[#, env] & /@ Most[hs]), last = val[Last[hs], env]},
    res[Join[pre, last["Pre"]], last["Code"], last["Type"]]],
   "Set" | "AddTo" | "SubtractFrom" | "TimesBy" | "DivideBy", Module[{pre = stmt[h, env], var = val[First[hs], env]},
    res[pre, var["Code"], var["Type"]]],
   "List", listValue[hs, h, env],
   "Part", partValue[hs, h, env],
   "Length", one[hs, h, env, Function[v,
     If[! arrayQ[v["Type"]], gcFail[holdForm[h], "Length of something that is not a list"]];
     res[v["Pre"], "int64(len(" <> v["Code"] <> "))", "Integer"]]],
   "Total", one[hs, h, env, Function[v,
     Switch[rankOf[v["Type"]],
      1, res[v["Pre"], "gc.Sum(" <> v["Code"] <> ")", elementOf[v["Type"]]],
      2, res[v["Pre"], "gc.SumM(" <> v["Code"] <> ")", elementOf[v["Type"]]],
      _, gcFail[holdForm[h], "Total of a vector or of a matrix"]]]],
   "Mean" | "Variance" | "StandardDeviation" | "Norm", one[hs, h, env, Function[v,
     If[rankOf[v["Type"]] != 1, gcFail[holdForm[h], name <> " of a vector"]];
     res[v["Pre"], "gc." <> name <> "(" <> v["Code"] <> ")", "Real"]]],
   "Accumulate" | "Differences" | "Reverse" | "Sort", one[hs, h, env, Function[v,
     If[rankOf[v["Type"]] != 1, gcFail[holdForm[h], name <> " of a vector"]];
     res[v["Pre"], "gc." <> name <> "(" <> v["Code"] <> ")", v["Type"]]]],
   "Range", rangeValue[hs, h, env],
   "Transpose", one[hs, h, env, Function[v,
     If[rankOf[v["Type"]] != 2, gcFail[holdForm[h], "Transpose of a matrix"]];
     res[v["Pre"], "gc.Transpose(" <> v["Code"] <> ")", v["Type"]]]],
   "Dimensions", one[hs, h, env, Function[v,
     If[! arrayQ[v["Type"]], gcFail[holdForm[h], "Dimensions of a vector or of a matrix"]];
     res[v["Pre"], If[rankOf[v["Type"]] == 1, "gc.DimsV(", "gc.DimsM("] <> v["Code"] <> ")", "IntegerVector"]]],
   "IdentityMatrix", one[hs, h, env, Function[v,
     If[v["Type"] =!= "Integer", gcFail[holdForm[h], "IdentityMatrix[n] with an integer n"]];
     res[v["Pre"], "gc.Identity(" <> v["Code"] <> ")", "IntegerMatrix"]]],
   "Dot", dotValue[hs, h, env],
   "ConstantArray", constantArrayValue[hs, h, env],
   "Table", tableValue[hs, h, env, False],
   "ParallelTable", tableValue[hs, h, env, True],
   "RandomReal" | "RandomInteger" | "RandomVariate", randomValue[name, hs, h, env],
   "SeedRandom", gcFail[holdForm[h], "SeedRandom has no value: use it before the random numbers, as in SeedRandom[s]; RandomReal[1, n]"],
   "Do" | "While" | "For" | "Increment" | "PreIncrement" | "Decrement" | "PreDecrement" | "Break" | "Continue",
   gcFail[holdForm[h], name <> " has no value: end with the result, as in Module[{s = 0.}, Do[...]; s]"],
   _, gcFail[holdForm[h], name <> " is not supported by GoCompile"]]];

(* Range[n], Range[a, b], Range[a, b, d]: integers, or reals if any bound is real *)
rangeValue[hs_List, h_, env_] := Module[{vs = vals[hs, env], unit = res[{}, "1", "Integer"], args, t},
  args = Switch[Length[vs],
    1, {unit, vs[[1]], unit},
    2, Append[vs, unit],
    3, vs,
    _, gcFail[holdForm[h], "Range[n], Range[a, b] or Range[a, b, d]"]];
  requireNumeric[args, h];
  t = commonType[args];
  res[pres[vs], If[t === "Integer", "gc.RangeInt(", "gc.RangeReal("] <>
    StringRiffle[convert[#, t, h] & /@ args, ", "] <> ")", listOf[t]]];

(* a + b + ...: elementwise with vectors *)
plusValue[vs_List, h_] := If[NoneTrue[vs, arrayQ[#["Type"]] &],
   arith[" + ", vs, h],
   arrayArith["add", vs, h]];

(* Plus or Times with vectors or matrices: the lists elementwise (all of the
   same rank), the numbers combined first and applied to every element *)
arrayArith[op_String, vs_List, h_] := Module[{arrs, scals, ranks, real, at, st, vv, sv, code, sc},
  arrs = Select[vs, arrayQ[#["Type"]] &];
  scals = Select[vs, ! arrayQ[#["Type"]] &];
  requireNumeric[scals, h];
  ranks = Union[rankOf[#["Type"]] & /@ arrs];
  If[Length[ranks] > 1, gcFail[holdForm[h], "a matrix and a vector in the same Plus or Times are not supported"]];
  real = AnyTrue[vs, MemberQ[{"Real", "RealVector", "RealMatrix"}, #["Type"]] &];
  st = If[real, "Real", "Integer"];
  at = If[ranks === {1}, listOf[st], listOf[listOf[st]]];
  (* gc.Vadd, gc.VaddS, gc.Vmul, gc.VmulS, and gc.Madd... for matrices *)
  vv = If[ranks === {1}, "gc.V", "gc.M"] <> op;
  sv = vv <> "S";
  code = Fold[vv <> "(" <> #1 <> ", " <> convert[#2, at, h] <> ")" &, convert[First[arrs], at, h], Rest[arrs]];
  If[scals =!= {},
   sc = If[op === "add", arith[" + ", scals, h], arith[" * ", scals, h]];
   code = sv <> "(" <> goType[st] <> "(" <> convert[sc, st, h] <> "), " <> code <> ")"];
  res[pres[vs], code, at]];

(* {a, b, ...}: a vector of numbers or a matrix of vectors *)
listValue[hs_List, h_, env_] := Module[{vs = vals[hs, env], t},
  If[vs === {}, gcFail[holdForm[h], "an empty list has no type: use Table or ConstantArray"]];
  t = Which[
    AllTrue[vs, numericQ], commonType[vs],
    AllTrue[vs, rankOf[#["Type"]] == 1 &], If[AnyTrue[vs, #["Type"] === "RealVector" &], "RealVector", "IntegerVector"],
    True, gcFail[holdForm[h], "the elements of a list must be numbers, or lists of numbers"]];
  res[pres[vs], goType[listOf[t]] <> "{" <> StringRiffle[convert[#, t, h] & /@ vs, ", "] <> "}", listOf[t]]];

identifierQ[code_String] := StringMatchQ[code, RegularExpression["[A-Za-z_][A-Za-z0-9_]*"]];

(* the code of part idx of the list a: indices from 1, negative from the end *)
partCode[a_, idx_List, h_] := Module[{code = a["Code"], t = a["Type"]},
  Scan[
   Function[k,
    If[k["Type"] =!= "Integer", gcFail[holdForm[h], "the indices of Part must be integers"]];
    If[! arrayQ[t], gcFail[holdForm[h], "Part of something that is not a list, or too many indices"]];
    code = code <> "[gc.Ix(" <> k["Code"] <> ", len(" <> code <> "))]";
    t = elementOf[t]],
   idx];
  {code, t}];

partValue[hs_List, h_, env_] := Module[{a, idx, pre, tmp, code, t},
  If[Length[hs] < 2, gcFail[holdForm[h], "Part needs a list and indices"]];
  a = val[First[hs], env];
  idx = vals[Rest[hs], env];
  pre = Join[a["Pre"], pres[idx]];
  If[! arrayQ[a["Type"]], gcFail[holdForm[h], "Part of something that is not a list"]];
  (* a list computed by an expression is computed once *)
  If[! identifierQ[a["Code"]],
   tmp = newName["part"];
   pre = Join[pre, {"var " <> tmp <> " " <> goType[a["Type"]] <> " = " <> a["Code"]}];
   a = res[{}, tmp, a["Type"]]];
  {code, t} = partCode[a, idx, h];
  res[pre, code, t]];

(* a . b: vector . vector, matrix . vector, vector . matrix, matrix . matrix *)
dotValue[hs_List, h_, env_] := Module[{x, y, real, cx, cy, f, t},
  If[Length[hs] != 2, gcFail[holdForm[h], "Dot of two lists"]];
  {x, y} = vals[hs, env];
  If[rankOf[x["Type"]] == 0 || rankOf[y["Type"]] == 0,
   gcFail[holdForm[h], "Dot of two lists (for numbers use *)"]];
  real = StringStartsQ[x["Type"], "Real"] || StringStartsQ[y["Type"], "Real"];
  {cx, cy} = If[real, {convert[x, realOf[x["Type"]], h], convert[y, realOf[y["Type"]], h]}, {x["Code"], y["Code"]}];
  {f, t} = Switch[{rankOf[x["Type"]], rankOf[y["Type"]]},
    {1, 1}, {"gc.Dot", "Real"},
    {2, 1}, {"gc.MulMV", "RealVector"},
    {1, 2}, {"gc.MulVM", "RealVector"},
    {2, 2}, {"gc.MulMM", "RealMatrix"}];
  res[Join[x["Pre"], y["Pre"]], f <> "(" <> cx <> ", " <> cy <> ")", If[real, t, StringReplace[t, "Real" -> "Integer"]]]];

(* ConstantArray[c, n] and ConstantArray[c, {n, m}] *)
constantArrayValue[hs_List, h_, env_] := Module[{c, dims, sc},
  If[Length[hs] != 2, gcFail[holdForm[h], "ConstantArray[c, n] or ConstantArray[c, {n, m}]"]];
  c = val[hs[[1]], env];
  requireNumeric[{c}, h];
  dims = Replace[hs[[2]], {
     Hold[{gcA_, gcB_}] :> vals[{Hold[gcA], Hold[gcB]}, env],
     gcOther_ :> {val[gcOther, env]}}];
  Scan[If[#["Type"] =!= "Integer", gcFail[holdForm[h], "the dimensions of ConstantArray must be integers"]] &, dims];
  sc = goType[c["Type"]] <> "(" <> c["Code"] <> ")";
  If[Length[dims] == 1,
   res[Join[c["Pre"], pres[dims]], "gc.ConstV(" <> sc <> ", " <> dims[[1, "Code"]] <> ")", listOf[c["Type"]]],
   res[Join[c["Pre"], pres[dims]], "gc.ConstM(" <> sc <> ", " <> dims[[1, "Code"]] <> ", " <> dims[[2, "Code"]] <> ")",
    listOf[listOf[c["Type"]]]]]];

(* the value of a list assigned to a variable: a copy when it is another
   variable or a part of it, since in the Wolfram Language lists are values *)
copied[code_String, t_String] := If[arrayQ[t] && StringMatchQ[code, RegularExpression["[A-Za-z_][A-Za-z0-9_]*(\\[.*\\])?"]],
   If[rankOf[t] == 2, "gc.CloneM(", "gc.Clone("] <> code <> ")",
   code];

(* a function of one argument *)
one[hs_List, h_, env_, f_] := If[Length[hs] == 1, f[val[First[hs], env]],
   gcFail[holdForm[h], "one argument is needed"]];

math1[name_String, hs_List, h_, env_] := one[hs, h, env, Function[v,
   With[{f = "math." <> (name /. {"ArcSin" -> "Asin", "ArcCos" -> "Acos", "ArcTan" -> "Atan"})},
    If[arrayQ[v["Type"]],
     (* listable: the function on every element *)
     listable[f, v, h],
     requireNumeric[{v}, h];
     res[v["Pre"], f <> "(" <> toReal[v] <> ")", "Real"]]]]];

(* a * b / c: factors Power[x, -1] go to the denominator, -1 changes the sign *)
times[hs_List, h_, env_] := Module[{num = {}, den = {}, neg = False, vn, vd, t, code},
  Scan[Replace[#, {
      Hold[-1] :> (neg = ! neg),
      Hold[Power[gcBase_, -1]] :> AppendTo[den, Hold[gcBase]],
      Hold[Power[gcBase_, gcExp_Integer /; gcExp < -1]] :> With[{m = -gcExp}, AppendTo[den, Hold[Power[gcBase, m]]]],
      gcOther_ :> AppendTo[num, gcOther]}] &, hs];
  vn = vals[num, env];
  vd = vals[den, env];
  If[AnyTrue[Join[vn, vd], arrayQ[#["Type"]] &],
   (* with lists: a / b is a times the reciprocals of b, elementwise *)
   Return[With[{da = Select[vd, arrayQ[#["Type"]] &], ds = Select[vd, ! arrayQ[#["Type"]] &]},
     With[{a = arrayArith["mul",
         Join[vn,
          recipValue[#, h] & /@ da,
          If[neg, {res[{}, "(-1)", "Integer"]}, {}],
          If[ds === {}, {}, {res[{}, "1.0 / (" <> StringRiffle[toReal /@ ds, " * "] <> ")", "Real"]}]], h]},
      res[Join[pres[vd], a["Pre"]], a["Code"], a["Type"]]]]]];
  requireNumeric[Join[vn, vd], h];
  Which[
   vd === {} && vn === {}, {t, code} = {"Integer", "1"},
   vd === {}, t = commonType[vn]; code = StringRiffle[convert[#, t, h] & /@ vn, " * "],
   True, t = "Real";
   code = If[vn === {}, "1.0", StringRiffle[toReal /@ vn, " * "]] <> " / " <>
     If[Length[vd] == 1, toReal[First[vd]], "(" <> StringRiffle[toReal /@ vd, " * "] <> ")"]];
  res[Join[pres[vn], pres[vd]], If[neg, "(-(" <> code <> "))", "(" <> code <> ")"], t]];

(* x^2 and x^3 as products, E^x as math.Exp, n^k with a literal k >= 0
   for integers, math.Pow otherwise *)
power[{hb_, he_}, h_, env_] := Module[{b, e},
  If[hb === Hold[E],
   e = val[he, env];
   If[arrayQ[e["Type"]], Return[listable["math.Exp", e, h]]];
   requireNumeric[{e}, h];
   Return[res[e["Pre"], "math.Exp(" <> toReal[e] <> ")", "Real"]]];
  b = once[val[hb, env]];
  If[arrayQ[b["Type"]] || ! MatchQ[he, Hold[_Integer]] && arrayQ[(e = val[he, env])["Type"]],
   Return[arrayPower[b, he, h, env]]];
  requireNumeric[{b}, h];
  Which[
   he === Hold[2], res[b["Pre"], "(" <> b["Code"] <> " * " <> b["Code"] <> ")", b["Type"]],
   he === Hold[3], res[b["Pre"], "(" <> b["Code"] <> " * " <> b["Code"] <> " * " <> b["Code"] <> ")", b["Type"]],
   he === Hold[-1], res[b["Pre"], "(1.0 / " <> toReal[b] <> ")", "Real"],
   MatchQ[he, Hold[_Integer?NonNegative]] && b["Type"] === "Integer",
   res[b["Pre"], "gc.Ipow(" <> b["Code"] <> ", " <> ToString[First[he]] <> ")", "Integer"],
   True, e = val[he, env]; requireNumeric[{e}, h];
   res[Join[b["Pre"], e["Pre"]], "math.Pow(" <> toReal[b] <> ", " <> toReal[e] <> ")", "Real"]]];

(* the reciprocals of a list, for a / b *)
recipValue[v_, h_] := If[rankOf[v["Type"]] == 1,
   res[v["Pre"], "gc.Vrecip(" <> convert[v, "RealVector", h] <> ")", "RealVector"],
   res[v["Pre"], "gc.Mrecip(" <> convert[v, "RealMatrix", h] <> ")", "RealMatrix"]];

(* a real function on every element of a vector or matrix *)
listable[f_String, v_, h_] := If[rankOf[v["Type"]] == 1,
   res[v["Pre"], "gc.Vmap(" <> f <> ", " <> convert[v, "RealVector", h] <> ")", "RealVector"],
   res[v["Pre"], "gc.Mmap(" <> f <> ", " <> convert[v, "RealMatrix", h] <> ")", "RealMatrix"]];

(* a list computed once in a variable when its code is used twice *)
bound[v_] := If[identifierQ[v["Code"]], v,
   With[{tmp = newName["list"]},
    res[Append[v["Pre"], "var " <> tmp <> " " <> goType[v["Type"]] <> " = " <> v["Code"]], tmp, v["Type"]]]];

(* powers with lists, elementwise: v^k, s^v, v^w *)
arrayPower[b0_, he_, h_, env_] := Module[{b = b0, e, vm, real},
  e = val[he, env];
  vm = If[rankOf[If[arrayQ[b["Type"]], b, e]["Type"]] == 1, "V", "M"];
  real = If[vm === "V", "RealVector", "RealMatrix"];
  Which[
   arrayQ[b["Type"]] && ! arrayQ[e["Type"]],
   requireNumeric[{e}, h];
   Which[
    he === Hold[-1], recipValue[b, h],
    he === Hold[2], b = bound[b]; res[b["Pre"], "gc." <> vm <> "mul(" <> b["Code"] <> ", " <> b["Code"] <> ")", b["Type"]],
    MatchQ[he, Hold[_Integer?NonNegative]] && MemberQ[{"IntegerVector", "IntegerMatrix"}, b["Type"]],
    res[b["Pre"], "gc." <> vm <> "ipowS(" <> b["Code"] <> ", " <> ToString[First[he]] <> ")", b["Type"]],
    True, res[Join[b["Pre"], e["Pre"]], "gc." <> vm <> "powS(" <> convert[b, real, h] <> ", " <> toReal[e] <> ")", real]],
   ! arrayQ[b["Type"]],
   requireNumeric[{b}, h];
   res[Join[b["Pre"], e["Pre"]], "gc.Spow" <> vm <> "(" <> toReal[b] <> ", " <> convert[e, real, h] <> ")", real],
   rankOf[b["Type"]] == rankOf[e["Type"]],
   res[Join[b["Pre"], e["Pre"]], "gc." <> vm <> "pow(" <> convert[b, real, h] <> ", " <> convert[e, real, h] <> ")", real],
   True, gcFail[holdForm[h], "Power of a matrix and a vector"]]];

(* a < b < c is a < b && b < c *)
compare[name_String, hs_List, h_, env_] := Module[{vs = once /@ vals[hs, env], op, pairs},
  If[Length[vs] < 2, gcFail[holdForm[h], name <> " needs two arguments or more"]];
  op = name /. {"Less" -> " < ", "LessEqual" -> " <= ", "Greater" -> " > ",
     "GreaterEqual" -> " >= ", "Equal" -> " == ", "Unequal" -> " != "};
  If[name === "Unequal" && Length[vs] > 2, gcFail[holdForm[h], "Unequal with more than two arguments"]];
  pairs = Function[{a, b},
     If[a["Type"] === "Boolean" && b["Type"] === "Boolean" && MemberQ[{"Equal", "Unequal"}, name],
      a["Code"] <> op <> b["Code"],
      requireNumeric[{a, b}, h];
      With[{t = commonType[{a, b}]}, convert[a, t, h] <> op <> convert[b, t, h]]]] @@@ Partition[vs, 2, 1];
  res[pres[vs], "(" <> StringRiffle[pairs, " && "] <> ")", "Boolean"]];

(* If as a value: a variable set in both branches *)
ifValue[hs_List, h_, env_] := Module[{c, a, b, t, r},
  If[Length[hs] != 3, gcFail[holdForm[h], "If used as a value needs both branches: If[test, then, else]"]];
  c = val[hs[[1]], env];
  requireBoolean[{c}, h];
  a = val[hs[[2]], env];
  b = val[hs[[3]], env];
  t = branchType[{a, b}, "If", h];
  If[t === "Null", gcFail[holdForm[h], "If used as a value has no value"]];
  If[t === "Return",
   Return[res[Join[c["Pre"], {"if " <> c["Code"] <> " {"}, indent[a["Pre"]], {"} else {"}, indent[b["Pre"]], {"}"}],
     "", "Return"]]];
  r = newName["r"];
  res[Join[c["Pre"], {"var " <> r <> " " <> goType[t], "if " <> c["Code"] <> " {"},
    indent[assignBranch[a, r, t, h]],
    {"} else {"},
    indent[assignBranch[b, r, t, h]],
    {"}"}], r, t]];

(* Module[{x = init, ...}, body]: every variable needs an initial value, which
   gives its type; the initial values are evaluated outside the Module *)
moduleScope[hs_List, h_, env_] := Module[{decls, pre = {}, inner = env},
  If[Length[hs] != 2, gcFail[holdForm[h], "Module[{x = init, ...}, body]"]];
  decls = Replace[First[hs], {
     Hold[gcList_List] :> heldArgs[Hold[gcList]],
     _ :> gcFail[holdForm[h], "Module[{x = init, ...}, body]"]}];
  Scan[
   Function[d,
    Replace[d, {
      Hold[Set[gcSym_Symbol, gcInit_]] :> Module[{v = val[Hold[gcInit], env], go},
        If[v["Type"] === "Null", gcFail[holdForm[d], "the initial value has no type"]];
        go = newName[SymbolName[Unevaluated[gcSym]]];
        pre = Join[pre, v["Pre"], {"var " <> go <> " " <> goType[v["Type"]] <> " = " <> copied[v["Code"], v["Type"]], "_ = " <> go}];
        inner = Append[inner, fullName[gcSym] -> <|"Go" -> go, "Type" -> v["Type"]|>]],
      _ :> gcFail[holdForm[d], "give the variable an initial value, which sets its type: {x = 0.}"]}]],
   decls];
  {pre, inner, Last[hs]}];

moduleValue[hs_List, h_, env_] := Module[{pre, inner, body, v},
  {pre, inner, body} = moduleScope[hs, h, env];
  v = val[body, inner];
  res[Join[pre, v["Pre"]], v["Code"], v["Type"]]];

(* ---------------------------------------------------------------------- *)
(* random numbers: the generator rng of the call (gc.Rand), declared at the
   start of the function when it is used. Separate definitions, not rules
   inside randomValue: see iterSpec. *)

(* a value whose code appears twice in the Go code (x^2 as x * x, the middle
   of a < b < c) is first put in a variable if it draws random numbers, so
   that it is drawn once *)
once[v_] := If[identifierQ[v["Code"]] || ! usesRandQ[{v["Code"]}], v,
   With[{tmp = newName["r"]},
    res[Append[v["Pre"], "var " <> tmp <> " " <> goType[v["Type"]] <> " = " <> v["Code"]], tmp, v["Type"]]]];

usesRandQ[lines_List] := AnyTrue[Flatten[lines], StringContainsQ[#, RegularExpression["\\brng\\."]] &];

(* the range of RandomReal and RandomInteger: {a, b}, or b for {0, b} *)
randomRange[Hold[{gcA_, gcB_}], env_] := vals[{Hold[gcA], Hold[gcB]}, env];
randomRange[Hold[gcB_], env_] := {res[{}, "0", "Integer"], val[Hold[gcB], env]};
(* the dimensions: n, {n} or {n, m} *)
randomDims[Hold[{gcN_, gcM_}], env_] := vals[{Hold[gcN], Hold[gcM]}, env];
randomDims[Hold[{gcN_}], env_] := vals[{Hold[gcN]}, env];
randomDims[Hold[gcN_], env_] := {val[Hold[gcN], env]};
(* the distribution of RandomVariate: {method of gc.Rand, its two parameters} *)
randomDist[Hold[NormalDistribution[]], _] := {"Normal", res[{}, "0.0", "Real"], res[{}, "1.0", "Real"]};
randomDist[Hold[NormalDistribution[gcM_, gcS_]], env_] := Prepend[vals[{Hold[gcM], Hold[gcS]}, env], "Normal"];
randomDist[Hold[UniformDistribution[]], _] := {"Real", res[{}, "0.0", "Real"], res[{}, "1.0", "Real"]};
randomDist[Hold[UniformDistribution[{gcA_, gcB_}]], env_] := Prepend[vals[{Hold[gcA], Hold[gcB]}, env], "Real"];
randomDist[h_, _] := gcFail[holdForm[h], "RandomVariate supports NormalDistribution[m, s] and UniformDistribution[{a, b}]"];

(* RandomReal[], RandomReal[{a, b}], RandomReal[b], with n or {n, m} after;
   the same for RandomInteger (default {0, 1}); RandomVariate[dist, ...] *)
randomValue[name_String, hs_List, h_, env_] := Module[{kind, range, dims, t, d},
  If[Length[hs] > 2, gcFail[holdForm[h], name <> "[range] or " <> name <> "[range, n] or " <> name <> "[range, {n, m}]"]];
  {kind, range} = Switch[name,
    "RandomReal", {"Real", If[hs === {}, {res[{}, "0.0", "Real"], res[{}, "1.0", "Real"]}, randomRange[hs[[1]], env]]},
    "RandomInteger", {"Integer", If[hs === {}, {res[{}, "0", "Integer"], res[{}, "1", "Integer"]}, randomRange[hs[[1]], env]]},
    "RandomVariate", (
     If[hs === {}, gcFail[holdForm[h], "RandomVariate[dist] or RandomVariate[dist, n]"]];
     d = randomDist[hs[[1]], env];
     {First[d], Rest[d]})];
  requireNumeric[range, h];
  t = If[kind === "Integer", "Integer", "Real"];
  If[t === "Integer" && ! AllTrue[range, #["Type"] === "Integer" &],
   gcFail[holdForm[h], "the range of RandomInteger must be integers (for reals use RandomReal)"]];
  dims = If[Length[hs] == 2, randomDims[hs[[2]], env], {}];
  If[! AllTrue[dims, #["Type"] === "Integer" &], gcFail[holdForm[h], "the dimensions must be integers: n or {n, m}"]];
  res[pres[Join[range, dims]],
   "rng." <> kind <> {"", "V", "M"}[[Length[dims] + 1]] <> "(" <>
    StringRiffle[Join[convert[#, t, h] & /@ range, #["Code"] & /@ dims], ", "] <> ")",
   {t, listOf[t], listOf[listOf[t]]}[[Length[dims] + 1]]]];

(* SeedRandom[s]: the same numbers for the same s; SeedRandom[]: a new seed *)
seedStmt[hs_List, h_, env_] := Switch[Length[hs],
   0, {"rng.Reseed()"},
   1, With[{sv = val[hs[[1]], env]},
    If[sv["Type"] =!= "Integer", gcFail[holdForm[h], "the seed of SeedRandom must be an integer"]];
    Join[sv["Pre"], {"rng.Seed(" <> sv["Code"] <> ")"}]],
   _, gcFail[holdForm[h], "SeedRandom[s] or SeedRandom[]"]];

(* ---------------------------------------------------------------------- *)
(* Return[x] leaves the function. Its line is a marker until the end, when
   the type of the result is known (Return[0] in a function of reals gives
   0.0) and whether the function also returns an error (with loops). Return
   is not supported inside loops: in the Wolfram Language it leaves only the
   loop, in Go it would leave the function. *)

$gcReturns = {};
returnMarker[v_] := "gcRETURN\t" <> v["Type"] <> "\t" <> v["Code"];
returnQ[lines_List] := AnyTrue[Flatten[lines], StringContainsQ[#, "gcRETURN\t"] &];
noReturn[lines_List, what_String, h_] := If[returnQ[lines],
   gcFail[holdForm[h], "Return inside " <> what <> " is not supported: use Break with a variable"]];

returnValue[hs_List, h_, env_] := Module[{v},
  If[Length[hs] != 1, gcFail[holdForm[h], "Return[x], with a value"]];
  v = val[First[hs], env];
  If[v["Type"] === "Null" || v["Type"] === "Return", gcFail[holdForm[h], "Return[x] needs a value"]];
  AppendTo[$gcReturns, v["Type"]];
  res[Append[v["Pre"], returnMarker[v]], "", "Return"]];

resultType[types0_List, h_] := Module[{types = Union[Join[types0, $gcReturns]]},
  Which[
   Length[types] == 1, First[types],
   SubsetQ[{"Integer", "Real"}, types], "Real",
   SubsetQ[{"IntegerVector", "RealVector"}, types], "RealVector",
   SubsetQ[{"IntegerMatrix", "RealMatrix"}, types], "RealMatrix",
   True, gcFail[holdForm[h], "Return and the last value have different types: " <> StringRiffle[types, ", "]]]];

returnLines[lines_List, rt_String, loops_, h_] := StringReplace[lines,
   StartOfString ~~ gcTabs : "\t" ... ~~ "gcRETURN\t" ~~ gcT : WordCharacter .. ~~ "\t" ~~ gcCode___ ~~ EndOfString :>
    gcTabs <> "return " <> convert[res[{}, gcCode, gcT], rt, h] <> If[TrueQ[loops], ", nil", ""]];

(* the value of a branch assigned to r, or its Return *)
assignBranch[v_, r_, t_, h_] := If[v["Type"] === "Return", v["Pre"], Join[v["Pre"], {r <> " = " <> convert[v, t, h]}]];
branchType[vs_List, what_String, h_] := Module[{ts = DeleteCases[#["Type"] & /@ vs, "Return"]},
  Which[
   ts === {}, "Return",
   SameQ @@ ts, First[ts],
   AllTrue[ts, MemberQ[{"Integer", "Real"}, #] &], "Real",
   True, gcFail[holdForm[h], "the branches of " <> what <> " have different types"]]];

(* a chain of tests, if ... else if ...: every test is computed only when the
   ones before it are false, as in the Wolfram Language. tests: values of type
   Boolean, or Default for the last branch; branches: lists of lines *)
ifChain[{}, {}, default_List] := default;
ifChain[{Default, ___}, {b_, ___}, _] := b;
ifChain[{c_, cs___}, {b_, bs___}, default_List] := With[{rest = ifChain[{cs}, {bs}, default]},
   Join[c["Pre"], {"if " <> c["Code"] <> " {"}, indent[b],
    If[rest === {}, {"}"}, Join[{"} else {"}, indent[rest], {"}"}]]]];

(* Which[test1, value1, test2, value2, ...]; a last test True is the else *)
whichParts[hs_List, h_, env_] := Module[{pairs},
  If[hs === {} || OddQ[Length[hs]], gcFail[holdForm[h], "Which[test1, value1, test2, value2, ...]"]];
  pairs = Partition[hs, 2];
  {If[#[[1]] === Hold[True], Default, With[{c = val[#[[1]], env]}, requireBoolean[{c}, h]; c]] & /@ pairs,
   pairs[[All, 2]]}];

whichValue[hs_List, h_, env_] := Module[{tests, vals0, t, r},
  {tests, vals0} = whichParts[hs, h, env];
  vals0 = val[#, env] & /@ vals0;
  t = branchType[vals0, "Which", h];
  If[t === "Null", gcFail[holdForm[h], "Which used as a value has no value"]];
  If[t === "Return",
   res[ifChain[tests, #["Pre"] & /@ vals0, {"panic(\"Which: no test is True\")"}], "", "Return"],
   r = newName["r"];
   res[Join[{"var " <> r <> " " <> goType[t]},
     ifChain[tests, assignBranch[#, r, t, h] & /@ vals0,
      {"panic(\"Which: no test is True\")"}]], r, t]]];

whichStmt[hs_List, h_, env_] := Module[{tests, bodies},
  {tests, bodies} = whichParts[hs, h, env];
  ifChain[tests, stmt[#, env] & /@ bodies, {}]];

(* Switch[expr, form1, value1, ...]: forms are literal numbers or Booleans,
   alternatives of them (1 | 2), or _ for any other value. It becomes a chain
   of if, not a Go switch, so that Break inside it still leaves the loop. *)
switchForm[Hold[Verbatim[_]], _, _, _] := Default;
switchForm[Hold[gcAlts_Alternatives], x_, h_, env_] := With[{cs = switchForm[#, x, h, env] & /@ List @@ (Hold /@ Unevaluated[gcAlts])},
   If[MemberQ[cs, Default], gcFail[holdForm[h], "_ inside alternatives of Switch: use _ alone, as the last form"]];
   res[{}, "(" <> StringRiffle[#["Code"] & /@ cs, " || "] <> ")", "Boolean"]];
switchForm[Hold[gcF_Integer], x_, h_, _] := (
   If[x["Type"] =!= "Integer", gcFail[holdForm[h], "the form " <> ToString[gcF] <> " of Switch never matches a " <> x["Type"]]];
   res[{}, x["Code"] <> " == " <> ToString[gcF], "Boolean"]);
switchForm[Hold[gcF_Real], x_, h_, _] := (
   If[x["Type"] =!= "Real", gcFail[holdForm[h], "the form " <> ToString[gcF] <> " of Switch never matches a " <> x["Type"]]];
   res[{}, x["Code"] <> " == " <> realLiteral[gcF], "Boolean"]);
switchForm[Hold[True], x_, h_, _] := (
   If[x["Type"] =!= "Boolean", gcFail[holdForm[h], "the form True of Switch never matches a " <> x["Type"]]];
   res[{}, x["Code"], "Boolean"]);
switchForm[Hold[False], x_, h_, _] := (
   If[x["Type"] =!= "Boolean", gcFail[holdForm[h], "the form False of Switch never matches a " <> x["Type"]]];
   res[{}, "!" <> x["Code"], "Boolean"]);
switchForm[f_, _, _, _] := gcFail[holdForm[f], "Switch supports literal numbers and Booleans, alternatives of them, and _"];

switchParts[hs_List, h_, env_] := Module[{x, pairs, tests},
  If[Length[hs] < 3 || EvenQ[Length[hs]], gcFail[holdForm[h], "Switch[expr, form1, value1, form2, value2, ...]"]];
  x = val[First[hs], env];
  If[! MemberQ[{"Integer", "Real", "Boolean"}, x["Type"]], gcFail[holdForm[h], "Switch on a number or a Boolean"]];
  (* the expression is computed once *)
  If[! identifierQ[x["Code"]],
   With[{tmp = newName["sw"]},
    x = res[Append[x["Pre"], "var " <> tmp <> " " <> goType[x["Type"]] <> " = " <> x["Code"]], tmp, x["Type"]]]];
  pairs = Partition[Rest[hs], 2];
  tests = switchForm[#[[1]], x, h, env] & /@ pairs;
  {x["Pre"], tests, pairs[[All, 2]]}];

switchValue[hs_List, h_, env_] := Module[{pre, tests, vals0, t, r},
  {pre, tests, vals0} = switchParts[hs, h, env];
  vals0 = val[#, env] & /@ vals0;
  t = branchType[vals0, "Switch", h];
  If[t === "Null", gcFail[holdForm[h], "Switch used as a value has no value"]];
  If[t === "Return",
   res[Join[pre, ifChain[tests, #["Pre"] & /@ vals0, {"panic(\"Switch: no form matches\")"}]], "", "Return"],
   r = newName["r"];
   res[Join[pre, {"var " <> r <> " " <> goType[t]},
     ifChain[tests, assignBranch[#, r, t, h] & /@ vals0,
      {"panic(\"Switch: no form matches\")"}]], r, t]]];

switchStmt[hs_List, h_, env_] := Module[{pre, tests, bodies},
  {pre, tests, bodies} = switchParts[hs, h, env];
  Join[pre, ifChain[tests, stmt[#, env] & /@ bodies, {}]]];

(* ---------------------------------------------------------------------- *)
(* statements: stmt[Hold[expr], env] -> list of Go lines; the value is dropped *)

stmt[h : Hold[f_Symbol[___]], env_] /; Context[Unevaluated[f]] === "System`" :=
  stmtCall[SymbolName[Unevaluated[f]], h, env];
stmt[h_, env_] := val[h, env]["Pre"];

stmtCall[name_String, h_, env_] := Module[{hs = heldArgs[h]},
  Switch[name,
   "CompoundExpression", Join @@ (stmt[#, env] & /@ hs),
   "Set" | "AddTo" | "SubtractFrom" | "TimesBy" | "DivideBy", assign[name, hs, h, env],
   "Increment" | "PreIncrement" | "Decrement" | "PreDecrement", Module[{v},
    If[Length[hs] != 1, gcFail[holdForm[h], name <> " needs a variable"]];
    v = variable[First[hs], h, env];
    requireNumeric[{v}, h];
    {v["Code"] <> If[StringContainsQ[name, "Increment"], "++", "--"]}],
   "If", ifStmt[hs, h, env],
   "Which", whichStmt[hs, h, env],
   "Switch", switchStmt[hs, h, env],
   "Return", returnValue[hs, h, env]["Pre"],
   "Do", doStmt[hs, h, env],
   "While", whileStmt[hs, h, env],
   "For", forStmt[hs, h, env],
   "Break", {"break"},
   "Continue", {"continue"},
   "SeedRandom", seedStmt[hs, h, env],
   "Module", Module[{pre, inner, body},
    {pre, inner, body} = moduleScope[hs, h, env];
    Join[{"{"}, indent[Join[pre, stmt[body, inner]]], {"}"}]],
   _, val[h, env]["Pre"]]];

(* the left side of an assignment: a declared variable *)
variable[hv_, h_, env_] := Replace[hv, {
    Hold[gcSym_Symbol] /; KeyExistsQ[env, fullName[gcSym]] :>
     If[TrueQ[env[fullName[gcSym], "ReadOnly"]],
      gcFail[holdForm[h], "inside ParallelTable only the variables of a Module inside it can change"],
      res[{}, env[fullName[gcSym], "Go"], env[fullName[gcSym], "Type"]]],
    Hold[Part[gcSym_Symbol, gcIdx__]] :> partTarget[Hold[gcSym], heldSeq[Hold[gcIdx]], h, env],
    _ :> gcFail[holdForm[h], "assign only to arguments, Module variables and their parts"]}];

(* v[[i]] = x, m[[i, j]] = x *)
partTarget[hv_, idxs_List, h_, env_] := Module[{a = variable[hv, h, env], idx, code, t},
  idx = vals[idxs, env];
  {code, t} = partCode[a, idx, h];
  res[pres[idx], code, t]];

assign[name_String, hs_List, h_, env_] := Module[{x, v, op},
  If[Length[hs] != 2, gcFail[holdForm[h], name <> " needs two arguments"]];
  x = variable[hs[[1]], h, env];
  v = val[hs[[2]], env];
  If[name === "DivideBy" && x["Type"] === "Integer",
   gcFail[holdForm[h], "dividing an Integer variable gives a Real: start it with a Real value"]];
  If[name =!= "Set", requireNumeric[{x, v}, h]];
  op = name /. {"Set" -> " = ", "AddTo" -> " += ", "SubtractFrom" -> " -= ", "TimesBy" -> " *= ", "DivideBy" -> " /= "};
  Join[x["Pre"], v["Pre"], {x["Code"] <> op <> copied[convert[v, x["Type"], h], x["Type"]]}]];

ifStmt[hs_List, h_, env_] := Module[{c},
  If[! MemberQ[{2, 3}, Length[hs]], gcFail[holdForm[h], "If[test, then] or If[test, then, else]"]];
  c = val[hs[[1]], env];
  requireBoolean[{c}, h];
  Join[c["Pre"], {"if " <> c["Code"] <> " {"}, indent[stmt[hs[[2]], env]],
   If[Length[hs] == 3, Join[{"} else {"}, indent[stmt[hs[[3]], env]]], {}],
   {"}"}]];

(* Do[body, {i, n}], {i, a, b}, {i, a, b, step}, {n}; several iterators are
   nested loops, the first outermost. As in the Wolfram Language the bounds
   are evaluated once, before the loop. *)
doStmt[hs_List, h_, env_] := (
  If[Length[hs] < 2, gcFail[holdForm[h], "Do[body, {i, n}]"]];
  doLoops[First[hs], Rest[hs], h, env]);

doLoops[body_, {}, _, env_] := stmt[body, env];
(* An iterator, as {variable or None, from, to, step}, every part held.
   These are separate definitions on purpose: as rules (:>) inside the
   definition of doLoops, their pattern variables were renamed by the
   scoping of the Wolfram Language when the user's iterator had the same
   name (i), and the variable of the loop was lost. *)
iterSpec[Hold[{iterN_}]] := {None, Hold[1], Hold[iterN], Hold[1]};
iterSpec[Hold[{iterV_Symbol, iterN_}]] := {Hold[iterV], Hold[1], Hold[iterN], Hold[1]};
iterSpec[Hold[{iterV_Symbol, iterA_, iterB_}]] := {Hold[iterV], Hold[iterA], Hold[iterB], Hold[1]};
iterSpec[Hold[{iterV_Symbol, iterA_, iterB_, iterD_}]] := {Hold[iterV], Hold[iterA], Hold[iterB], Hold[iterD]};
iterSpec[other_] := gcFail[holdForm[other], "the iterators supported are {n}, {i, n}, {i, a, b} and {i, a, b, step}"];

heldSymbolKey[Hold[sym_Symbol]] := fullName[sym];
heldSymbolName[Hold[sym_Symbol]] := SymbolName[Unevaluated[sym]];

doLoops[body_, {spec_, rest___}, h_, env_] := Module[{it, vs, t, go, inner, endv, pre, cmp, inc},
  it = iterSpec[spec];
  vs = vals[it[[2 ;; 4]], env];
  requireNumeric[vs, h];
  t = commonType[vs];
  go = newName[If[it[[1]] === None, "k", heldSymbolName[it[[1]]]]];
  inner = If[it[[1]] === None, env,
    Append[env, heldSymbolKey[it[[1]]] -> <|"Go" -> go, "Type" -> t|>]];
  endv = newName[go <> "End"];
  pre = Join[pres[vs], {"var " <> endv <> " " <> goType[t] <> " = " <> convert[vs[[2]], t, h]}];
  (* a negative literal step counts down *)
  cmp = If[MatchQ[it[[4]], Hold[_?Negative]], " >= ", " <= "];
  inc = If[it[[4]] === Hold[1], go <> "++", go <> " += " <> convert[vs[[3]], t, h]];
  Join[{"{"}, indent[Join[pre,
     {"for " <> go <> " := " <> goType[t] <> "(" <> convert[vs[[1]], t, h] <> "); " <>
       go <> cmp <> endv <> "; " <> inc <> " {"},
     indent[Prepend[With[{b = doLoops[body, {rest}, h, inner]}, noReturn[b, "Do", h]; b], $gcCheck]],
     {"}"}]], {"}"}]];

(* Table[expr, {i, n}] and Table[expr, {i, n}, {j, m}]: a vector or a matrix.
   ParallelTable computes the elements of the first iterator on one goroutine
   per core; inside it only the variables of its own Module can change, so
   that the goroutines never write the same variable. *)
tableValue[hs_List, h_, env_, parallel_] := (
  If[! MemberQ[{2, 3}, Length[hs]],
   gcFail[holdForm[h], "Table[expr, {i, n}] or Table[expr, {i, n}, {j, m}]"]];
  tableLoop[First[hs], Rest[hs], h, env, parallel]);

readOnly[env_] := Map[Append[#, "ReadOnly" -> True] &, env];

tableLoop[body_, {spec_, rest___}, h_, env_, parallel_] := Module[
  {it, vs, t, go, inner, elem, rt, r, endv, from, step, len, k, fork},
  it = iterSpec[spec];
  vs = vals[it[[2 ;; 4]], env];
  requireNumeric[vs, h];
  t = commonType[vs];
  If[parallel && t =!= "Integer", gcFail[holdForm[h], "the iterator of ParallelTable must count integers"]];
  go = newName[If[it[[1]] === None, "k", heldSymbolName[it[[1]]]]];
  inner = If[parallel, readOnly[env], env];
  If[it[[1]] =!= None, inner = Append[inner, heldSymbolKey[it[[1]]] -> <|"Go" -> go, "Type" -> t|>]];
  elem = If[{rest} === {}, val[body, inner], tableLoop[body, {rest}, h, inner, False]];
  noReturn[elem["Pre"], If[parallel, "ParallelTable", "Table"], h];
  If[elem["Type"] === "Return", gcFail[holdForm[h], "Return inside Table is not supported"]];
  rt = listOf[elem["Type"]];
  If[! StringQ[rt], gcFail[holdForm[h], "a Table of values of type " <> elem["Type"] <> " is not supported"]];
  r = newName["table"];
  If[! parallel,
   endv = newName[go <> "End"];
   Return[res[
     Join[pres[vs], {
       "var " <> endv <> " " <> goType[t] <> " = " <> convert[vs[[2]], t, h],
       "var " <> r <> " = make(" <> goType[rt] <> ", 0)",
       "for " <> go <> " := " <> goType[t] <> "(" <> convert[vs[[1]], t, h] <> "); " <> go <>
        If[MatchQ[it[[4]], Hold[_?Negative]], " >= ", " <= "] <> endv <> "; " <>
        If[it[[4]] === Hold[1], go <> "++", go <> " += " <> convert[vs[[3]], t, h]] <> " {"},
      indent[Join[{$gcCheck}, elem["Pre"], {r <> " = append(" <> r <> ", " <> elem["Code"] <> ")"}]],
      {"}"}],
     r, rt]]];
  (* parallel: the length is known before, every iteration writes its element.
     With random numbers every element has a generator of its own, from seeds
     drawn before the goroutines start (see Fork in package gocompile) *)
  {from, step, len, k} = newName /@ {go <> "From", go <> "Step", r <> "Len", "k"};
  fork = If[usesRandQ[Join[elem["Pre"], {elem["Code"]}]], newName["rngFork"], None];
  res[
   Join[pres[vs], If[fork === None, {}, {"var " <> fork <> " = rng.Fork()"}], {
     "var " <> from <> " int64 = " <> vs[[1, "Code"]],
     "var " <> step <> " int64 = " <> vs[[3, "Code"]],
     "var " <> len <> " int64 = (" <> vs[[2, "Code"]] <> " - " <> from <> ")/" <> step <> " + 1",
     "if " <> len <> " < 0 {",
     "\t" <> len <> " = 0",
     "}",
     "var " <> r <> " = make(" <> goType[rt] <> ", " <> len <> ")",
     "gc.ParallelFor(" <> len <> ", func(" <> k <> " int64) {"},
    If[fork === None, {}, {"\trng := " <> fork <> ".Element(" <> k <> ")"}],
    {"\t" <> go <> " := " <> from <> " + " <> k <> "*" <> step,
     "\t_ = " <> go,
     "\t" <> $gcCheck},
    indent[Join[elem["Pre"], {r <> "[" <> k <> "] = " <> elem["Code"]}]],
    {"})"}],
   r, rt]];

whileStmt[hs_List, h_, env_] := Module[{c, body},
  If[! MemberQ[{1, 2}, Length[hs]], gcFail[holdForm[h], "While[test, body]"]];
  c = val[hs[[1]], env];
  requireBoolean[{c}, h];
  body = If[Length[hs] == 2, stmt[hs[[2]], env], {}];
  noReturn[Join[c["Pre"], body], "While", h];
  If[c["Pre"] === {},
   Join[{"for " <> c["Code"] <> " {"}, indent[Prepend[body, $gcCheck]], {"}"}],
   (* the test needs statements: run them at every iteration *)
   Join[{"for {"}, indent[Join[{$gcCheck}, c["Pre"], {"if !" <> c["Code"] <> " {", "\tbreak", "}"}, body]], {"}"}]]];

forStmt[hs_List, h_, env_] := Module[{start, c, incr, body},
  If[! MemberQ[{3, 4}, Length[hs]], gcFail[holdForm[h], "For[start, test, incr, body]"]];
  start = stmt[hs[[1]], env];
  c = val[hs[[2]], env];
  requireBoolean[{c}, h];
  incr = stmt[hs[[3]], env];
  body = If[Length[hs] == 4, stmt[hs[[4]], env], {}];
  noReturn[body, "For", h];
  If[c["Pre"] =!= {} || Length[incr] != 1,
   gcFail[holdForm[h], "For needs a simple test and a single increment: use While"]];
  Join[{"{"}, indent[Join[start,
     {"for ; " <> c["Code"] <> "; " <> First[incr] <> " {"}, indent[Prepend[body, $gcCheck]], {"}"}]], {"}"}]];

(* ---------------------------------------------------------------------- *)
(* GoCompile: the program is built with go build and started with GoLink.
   The build is kept in a directory named by a hash of the source: the same
   function is built once. GOLINK_MODULE (set by make test-wl) or the option
   "GoLinkModule" make the program use a local copy of the golink module, as
   in development; otherwise go downloads the version of this paclet. *)

Options[GoCompile] = {"Name" -> Automatic, "GoLinkModule" -> Automatic,
   "GoExecutable" -> "go", "Rebuild" -> False, "Transport" -> Automatic,
   "CacheDirectory" -> Automatic};
SetAttributes[GoCompile, HoldAll];

GoCompile[params_, body_, opts : OptionsPattern[]] := Module[
  {name, go, module, src, key, dir, exe, link},
  name = OptionValue[GoCompile, {opts}, "Name"];
  go = OptionValue[GoCompile, {opts}, "GoExecutable"];
  module = OptionValue[GoCompile, {opts}, "GoLinkModule"];
  If[module === Automatic, module = Environment["GOLINK_MODULE"]];
  If[! StringQ[module] || module === "", module = None];
  (* without a "Name", Compiled and the start of the hash of the function, so
     that two functions never have programs of the same name *)
  If[name === Automatic,
   src = GoCompileSource[params, body, "Name" -> "Compiled"];
   If[! StringQ[src], Return[$Failed]];
   name = "Compiled" <> StringTake[sourceKey[src, module], 6]];
  src = With[{nm = name}, GoCompileSource[params, body, "Name" -> nm]];
  If[! StringQ[src], Return[$Failed]];
  key = sourceKey[src, module];
  dir = FileNameJoin[{cacheDirectory[OptionValue[GoCompile, {opts}, "CacheDirectory"]], StringTake[key, 16]}];
  exe = FileNameJoin[{dir, name <> If[$OperatingSystem === "Windows", ".exe", ""]}];
  If[TrueQ[OptionValue[GoCompile, {opts}, "Rebuild"]] || ! FileExistsQ[exe],
   If[goBuild[go, dir, exe, src, module] =!= True, Return[$Failed]]];
  link = GoLinkStart[exe, "DefineSymbols" -> False,
    "Transport" -> OptionValue[GoCompile, {opts}, "Transport"]];
  If[Head[link] =!= GoLinkObject, Return[$Failed]];
  GoCompiledFunction[<|"Name" -> name, "Arguments" -> argNames[Hold[params]],
    "Link" -> link, "Executable" -> exe, "Source" -> src|>]];

(* the hash of a program: its source, the golink module it uses, the version
   of GoLink and the system *)
sourceKey[src_String, module_] := Hash[{src, module, $GoLinkVersion, $SystemID}, "SHA256", "HexString"];

(* where the programs are kept: the option, else GOLINK_CACHE, else
   $UserBaseDirectory/ApplicationData/GoLink/compiled *)
cacheDirectory[dir_String] := dir;
cacheDirectory[_] := With[{env = Environment["GOLINK_CACHE"]},
   If[StringQ[env] && env =!= "", env,
    FileNameJoin[{$UserBaseDirectory, "ApplicationData", "GoLink", "compiled"}]]];

(* GoCompileClear[] removes the programs kept by GoCompile; the programs
   still running cannot be removed on Windows: stop them first *)
GoCompileClear[] := GoCompileClear[cacheDirectory[Automatic]];
GoCompileClear[dir_String] := Which[
   ! DirectoryQ[dir], dir,
   Quiet[DeleteDirectory[dir, DeleteContents -> True]] === Null && ! DirectoryQ[dir], dir,
   True, Message[GoCompileClear::busy, dir]; $Failed];

argNames[h_Hold] := First[paramSpec[#]] & /@ heldArgs[h];

(* main.go and go.mod in dir, then go mod tidy and go build; True or False *)
goBuild[go_String, dir_String, exe_String, src_String, module_] := Module[{mod, r},
  Quiet[CreateDirectory[dir, CreateIntermediateDirectories -> True]];
  Export[FileNameJoin[{dir, "main.go"}], src, "String"];
  mod = "module golinkcompiled\n\ngo 1.24\n\nrequire github.com/GianlucaProia/golink " <>
    If[module === None, "v" <> $GoLinkVersion,
     (* a local copy, as in development: forward slashes, quoted *)
     "v0.0.0\n\nreplace github.com/GianlucaProia/golink => \"" <> StringReplace[module, "\\" -> "/"] <> "\""] <> "\n";
  Export[FileNameJoin[{dir, "go.mod"}], mod, "String"];
  r = Quiet[RunProcess[{go, "mod", "tidy"}, ProcessDirectory -> dir]];
  If[! AssociationQ[r], Message[GoCompile::nogo, go]; Return[False]];
  If[r["ExitCode"] =!= 0, Message[GoCompile::build, r["StandardError"]]; Return[False]];
  r = RunProcess[{go, "build", "-o", exe, "."}, ProcessDirectory -> dir];
  If[r["ExitCode"] =!= 0, Message[GoCompile::build, r["StandardError"]]; Return[False]];
  True];

(* f[args]: a call of the Go function; f["Source"] and the other properties *)
GoCompiledFunction[a_Association][prop : "Name" | "Arguments" | "Link" | "Executable" | "Source"] := a[prop];
GoCompiledFunction[a_Association][args___] := GoCall[a["Link"], a["Name"], args];
GoCompiledFunction /: GoLinkStop[GoCompiledFunction[a_Association]] := GoLinkStop[a["Link"]];
Format[GoCompiledFunction[a_Association]] :=
  "GoCompiledFunction[" <> a["Name"] <> ", {" <> StringRiffle[a["Arguments"], ", "] <> "}]";
