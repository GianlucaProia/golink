(* Static analysis of the Wolfram Language code of GoLink with CodeInspector.

     wolframscript -file tools/lint.wl        (make lint-wl)

   Every finding is printed. The exit code is 1 if a finding is of severity
   Scoping, Warning, Error or Fatal (Remark and Formatting are only shown).
   In the test and build scripts, Print and Exit are intended: the
   SuspiciousSessionSymbol finding is ignored there, not in the paclet.

   CodeInspector is part of recent versions; for Mathematica 12.1 install it
   once with
     PacletInstall["CodeParser"]; PacletInstall["CodeFormatter"]; PacletInstall["CodeInspector"]
*)

Module[{root, files, scripts, failing, minConfidence, lints, show, bad, total = 0, nBad = 0},
  root = ParentDirectory[DirectoryName[$InputFileName]];
  minConfidence = 0.75;
  failing = {"Scoping", "Warning", "Error", "Fatal"};
  files = {
    FileNameJoin[{root, "paclet", "GoLink", "Kernel", "GoLink.wl"}],
    FileNameJoin[{root, "paclet", "GoLink", "Kernel", "GoCompile.wl"}],
    FileNameJoin[{root, "paclet", "GoLink", "PacletInfo.m"}],
    FileNameJoin[{root, "tests", "wl", "golink_tests.wl"}],
    FileNameJoin[{root, "tools", "build_and_test.wl"}],
    FileNameJoin[{root, "tools", "lint.wl"}],
    FileNameJoin[{root, "tools", "bench_gocompile.wl"}]};
  scripts = Drop[files, 3];

  If[Quiet[Needs["CodeInspector`"]] === $Failed,
    Print["CodeInspector is not installed. In Mathematica 12.1 install it once with\n",
      "  PacletInstall[\"CodeParser\"]; PacletInstall[\"CodeFormatter\"]; PacletInstall[\"CodeInspector\"]"];
    Exit[2]];

  show[file_, lint_] := Module[{src = Lookup[lint[[4]], CodeParser`Source, {{0, 0}, {0, 0}}]},
    Print[FileNameDrop[file, FileNameDepth[root]], ":", src[[1, 1]], ":", src[[1, 2]], ": ",
      lint[[3]], " ", lint[[1]], ": ", lint[[2]]]];

  Do[
    lints = Quiet[CodeInspector`CodeInspect[File[f], ConfidenceLevel -> minConfidence,
       "SeverityExclusions" -> {}]];
    If[! ListQ[lints], Print[f, ": cannot be analysed: ", lints]; nBad++; Continue[]];
    If[MemberQ[scripts, f], lints = Select[lints, #[[1]] =!= "SuspiciousSessionSymbol" &]];
    bad = Select[lints, MemberQ[failing, #[[3]]] &];
    total += Length[lints]; nBad += Length[bad];
    Scan[show[f, #] &, lints],
    {f, files}];

  Print[Length[files], " files, ", total, " findings, ", nBad, " of severity ",
    StringRiffle[failing, ", "]];
  Exit[If[nBad == 0, 0, 1]]
]
