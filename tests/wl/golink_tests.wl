(* ::Package:: *)
(* GoLink test suite. Loads the installed paclet with Needs["GoLink`"] and
   checks calls, conversions, errors, interruption, streams and performance
   with both transports. Writes golink_tests_results.txt next to this file. *)

$testDir = If[StringQ[$InputFileName] && $InputFileName =!= "",
   DirectoryName[$InputFileName], NotebookDirectory[]];
Needs["GoLink`"];

results = {}; nPass = 0; nFail = 0;
log[s_] := (Print[s]; AppendTo[results, ToString[s]]);
check[name_, test_] := Module[{r = Quiet[Check[TrueQ[test], False]]},
   If[r, nPass++, nFail++];
   log[If[r, "PASS  ", "FAIL  "] <> name]; r];
SetAttributes[check, HoldRest];
(* a DateObject with the given date list, time zone and absolute time;
   on failure the value received is logged *)
checkDate[name_, x_, list_, tz_, abs_] := If[! check[name,
     DateObjectQ[x] && x[[1]] == list && x[[4]] == tz && Abs[AbsoluteTime[x] - abs] < 10^-6],
   log["      got " <> ToString[InputForm[x]]]];
ms[t_] := Quiet[ToString[NumberForm[1000 t, 3]]] <> " ms";
call[s_String] := ToExpression[s];   (* demo symbols exist only after GoLinkStart *)
(* the levels of the log records printed while f[] runs, from "Go Info: ..." *)
printedLevels[f_] := Flatten[StringCases[
    Cases[Reap[Block[{Print = Sow}, f[]]][[2]], Style[t_String, ___] :> t, Infinity],
    StartOfString ~~ "Go " ~~ l : WordCharacter .. ~~ ":" :> l]];

(* The output of the program reaches the log asynchronously: these wait (up to
   about 2 s) until the condition holds on the messages, or on the LogDemo
   records, collected so far. *)
logMessages[link_] := Normal[GoLinkLog[link]][[All, "Message"]];
waitLog[link_, cond_] := Module[{m = {}},
   Do[m = logMessages[link]; If[cond[m], Break[]]; Pause[0.05], {40}]; m];
demoRecords[link_] := Select[Normal[GoLinkLog[link]], KeyExistsQ[#, "device"] &];
waitRecords[link_, n_] := Module[{r = {}},
   Do[r = demoRecords[link]; If[Length[r] >= n, Break[]]; Pause[0.05], {40}]; r];

log["Mathematica " <> $Version];
log["GoLink " <> $GoLinkVersion <> " loaded from " <> DirectoryName[FindFile["GoLink`"]]];
exe = GoLinkDemoExecutable[];
check["demo program for " <> $SystemID, StringQ[exe] && FileExistsQ[exe]];
check["Getting Started notebook in the paclet",
  FileExistsQ[FileNameJoin[{ParentDirectory[DirectoryName[FindFile["GoLink`"]]], "Examples", "GettingStarted.nb"}]]];
check["GoLinkStart with a wrong \"PrintLog\" fails without starting",
  Quiet[GoLinkStart[exe, "PrintLog" -> "verbose"]] === $Failed && GoLinks[] === {}];
With[{link = GoLinkStart[exe, "DefineSymbols" -> False], want = If[$VersionNumber >= 15, "ZMQ", "TCP"]},
  check["\"Transport\" -> Automatic is " <> want <> " in this version",
   Head[link] === GoLinkObject && link[[1]]["Transport"] === want];
  Quiet[GoLinkStop[link]]];

runTests[transport_] := Module[{link, x, t, s, d, n, st, samples, big, r},
  log["\n===== " <> transport <> " ====="];
  (* symbols named like Go functions in Global`: an empty one, as left by an
     evaluation before GoLinkStart, and one with a definition of the user *)
  ToExpression["Global`Greet"];
  ToExpression["Global`Matrix[___] := \"mine\""];
  link = Quiet[GoLinkStart[exe, "Transport" -> transport], GoLinkStart::hidden];
  If[Head[link] =!= GoLinkObject, log["FAIL  GoLinkStart"]; nFail++; Return[]];
  log["      " <> ToString[link]];
  check["an empty Global` symbol is removed and does not hide the Go function",
   Names["Global`Greet"] === {} && call["Context[Greet]"] === "GolinkDemo`" &&
    StringQ[call["Greet[\"x\"]"]]];
  check["a Global` symbol with definitions is kept, with a message",
   call["Global`Matrix[1]"] === "mine" &&
    GoLink`Private`clearHiding["Matrix", "GolinkDemo`"] === {{"Global`Matrix", "GolinkDemo`Matrix"}}];
  Remove["Global`Matrix"];

  (* calls and conversions *)
  check["GoFunctions lists 17 functions", Length[Normal[GoFunctions[link]]] == 17];
  check["no demo function has the name of a built-in",
   Select[Normal[GoFunctions[link]][[All, "Name"]], Names["System`" <> #] =!= {} &] === {}];
  check["Add[2, 3]", call["Add[2, 3]"] === 5.];
  check["usage shows the Go signature", StringContainsQ[call["MessageName[Add, \"usage\"]"], "float64"]];
  check["usage shows argument names and description",
   With[{u = call["MessageName[Sensor, \"usage\"]"]},
    StringContainsQ[u, "Sensor[period float64]"] && StringContainsQ[u, "Simulates a plant sensor"]]];
  check["GoFunctions shows the description",
   Take[Keys[First[Normal[GoFunctions[link]]]], 2] === {"Name", "Description"} &&
    First[Normal[GoFunctions[link]]]["Description"] === "Adds two numbers."];
  check["Greet with non-ASCII text", call["Greet[\"Niccol\\[OGrave]\"]"] === "Hello Niccol\[OGrave], greetings from Go!"];
  check["Stats -> Association", call["Stats[N[Range[10]]]"] === <|"N" -> 10, "Mean" -> 5.5, "Min" -> 1., "Max" -> 10.|>];
  x = call["Matrix[3]"];
  check["Matrix -> packed matrix", x == Table[i + j/10., {i, 3}, {j, 3}] && Developer`PackedArrayQ[x]];
  x = call["Mandelbrot[-2, 1, -1, 1, 31, 21, 200]"];
  check["Mandelbrot -> packed 21x31 matrix, 0 inside the set",
   Dimensions[x] == {21, 31} && Developer`PackedArrayQ[x] && x[[11, 21]] == 0 && x[[1, 1]] > 0];
  check["TallyWords (variadic, map)", call["TallyWords[\"a\", \"B\", \"b\"]"] === <|"a" -> 1, "b" -> 2|>];
  (* the parts of the DateObject, not DateList: DateList gives the date in $TimeZone *)
  d = DateObject[{2026, 12, 17, 11, 8, 30.5}, "Instant", "Gregorian", 1.];
  x = call["AddHours"][d, 13.5];
  checkDate["DateObject -> time.Time -> DateObject, time zone kept", x,
   {2026, 12, 18, 0, 38, 30.5}, 1., AbsoluteTime[d] + 13.5*3600];
  x = call["AddHours"][DateObject[{2026, 12, 17}, "Day", "Gregorian", 0.], 6];
  checkDate["a Day DateObject starts at midnight", x, {2026, 12, 17, 6, 0, 0.}, 0.,
   AbsoluteTime[DateObject[{2026, 12, 17, 6, 0, 0}, TimeZone -> 0]]];
  x = call["AddHours"][DateObject[{2026, 7, 1, 12, 0, 0}, TimeZone -> "Europe/Rome"], 1];
  checkDate["TimeZone -> \"Europe/Rome\" (summer time)", x, {2026, 7, 1, 13, 0, 0.}, 2.,
   AbsoluteTime[DateObject[{2026, 7, 1, 11, 0, 0}, TimeZone -> 0]]];
  check["a string is not a date -> Failure naming the argument",
   With[{f = call["AddHours"]["2026-12-17", 1]}, FailureQ[f] && StringContainsQ[f["Message"], "argument date of AddHours"]]];
  samples = {2^100, -2^63, 1/3, 1 + 2 I, N[Pi, 40], "\[Euro] \[Alpha]", foo[bar, {1, 2}],
    <|"a" -> {1, 2.5}, 3 -> qq :> rr|>, ByteArray[Range[0, 255]],
    Developer`ToPackedArray[N[{{1, 2, 3}, {4, 5, 6}}]], Developer`ToPackedArray[N[{1 + I, 2 - I}]],
    Developer`ToPackedArray[N[Array[Plus, {2, 3, 4}]]], NumericArray[{{1, 2}, {3, 255}}, "UnsignedInteger8"],
    DateObject[{2026, 12, 17, 11, 8, 30.5}, "Instant", "Gregorian", 1.]};
  check["Mirror round trip of " <> ToString[Length[samples]] <> " kinds of expressions",
   AllTrue[samples, With[{y = call["Mirror"][#]}, y === # && Developer`PackedArrayQ[y] === Developer`PackedArrayQ[#]] &]];

  (* errors *)
  check["Go error -> Failure", FailureQ[call["SafeDivide[1, 0]"]]];
  x = call["Panic[]"];
  check["panic -> Failure with the Go stack",
   FailureQ[x] && ListQ[x["Stack"]] && StringEndsQ[x["Stack"][[1, "Function"]], "main.Panic"] &&
    StringEndsQ[x["Stack"][[1, "File"]], "main.go"] && x["Stack"][[1, "Line"]] > 0];
  check["a returned error has no stack", MissingQ[call["SafeDivide[1, 0]"]["Stack"]]];
  check["wrong argument type -> Failure naming the argument",
   With[{failure = call["Add[\"one\", 1]"]},
    FailureQ[failure] && StringContainsQ[failure["Message"], "argument a of Add"]]];
  check["unknown function -> Failure", FailureQ[GoCall[link, "NoSuchFunction"]]];
  check["link still works", call["Add[1, 1]"] === 2.];

  (* interruption *)
  {t, x} = AbsoluteTiming[GoCall[link, "BusyWork", 10, TimeConstraint -> 1]];
  check["TimeConstraint -> 1 stops BusyWork (" <> ms[t] <> ")", First[x] === "GoTimeout" && t < 1.5];
  {t, x} = AbsoluteTiming[TimeConstrained[call["BusyWork[10]"], 1]];
  check["TimeConstrained stops BusyWork (" <> ms[t] <> ")", x === $Aborted && t < 1.5];
  {t, x} = AbsoluteTiming[TimeConstrained[call["SleepFor[1.5]"], 0.3]];
  check["non-interruptible call returns at once (" <> ms[t] <> ")", x === $Aborted && t < 0.8];
  check["calls work while SleepFor finishes in Go", call["Add[2, 2]"] === 4.];
  Pause[1.5];
  check["late result discarded", call["Add[3, 3]"] === 6.];

  (* streams *)
  s = call["Countdown[5, 0.02]"];
  check["Countdown -> GoStreamObject", Head[s] === GoStreamObject];
  Pause[0.4];
  check["finite stream: all values, Finished", GoStreamRead[s] === {5, 4, 3, 2, 1} && GoStreamStatus[s]["Status"] === "Finished"];
  s = call["Sensor[0.02, \"MaxItems\" -> 5000]"];
  Pause[2];
  d = GoStreamRead[s]; st = GoStreamStatus[s];
  log["      Sensor at 50 Hz for 2 s: " <> ToString[st["Count"]] <> " values, largest gap " <>
    ToString[Max[Differences[d[[All, "t"]]]]] <> " s, lost " <> ToString[st["Lost"]]];
  check["no values lost", Abs[st["Count"] - Round[Last[d]["t"]/0.02]] <= 2 && Max[Differences[d[[All, "t"]]]] < 0.1 && st["Lost"] == 0];
  GoStreamStop[s]; Pause[0.3]; GoStreamRead[s];
  check["GoStreamStop -> Stopped", GoStreamStatus[s]["Status"] === "Stopped"];
  hits = {};
  s = GoStreamStart[link, "Countdown", 3, 0.02, "Handler" -> (AppendTo[hits, #] &)];
  Pause[0.3]; GoStreamRead[s];
  check["Handler called for every value", hits === {3, 2, 1}];
  check["calling a stream with GoCall -> Failure", FailureQ[GoCall[link, "Sensor", 0.1]]];

  (* log: the output of the program and golink.Log *)
  check["fmt.Println output in GoLinkLog",
   Block[{Print = Null &}, call["Chatter[3]"];
    waitLog[link, MemberQ[#, "line 3 of 3"] &][[-3 ;;]] === {"line 1 of 3", "line 2 of 3", "line 3 of 3"}]];
  (* printed during the call itself: the output travels with its response *)
  check["output printed under the cell of the call",
   Reap[Block[{Print = Sow}, call["Chatter[2]"]]][[2]] === {{"line 1 of 2", "line 2 of 2"}}];
  {t, x} = AbsoluteTiming[Block[{Print = Null &}, TimeConstrained[call["Chatter[200000]"], 60]]];
  check["200000 lines of output do not block (" <> ms[t] <> ")", x === 200000];
  n = Length[demoRecords[link]];
  Block[{Print = Null &}, call["LogDemo[]"]];
  d = Drop[waitRecords[link, n + 3], n];
  check["golink.Log at level Info: Info, Warn, Error, no Debug",
   Lookup[d, "Level"] === {"Info", "Warn", "Error"} &&
    d[[1]]["addr"] === 40001 && d[[3]]["err"] === "timeout" && DateObjectQ[d[[1]]["Time"]]];
  check["GoLinkLogLevel gives and sets the level",
   GoLinkLogLevel[link] === "Info" && GoLinkLogLevel[link, "Debug"] === "Debug" &&
    FailureQ[GoLinkLogLevel[link, "verbose"]]];
  n = Length[demoRecords[link]];
  Block[{Print = Null &}, call["LogDemo[]"]];
  d = Drop[waitRecords[link, n + 4], n];
  GoLinkLogLevel[link, "Info"];
  check["at level Debug the Debug record arrives too", Lookup[d, "Level"] === {"Debug", "Info", "Warn", "Error"}];
  check["GoLinkPrintLog gives and sets the print level",
   GoLinkPrintLog[link] === "Warn" && GoLinkPrintLog[link, "info"] === "Info" &&
    Quiet[GoLinkPrintLog[link, "verbose"]] === $Failed && GoLinkPrintLog[link] === "Info"];
  check["print level Info: Info, Warn and Error printed", printedLevels[call["LogDemo"]] === {"Info", "Warn", "Error"}];
  GoLinkLogLevel[link, "Debug"]; GoLinkPrintLog[link, "Debug"];
  d = printedLevels[call["LogDemo"]];
  GoLinkPrintLog[link, False];
  x = printedLevels[call["LogDemo"]];
  GoLinkLogLevel[link, "Info"]; GoLinkPrintLog[link, True];
  check["print level Debug prints all four records; False prints none",
   d === {"Debug", "Info", "Warn", "Error"} && x === {} && GoLinkPrintLog[link] === "Warn"];

  (* timing and status *)
  x = GoCall[link, "SleepFor", 0.2, "Timing" -> True];
  check["\"Timing\" -> True: Go time and total time",
   AssociationQ[x] && x["Result"] === "awake" &&
    0.15 <= QuantityMagnitude[x["GoTime"]] <= QuantityMagnitude[x["TotalTime"]] < 2];
  st = GoLinkStatus[link];
  check["GoLinkStatus: process, memory and statistics of the functions",
   AssociationQ[st] && st["Transport"] === transport && st["Goroutines"] >= 1 &&
    QuantityQ[st["Uptime"]] && QuantityQ[st["Memory"]["Heap"]] &&
    MatchQ[Select[Normal[st["Functions"]], #Name === "SleepFor" &], {KeyValuePattern["Calls" -> _?Positive]}] &&
    MatchQ[Select[Normal[st["Functions"]], #Name === "Panic" &], {KeyValuePattern["Panics" -> _?Positive]}]];

  (* performance *)
  GoCall[link, "Add", 1., 2.];
  t = First[AbsoluteTiming[Do[GoCall[link, "Add", 1., 2.], {300}]]]/300;
  log["      latency per call: " <> ms[t]];
  big = RandomReal[1, 10^6];
  {t, x} = AbsoluteTiming[call["Mirror"][big]];
  (* a wide limit: 0.2-1 s in 12.1, but 50 s and more with the slow socket
     writes of 15.0 before GoLink 0.7.1 *)
  check["8 MB round trip identical, under 20 s (" <> ms[t] <> ")", x === big && t < 20];

  r = GoLinkStop[link];
  check["GoLinkStop removes the symbols", Names["GolinkDemo`*"] === {}];
  check["GoLinkStop reports a clean quit",
   AssociationQ[r] && r["Ending"] === "Quit" && MemberQ[{0, Missing["NotAvailable"]}, r["ExitCode"]] &&
    r["SymbolsRemoved"] > 0 && r["Transport"] === transport];
  check["GoLinkStop of a stopped link gives a message and a Failure",
   Quiet[Check[GoLinkStop[link], "message", GoLinkStop::notlinked], GoLinkStop::notlinked] === "message" &&
    MatchQ[Quiet[GoLinkStop[link], GoLinkStop::notlinked], Failure["GoLinkNotActive", _]]];
  ];

runTests["TCP"];
runTests["ZMQ"];

(* a program that ends by itself: GoLinkStop reports it, with the standard error *)
Module[{link = GoLinkStart[exe, "DefineSymbols" -> False], r, printed},
  GoCall[link, "Crash"];
  Pause[1];
  {r, printed} = Reap[Block[{Print = Sow[{##}] &}, Quiet[GoLinkStop[link], GoLinkStop::ended]]];
  check["GoLinkStop of a crashed program gives a Failure with the panic",
   FailureQ[r] && r[[1]] === "GoLinkEnded" && r[[2]]["Ending"] === "Ended" &&
    r[[2]]["ExitCode"] === 2 && AnyTrue[r[[2]]["Stderr"], StringContainsQ[#, "demo crash"] &]];
  check["GoLinkStop prints the standard error of a crashed program",
   AnyTrue[Flatten[printed], ! FreeQ[#, str_String /; StringContainsQ[str, "demo crash"]] &]];
  check["GoLinkStop cleans up a crashed program", GoLinks[] === {}];
  ];

(* a program killed from outside: the same report, without the quit request *)
Module[{link = GoLinkStart[exe, "DefineSymbols" -> False], r},
  KillProcess[link[[1]]["Process"]];
  Pause[0.3];
  r = Quiet[Check[GoLinkStop[link], "message", GoLinkStop::ended], GoLinkStop::ended];
  check["GoLinkStop of a killed program gives GoLinkStop::ended", r === "message" && GoLinks[] === {}];
  ];

check["GoLinkStop[All] with no links gives {}", GoLinkStop[All] === {}];

(* GoCompile: typed Wolfram Language functions translated into Go source.
   The source is checked with gofmt -e (Go syntax) when Go is installed. *)
gocompileTests[] := Module[{sum, escape, ints, logic, names, rnd, prnd, lists, mats, pows, wh, wh2, sw, ret, srcs, file, r, bad},
  log["\n===== GoCompile ====="];
  sum = GoCompileSource[{{x, _Real}, {n, _Integer}},
     Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s]];
  check["GoCompileSource: a typed function becomes a Go program",
   StringQ[sum] && StringContainsQ[sum, "func Compiled(ctx context.Context, x float64, n int64) (result float64, err error) {"] &&
    StringContainsQ[sum, "math.Sin("] && StringContainsQ[sum, "golink.Export(\"Compiled\""]];
  (* escape time of the Mandelbrot set at one point *)
  escape = GoCompileSource[{{cr, _Real}, {ci, _Real}, {maxIter, _Integer}},
     Module[{zr = 0., zi = 0., k = 0, t = 0.},
      While[k < maxIter && zr^2 + zi^2 <= 4.,
       t = zr^2 - zi^2 + cr;
       zi = 2. zr zi + ci;
       zr = t;
       k++];
      k], "Name" -> "Escape"];
  check["GoCompileSource: Module, While and an Integer result",
   StringQ[escape] && StringContainsQ[escape, "func Escape(ctx context.Context, cr float64, ci float64, maxIter int64) (result int64, err error) {"] &&
    ! StringContainsQ[escape, "math.Pow"]];
  ints = GoCompileSource[{{n, _Integer}},
     Module[{c = 0}, Do[If[Mod[k, 3] == 0, c += Quotient[k, 2], c--], {k, n, 1, -1}]; c + Abs[n]^2]];
  check["GoCompileSource: Mod, Quotient and Abs of integers, a loop counting down",
   StringQ[ints] && StringContainsQ[ints, "gc.ModInt("] && StringContainsQ[ints, "gc.QuotInt("] &&
    StringContainsQ[ints, "gc.AbsInt("] && StringContainsQ[ints, " >= "]];
  logic = GoCompileSource[{{x, _Real}}, 0 < x < 1 || Not[x != 2]];
  check["GoCompileSource: comparisons and logic give a bool", StringQ[logic] && StringContainsQ[logic, ") bool {"]];
  check["GoCompileSource: loops check for interruption; a function without loops takes no context",
   StringQ[sum] && StringQ[escape] && StringQ[logic] &&
    StringContainsQ[sum, "stop := gc.NewStop(ctx)"] && StringCount[sum, "stop.Check()"] == 1 &&
    StringCount[escape, "stop.Check()"] == 1 && StringContainsQ[sum, "return s, nil"] &&
    StringFreeQ[logic, "context"] && StringFreeQ[logic, "stop"]];
  check["GoCompileSource: only the imports used, the helpers from golink/gocompile",
   StringQ[sum] && StringQ[ints] && StringQ[logic] &&
    StringContainsQ[sum, "\t\"context\"\n\t\"math\"\n\n"] && StringContainsQ[sum, "gocompile"] &&
    StringContainsQ[ints, "gc \"github.com/GianlucaProia/golink/gocompile\""] && StringFreeQ[ints, "\"math\""] &&
    StringFreeQ[logic, "\"math\""] && StringFreeQ[logic, "gocompile"] &&
    AllTrue[{sum, ints, logic}, StringFreeQ[#, "func Ix("] && StringCount[#, "\nfunc "] == 2 &]];
  check["GoCompileSource: what cannot be translated fails with a message",
   Quiet[GoCompileSource[{{x, _Real}}, Integrate[x, x]]] === $Failed &&
    Quiet[GoCompileSource[{x}, x]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Module[{y}, y = x; y]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Module[{k = 0}, k = x; k]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Do[x, {3}]]] === $Failed];
  check["GoCompileSource: ParallelTable cannot change a variable outside it; no matrix plus vector, no rank 3",
   Quiet[GoCompileSource[{{n, _Integer}}, Module[{s = 0}, Total[ParallelTable[s += k; k, {k, n}]]]]] === $Failed &&
    StringQ[GoCompileSource[{{n, _Integer}}, Total[ParallelTable[Module[{s = 0}, s += k; s], {k, n}]]]] &&
    Quiet[GoCompileSource[{{m, _Real, 2}, {v, _Real, 1}}, m + v]] === $Failed &&
    Quiet[GoCompileSource[{{a, _Real, 3}}, 1]] === $Failed];
  (* a Do loop declares its variable: it was lost once, see iterSpec *)
  check["GoCompile: the variable of a Do loop is declared",
   Catch[Block[{GoLink`Private`$gcNames = {}},
      GoLink`Private`doLoops[Hold[s += i], {Hold[{i, 3}]}, Hold[Do[s += i, {i, 3}]],
       <|"Global`s" -> <|"Go" -> "s", "Type" -> "Integer"|>|>]], "GoLinkGoCompile"] ===
    {"{", "\tvar iEnd int64 = 3", "\tfor i := int64(1); i <= iEnd; i++ {", "\t\tstop.Check()", "\t\ts += i", "\t}", "}"}];
  (* variables with the names of pattern variables of the generator *)
  names = GoCompileSource[{{b, _Real}, {e, _Integer}},
    Module[{t = b, init = 0., x = 1}, Do[init += t/e^2 + x s, {s, 1, e}]; init]];
  check["GoCompileSource: any names for the variables (b, e, t, init, x, s)",
   StringQ[names] && StringContainsQ[names, "func Compiled(ctx context.Context, b float64, e int64) (result float64, err error) {"] &&
    StringContainsQ[names, "for s := int64(1); s <= sEnd; s++ {"]];
  (* random numbers *)
  rnd = GoCompileSource[{{n, _Integer}},
    Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[{-1, 1}]^2 <= 1, c++], {n}]; 4. c/n]];
  check["GoCompileSource: random numbers from one generator per call, drawn once in x^2",
   StringQ[rnd] && StringContainsQ[rnd, "rng := gc.NewRand()"] && StringContainsQ[rnd, "rng.Real(0.0, 1.0)"] &&
    StringContainsQ[rnd, "rng.Real(float64((-1)), 1.0)"] && StringCount[rnd, "rng.Real("] == 2];
  prnd = GoCompileSource[{{s, _Integer}},
    (SeedRandom[s]; ParallelTable[RandomInteger[{1, 6}] + Total[RandomVariate[NormalDistribution[0, 2], 3]], {10}])];
  check["GoCompileSource: SeedRandom, and a generator for every element of ParallelTable",
   StringQ[prnd] && StringContainsQ[prnd, "rng.Seed(s)"] && StringContainsQ[prnd, " = rng.Fork()"] &&
    StringContainsQ[prnd, "\trng := rngFork.Element("] && StringContainsQ[prnd, "rng.Integer(1, 6)"] &&
    StringContainsQ[prnd, "rng.NormalV(0.0, 2.0, 3)"]];
  check["GoCompileSource: what random numbers cannot be",
   Quiet[GoCompileSource[{{x, _Real}}, RandomInteger[{0., x}]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, RandomVariate[PoissonDistribution[x]]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, (SeedRandom[x]; RandomReal[])]] === $Failed &&
    Quiet[GoCompileSource[{{n, _Integer}}, RandomReal[1, {n, n, n}]]] === $Failed];
  lists = GoCompileSource[{{v, _Real, 1}, {n, _Integer}},
    Max[v] + Min[v] + Mean[v] + Norm[v] + Total[Accumulate[Range[n]]] + Length[Sort[Reverse[v]]]];
  check["GoCompileSource: reductions on lists from the helpers",
   StringQ[lists] && AllTrue[{"gc.MaxV(v)", "gc.MinV(v)", "gc.Mean(v)", "gc.Norm(v)",
      "gc.Sum(gc.Accumulate(gc.RangeInt(1, n, 1)))", "gc.Sort(gc.Reverse(v))"}, StringContainsQ[lists, #] &]];
  check["GoCompileSource: what reductions cannot be",
   Quiet[GoCompileSource[{{m, _Real, 2}}, Mean[m]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Accumulate[x]]] === $Failed &&
    Quiet[GoCompileSource[{{n, _Integer}}, Range[1, 2, 3, 4]]] === $Failed];
  mats = GoCompileSource[{{m, _Real, 2}, {p, _Integer, 2}}, Transpose[2 m + 1] + p/m + Sin[m] + Dimensions[p][[1]]];
  check["GoCompileSource: arithmetic and functions on matrices, Transpose, Dimensions",
   StringQ[mats] && AllTrue[{"gc.Transpose(", "gc.MmulS(", "gc.MaddS(", "gc.Mrecip(m)", "gc.ToRealM(p)",
      "gc.Mmap(math.Sin, m)", "gc.DimsM(p)"}, StringContainsQ[mats, #] &]];
  pows = GoCompileSource[{{v, _Real, 1}, {w, _Real, 1}}, v^2 + v^0.5 + 2^v + v^w + 1/v + E^v + Abs[v]];
  check["GoCompileSource: powers of vectors elementwise",
   StringQ[pows] && AllTrue[{"gc.Vmul(v, v)", "gc.VpowS(v, 0.5)", "gc.SpowV(2.0, v)", "gc.Vpow(v, w)",
      "gc.Vrecip(v)", "gc.Vmap(math.Exp, v)", "gc.Vmap(math.Abs, v)"}, StringContainsQ[pows, #] &]];
  wh = GoCompileSource[{{x, _Real}}, Which[x < 0, -1, x < 1, 0, True, 1]];
  wh2 = GoCompileSource[{{x, _Real}}, Which[x < 0, -1., x > 0, 1.]];
  check["GoCompileSource: Which as a chain of if, a panic when no test is True and there is no True branch",
   StringQ[wh] && StringQ[wh2] && StringCount[wh, "if "] == 2 && StringFreeQ[wh, "panic"] &&
    StringContainsQ[wh2, "panic(\"Which: no test is True\")"]];
  sw = GoCompileSource[{{n, _Integer}}, Switch[Mod[n, 3], 0, 10, 1 | 2, 20, _, 30]];
  check["GoCompileSource: Switch computes its expression once, alternatives with ||",
   StringQ[sw] && StringContainsQ[sw, "var sw int64 = gc.ModInt(n, 3)"] && StringContainsQ[sw, "(sw == 1 || sw == 2)"] &&
    StringFreeQ[sw, "switch"]];
  ret = GoCompileSource[{{x, _Real}}, Module[{y = x}, If[y < 0, Return[0]]; Sqrt[y]]];
  check["GoCompileSource: Return converted to the type of the result",
   StringQ[ret] && StringContainsQ[ret, "return 0.0"] && StringContainsQ[ret, "(x float64) float64 {"]];
  check["GoCompileSource: what Which, Switch and Return cannot be",
   Quiet[GoCompileSource[{{n, _Integer}}, Module[{s = 0}, Do[If[k > 3, Return[s]]; s += k, {k, n}]; s]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Switch[x, 1, 2., _, 3.]]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, (If[x < 0, Return[True]]; x)]] === $Failed &&
    Quiet[GoCompileSource[{{x, _Real}}, Which[x < 0]]] === $Failed];
  srcs = Select[{sum, escape, ints, logic, names, rnd, prnd, lists, mats, pows, wh, wh2, sw, ret}, StringQ];
  file = FileNameJoin[{$TemporaryDirectory, "golink_gocompile_test.go"}];
  bad = {};
  Do[
   Export[file, src, "String"];
   r = Quiet[RunProcess[{"gofmt", "-e", "-l", file}]];
   If[! AssociationQ[r], Break[]];
   If[r["ExitCode"] =!= 0, AppendTo[bad, src -> r["StandardError"]]],
   {src, srcs}];
  Quiet[DeleteFile[file]];
  If[AssociationQ[r],
   check["the generated sources are valid Go (gofmt -e)", Length[srcs] == 14 && bad === {}];
   Scan[log["      " <> #[[2]] <> "\n" <> #[[1]]] &, bad],
   log["SKIP  the generated sources are valid Go: gofmt not found"]]];

(* GoCompile: the programs built with go build (against this repository, by
   GOLINK_MODULE) and called, compared with the Wolfram Language *)
gocompileRunTests[] := Module[{t1, t2, f, f2, wl, pts, esc, wlEsc, same, modq, wlModq,
   vec, wlVec, lin, wlLin, parts, wlParts, copies, sinv, pick, mand, wlMand, g1, g2, a1, a2, cache,
   long, plong, tm, xr, st, stopped, mcpi, ppi, draws, seeded, pseeded, d,
   stats, seqs, diffs, ranges, rrange, mtotal, vs, done, matf, vecf, intm, deriv, mlist, plist,
   sgn, fizz, first, nowhich, upto3},
  (* the programs of a test are stopped when it is over: few links stay open at
     once, which Wolfram Language 15.0 on Windows handles badly *)
  done[gs___] := Scan[If[Head[#] === GoCompiledFunction && MemberQ[GoLinks[], #["Link"]], GoLinkStop[#]] &, {gs}];
  If[! AssociationQ[Quiet[RunProcess[{"go", "version"}]]],
   log["SKIP  GoCompile: go not found"]; Return[]];
  (* the programs of the tests are kept in a temporary directory, removed at the end *)
  cache = FileNameJoin[{$TemporaryDirectory, "golink_gocompile_tests"}];
  SetEnvironment["GOLINK_CACHE" -> cache];
  {t1, f} = AbsoluteTiming[GoCompile[{{x, _Real}, {n, _Integer}},
     Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s], "Name" -> "SinSum", "Rebuild" -> True]];
  check["GoCompile builds and starts the program (" <> ms[t1] <> ")", Head[f] === GoCompiledFunction];
  If[Head[f] =!= GoCompiledFunction, Return[]];
  wl = Function[{x, n}, Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s]];
  pts = Table[{RandomReal[{-3, 3}], RandomInteger[{0, 40}]}, {50}];
  check["GoCompile: the result of the Wolfram Language on 50 random inputs",
   Max[Abs[(f @@ #) - (wl @@ #)] & /@ pts] < 10^-9];
  check["GoCompile: an Integer where a Real is expected", Abs[f[1, 10] - wl[1., 10]] < 10^-9];
  {t2, f2} = AbsoluteTiming[GoCompile[{{x, _Real}, {n, _Integer}},
     Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s], "Name" -> "SinSum"]];
  check["GoCompile: the same function again is not rebuilt (" <> ms[t2] <> ")",
   Head[f2] === GoCompiledFunction && f2["Executable"] === f["Executable"] && t2 < t1 && f2[0.5, 7] == f[0.5, 7]];

  esc = GoCompile[{{cr, _Real}, {ci, _Real}, {maxIter, _Integer}},
    Module[{zr = 0., zi = 0., k = 0, t = 0.},
     While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
     k], "Name" -> "Escape"];
  wlEsc = Function[{cr, ci, maxIter},
    Module[{zr = 0., zi = 0., k = 0, t = 0.},
     While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
     k]];
  pts = Table[{RandomReal[{-2, 1}], RandomReal[{-1.5, 1.5}], 100}, {50}];
  (* the order of the floating-point sums can differ near the border of the set *)
  same = If[Head[esc] === GoCompiledFunction, Count[((esc @@ #) === (wlEsc @@ #)) & /@ pts, True], 0];
  check["GoCompile: escape times of the Mandelbrot set as in the Wolfram Language (" <> ToString[same] <> " of 50)",
   same >= 48];

  modq = GoCompile[{{a, _Integer}, {b, _Integer}}, Mod[a, b] + 100 Quotient[a, b] + Boole[a > b], "Name" -> "ModQuotient"];
  wlModq = Function[{a, b}, Mod[a, b] + 100 Quotient[a, b] + Boole[a > b]];
  pts = Select[RandomInteger[{-30, 30}, {60, 2}], #[[2]] != 0 &];
  check["GoCompile: Mod and Quotient of negative integers as in the Wolfram Language",
   Head[modq] === GoCompiledFunction && And @@ (((modq @@ #) === (wlModq @@ #)) & /@ pts)];

  (* lists *)
  vec = GoCompile[{{v, _Real, 1}}, Table[v[[i]]^2 + i, {i, Length[v]}], "Name" -> "Squares"];
  wlVec = Function[{v}, Table[v[[i]]^2 + i, {i, Length[v]}]];
  pts = Table[RandomReal[{-5, 5}, RandomInteger[{1, 20}]], {20}];
  check["GoCompile: a vector as argument and result (Table, Part, Length)",
   Head[vec] === GoCompiledFunction && Max[Max[Abs[vec[#] - wlVec[#]]] & /@ pts] < 10^-9 && vec[{}] === {}];
  lin = GoCompile[{{m, _Real, 2}, {v, _Real, 1}}, m.v + 2 v - Total[v], "Name" -> "Linear"];
  wlLin = Function[{m, v}, m.v + 2 v - Total[v]];
  check["GoCompile: matrix times vector, elementwise arithmetic, Total",
   Head[lin] === GoCompiledFunction &&
    And @@ Table[With[{m = RandomReal[1, {3, 3}], v = RandomReal[1, 3]}, Max[Abs[lin[m, v] - wlLin[m, v]]] < 10^-9], {10}]];
  parts = GoCompile[{{n, _Integer}}, Module[{c = ConstantArray[0, n]}, Do[c[[k]] = k^2, {k, n}]; c[[-1]] = -1; c],
    "Name" -> "Parts"];
  wlParts = Function[{n}, Module[{c = ConstantArray[0, n]}, Do[c[[k]] = k^2, {k, n}]; c[[-1]] = -1; c]];
  check["GoCompile: ConstantArray, assignment of parts, negative indices",
   Head[parts] === GoCompiledFunction && And @@ ((parts[#] === wlParts[#]) & /@ Range[12])];
  copies = GoCompile[{{v, _Real, 1}}, Module[{w = v}, w[[1]] = 100.; v[[1]] + w[[1]]], "Name" -> "Copies"];
  check["GoCompile: a list assigned to a variable is a copy, as in the Wolfram Language",
   Head[copies] === GoCompiledFunction && copies[{1., 2.}] == 101.];
  sinv = GoCompile[{{v, _Real, 1}}, Sin[v] + Length[v], "Name" -> "SinVector"];
  check["GoCompile: Sin of a vector (listable)",
   Head[sinv] === GoCompiledFunction && Max[Abs[sinv[{0.1, 0.2, 3.}] - (Sin[{0.1, 0.2, 3.}] + 3)]] < 10^-12];
  done[f, f2, esc, modq, vec, lin, parts, copies, sinv];
  pick = GoCompile[{{v, _Real, 1}, {i, _Integer}}, v[[i]], "Name" -> "Pick"];
  check["GoCompile: a part that does not exist gives a Failure, and the program goes on",
   Head[pick] === GoCompiledFunction && FailureQ[pick[{1., 2.}, 5]] && pick[{1., 2.}, -1] == 2.];
  done[pick];

  (* ParallelTable: the Mandelbrot set on goroutines *)
  mand = GoCompile[{{xmin, _Real}, {xmax, _Real}, {ymin, _Real}, {ymax, _Real}, {w, _Integer}, {hh, _Integer}, {maxIter, _Integer}},
    ParallelTable[
     Module[{cr = xmin + (xmax - xmin) (i - 1)/(w - 1), ci = ymin + (ymax - ymin) (j - 1)/(hh - 1), zr = 0., zi = 0., k = 0, t = 0.},
      While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
      k], {j, hh}, {i, w}], "Name" -> "MandelbrotGrid"];
  wlMand = Function[{xmin, xmax, ymin, ymax, w, hh, maxIter},
    Table[
     Module[{cr = xmin + (xmax - xmin) (i - 1)/(w - 1), ci = ymin + (ymax - ymin) (j - 1)/(hh - 1), zr = 0., zi = 0., k = 0, t = 0.},
      While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
      k], {j, hh}, {i, w}]];
  g1 = If[Head[mand] === GoCompiledFunction, mand[-2., 1., -1., 1., 31, 21, 50], $Failed];
  g2 = wlMand[-2., 1., -1., 1., 31, 21, 50];
  (* the order of the floating-point operations can differ near the border of the set *)
  same = If[MatrixQ[g1] && Dimensions[g1] === {21, 31}, Count[Flatten[g1 - g2], 0], 0];
  check["GoCompile: ParallelTable on goroutines, the Mandelbrot set as in the Wolfram Language (" <>
    ToString[same] <> " of 651 points)", same >= 645];

  (* without a "Name": Compiled and the start of the hash, different for every function *)
  a1 = GoCompile[{{x, _Real}}, x + 1];
  a2 = GoCompile[{{x, _Real}}, x + 2];
  check["GoCompile without a \"Name\": a different program name for every function",
   Head[a1] === GoCompiledFunction && Head[a2] === GoCompiledFunction &&
    StringMatchQ[a1["Name"], "Compiled" ~~ Repeated[HexadecimalCharacter, {6}]] && a1["Name"] =!= a2["Name"] &&
    FileBaseName[a1["Executable"]] === a1["Name"] && StringStartsQ[a1["Executable"], cache] &&
    a1[1.] == 2. && a2[1.] == 3.];
  done[mand, a1, a2];

  (* a long loop stops in Go when the call is cancelled, not only the wait in
     the Wolfram Language: no running call is left, the function counts an
     error and still works *)
  long = GoCompile[{{n, _Integer}}, Module[{s = 0.}, Do[s += Sin[k], {k, n}]; s], "Name" -> "LongLoop"];
  plong = GoCompile[{{n, _Integer}}, Total[ParallelTable[Module[{s = 0.}, Do[s += Sin[k j], {k, n}]; s], {j, 8}]],
    "Name" -> "LongParallel"];
  stopped[g_, errors_] := (
    Do[st = GoLinkStatus[g["Link"]]; If[AssociationQ[st] && st["RunningCalls"] === 0, Break[]]; Pause[0.05], {40}];
    AssociationQ[st] && st["RunningCalls"] === 0 &&
     MatchQ[Normal[st["Functions"]], {KeyValuePattern[{"Errors" -> errors}]}]);
  If[Head[long] === GoCompiledFunction && Head[plong] === GoCompiledFunction,
   {tm, xr} = AbsoluteTiming[long[10^12, TimeConstraint -> 0.5]];
   check["GoCompile: TimeConstraint stops a loop in Go (" <> ms[tm] <> ")",
    FailureQ[xr] && xr[[1]] === "GoTimeout" && tm < 1.5 && stopped[long, 1]];
   {tm, xr} = AbsoluteTiming[TimeConstrained[long[10^12], 0.5]];
   check["GoCompile: TimeConstrained stops a loop in Go (" <> ms[tm] <> ")",
    xr === $Aborted && tm < 1.5 && stopped[long, 2]];
   {tm, xr} = AbsoluteTiming[TimeConstrained[plong[10^11], 0.5]];
   check["GoCompile: TimeConstrained stops the goroutines of ParallelTable (" <> ms[tm] <> ")",
    xr === $Aborted && tm < 1.5 && stopped[plong, 1]];
   check["GoCompile: an interrupted function still works",
    Abs[long[100] - Sum[Sin[k], {k, 100.}]] < 10.^-12],
   check["GoCompile: functions with long loops", False]];
  done[long, plong];

  (* random numbers: statistics, not the numbers of the Wolfram Language,
     which come from another generator *)
  mcpi = GoCompile[{{n, _Integer}},
    Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[]^2 <= 1, c++], {n}]; 4. c/n], "Name" -> "MonteCarloPi"];
  ppi = GoCompile[{{s, _Integer}, {n, _Integer}},
    (SeedRandom[s];
     4. Total[ParallelTable[Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[]^2 <= 1, c++], {n}]; c], {8}]]/(8 n)),
    "Name" -> "ParallelPi"];
  draws = GoCompile[{{n, _Integer}},
    {RandomReal[{2, 3}, n], RandomInteger[{1, 6}, n], RandomVariate[NormalDistribution[10, 2], n]}, "Name" -> "Draws"];
  seeded = GoCompile[{{s, _Integer}, {n, _Integer}}, (SeedRandom[s]; RandomReal[1, n]), "Name" -> "Seeded"];
  pseeded = GoCompile[{{s, _Integer}, {n, _Integer}}, (SeedRandom[s]; ParallelTable[RandomReal[], {n}]),
    "Name" -> "ParallelSeeded"];
  If[AllTrue[{mcpi, ppi, draws, seeded, pseeded}, Head[#] === GoCompiledFunction &],
   xr = mcpi[10^6];
   check["GoCompile: Monte Carlo estimate of Pi with RandomReal (" <> ToString[xr] <> ")", Abs[xr - Pi] < 0.01];
   xr = ppi[1, 10^5];
   check["GoCompile: the same estimate in ParallelTable, the same for the same seed (" <> ToString[xr] <> ")",
    Abs[xr - Pi] < 0.015 && ppi[1, 10^5] === xr && ppi[2, 10^5] =!= xr];
   d = draws[30000];
   check["GoCompile: RandomReal, RandomInteger and NormalDistribution: ranges and statistics",
    MatrixQ[d] && Min[d[[1]]] >= 2 && Max[d[[1]]] <= 3 && Union[d[[2]]] === N[Range[6]] &&
     Abs[Mean[d[[3]]] - 10] < 0.1 && Abs[StandardDeviation[d[[3]]] - 2] < 0.1];
   check["GoCompile: without SeedRandom every call gives other numbers", draws[5] =!= draws[5]];
   check["GoCompile: SeedRandom gives the same numbers for the same seed",
    seeded[42, 5] === seeded[42, 5] && seeded[42, 5] =!= seeded[43, 5] &&
     pseeded[3, 1000] === pseeded[3, 1000] && Length[Union[pseeded[3, 1000]]] == 1000],
   check["GoCompile: functions with random numbers", False]];
  done[mcpi, ppi, draws, seeded, pseeded];

  (* reductions on lists, against the Wolfram Language *)
  stats = GoCompile[{{v, _Real, 1}},
    {Max[v], Min[v], Mean[v], Norm[v], Variance[v], StandardDeviation[v], Total[v]}, "Name" -> "ListStats"];
  seqs = GoCompile[{{v, _Integer, 1}}, {Accumulate[v], Reverse[v], Sort[v]}, "Name" -> "Sequences"];
  diffs = GoCompile[{{v, _Integer, 1}}, Differences[v], "Name" -> "Diffs"];
  ranges = GoCompile[{{n, _Integer}}, {Total[Range[n]], Total[Range[3, n, 2]], Length[Range[n, 1, -1]], Max[Range[-n, n]]},
    "Name" -> "Ranges"];
  rrange = GoCompile[{{a, _Real}, {b, _Real}, {dd, _Real}}, Range[a, b, dd], "Name" -> "RealRange"];
  mtotal = GoCompile[{{m, _Real, 2}}, Total[m], "Name" -> "MatrixTotal"];
  If[AllTrue[{stats, seqs, diffs, ranges, rrange, mtotal}, Head[#] === GoCompiledFunction &],
   vs = Table[RandomReal[{-5, 5}, RandomInteger[{2, 30}]], {20}];
   check["GoCompile: Max, Min, Mean, Norm, Variance, StandardDeviation, Total as in the Wolfram Language",
    AllTrue[vs, Max[Abs[stats[#] - N[{Max[#], Min[#], Mean[#], Norm[#], Variance[#], StandardDeviation[#], Total[#]}]]] < 10.^-9 &]];
   vs = Table[RandomInteger[{-9, 9}, RandomInteger[{1, 30}]], {20}];
   check["GoCompile: Accumulate, Reverse, Sort, Differences as in the Wolfram Language",
    AllTrue[vs, seqs[#] === {Accumulate[#], Reverse[#], Sort[#]} && diffs[#] === Differences[#] &]];
   check["GoCompile: Range of integers as in the Wolfram Language",
    AllTrue[{1, 2, 7, 10, 25}, ranges[#] === {Total[Range[#]], Total[Range[3, #, 2]], Length[Range[#, 1, -1]], Max[Range[-#, #]]} &]];
   check["GoCompile: Range of reals as in the Wolfram Language (Range[0., 1., 0.1] has 11 elements)",
    AllTrue[{{0., 1., 0.1}, {1., 2., 0.3}, {2., -1., -0.5}, {0., 1., 2.}},
     Length[rrange @@ #] == Length[Range @@ #] && Max[Abs[rrange @@ # - Range @@ #]] < 10.^-12 &]];
   check["GoCompile: Total of a matrix adds the rows", With[{m = RandomReal[1, {4, 3}]}, Max[Abs[mtotal[m] - Total[m]]] < 10.^-12]];
   check["GoCompile: Max of an empty list gives a Failure", FailureQ[stats[{}]]],
   check["GoCompile: functions with reductions on lists", False]];

  (* matrices and powers elementwise, against the Wolfram Language *)
  matf = GoCompile[{{m, _Real, 2}, {p, _Real, 2}}, Transpose[2 m - 1] + Transpose[p]^2 + Sin[m]/p + Abs[m - p],
    "Name" -> "MatrixArith"];
  vecf = GoCompile[{{v, _Real, 1}, {w, _Real, 1}}, v^2 + v^3 + 2^v + v^w + 1/v + E^v - Abs[v]/w + Sqrt[v],
    "Name" -> "VectorPowers"];
  intm = GoCompile[{{p, _Integer, 2}}, p^3 + 2 p - IdentityMatrix[Length[p]] + Transpose[p], "Name" -> "IntegerMatrix"];
  deriv = GoCompile[{{t, _Real, 1}}, Differences[Sin[t]]/Differences[t], "Name" -> "VectorDivision"];
  If[AllTrue[{matf, vecf, intm, deriv}, Head[#] === GoCompiledFunction &],
   mlist = Table[RandomReal[{0.5, 2}, {3, 3}], {10}];
   plist = Table[RandomReal[{0.5, 2}, {3, 3}], {10}];
   check["GoCompile: arithmetic, powers and functions on matrices as in the Wolfram Language",
    And @@ MapThread[Max[Abs[matf[#1, #2] - (Transpose[2 #1 - 1] + Transpose[#2]^2 + Sin[#1]/#2 + Abs[#1 - #2])]] < 10.^-10 &, {mlist, plist}]];
   check["GoCompile: powers and division of vectors as in the Wolfram Language",
    AllTrue[Table[RandomReal[{0.5, 2}, {2, 6}], {10}],
     With[{v = #[[1]], w = #[[2]]},
       Max[Abs[vecf[v, w] - (v^2 + v^3 + 2^v + v^w + 1/v + E^v - Abs[v]/w + Sqrt[v])]] < 10.^-9] &]];
   check["GoCompile: a matrix of integers stays of integers (p^3, IdentityMatrix, Transpose)",
    AllTrue[Table[RandomInteger[{-5, 5}, {4, 4}], {10}],
     intm[#] === #^3 + 2 # - IdentityMatrix[4] + Transpose[#] &]];
   check["GoCompile: Differences[y]/Differences[t], a vector divided by a vector",
    With[{ts = Range[0., 3., 0.1]}, Max[Abs[deriv[ts] - Differences[Sin[ts]]/Differences[ts]]] < 10.^-12]];
   check["GoCompile: matrices of different shapes give a Failure", FailureQ[matf[{{1., 2.}}, {{1.}}]]],
   check["GoCompile: functions on matrices", False]];
  done[matf, vecf, intm, deriv];

  (* Which, Switch and Return, against the Wolfram Language *)
  sgn = GoCompile[{{x, _Real}}, Which[x < 0, -1, x == 0, 0, True, 1], "Name" -> "WhichSign"];
  fizz = GoCompile[{{n, _Integer}}, Table[Switch[Mod[k, 15], 0, 3, 3 | 6 | 9 | 12, 1, 5 | 10, 2, _, 0], {k, n}],
    "Name" -> "SwitchFizz"];
  first = GoCompile[{{v, _Real, 1}},
    Module[{i = 1}, While[i <= Length[v] && v[[i]] <= 0, i++]; If[i > Length[v], Return[-1]]; i], "Name" -> "FirstPositive"];
  nowhich = GoCompile[{{x, _Real}}, Which[x < 0, -1., x > 0, 1.], "Name" -> "WhichNoTrue"];
  upto3 = GoCompile[{{n, _Integer}}, Module[{s = 0}, Do[Switch[Mod[k, 4], 3, Break[], _, s += k], {k, n}]; s],
    "Name" -> "SwitchBreak"];
  If[AllTrue[{sgn, fizz, first, nowhich, upto3}, Head[#] === GoCompiledFunction &],
   check["GoCompile: Which as in the Wolfram Language", (sgn /@ {-2.5, 0., 0.1, 7.}) === {-1, 0, 1, 1}];
   check["GoCompile: Switch with alternatives and _ as in the Wolfram Language",
    fizz[45] === Table[Switch[Mod[k, 15], 0, 3, 3 | 6 | 9 | 12, 1, 5 | 10, 2, _, 0], {k, 45}]];
   check["GoCompile: Return leaves the function early",
    first[{-1., 0., 2., 3.}] === 3 && first[{-1., -2.}] === -1 && first[{}] === -1];
   check["GoCompile: Which with no True test gives a Failure", nowhich[2.] === 1. && FailureQ[nowhich[0.]]];
   check["GoCompile: Break inside Switch leaves the loop, as in the Wolfram Language",
    upto3[10] === Module[{s = 0}, Do[Switch[Mod[k, 4], 3, Break[], _, s += k], {k, 10}]; s]],
   check["GoCompile: functions with Which, Switch and Return", False]];
  done[sgn, fizz, first, nowhich, upto3];

  check["GoCompile without Go fails with a message",
   Quiet[GoCompile[{{x, _Real}}, x + 1, "GoExecutable" -> "no-such-go", "Rebuild" -> True]] === $Failed];

  done[stats, seqs, diffs, ranges, rrange, mtotal];
  check["GoLinkStop stops the programs of GoCompile", GoLinks[] === {}];
  Pause[0.5];
  check["GoCompileClear removes the programs kept", GoCompileClear[] === cache && ! DirectoryQ[cache]];
  SetEnvironment["GOLINK_CACHE" -> None]];

gocompileTests[];
gocompileRunTests[];

log["\n" <> ToString[nPass] <> " passed, " <> ToString[nFail] <> " failed"];
Export[FileNameJoin[{$testDir, "golink_tests_results.txt"}], StringRiffle[results, "\n"], "Text"];
Print["Results written to ", FileNameJoin[{$testDir, "golink_tests_results.txt"}]];
