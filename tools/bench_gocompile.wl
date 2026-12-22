(* Benchmark of GoCompile: the Mandelbrot set written in the Wolfram Language
   and compiled into Go, against the demo function written in Go by hand and
   against Compile, and against the Wolfram Language not compiled (Table on
   one kernel, ParallelTable on subkernels).

     wolframscript -file tools/bench_gocompile.wl          (make bench-gocompile)

   It uses the GoLink paclet installed (make test-wl installs it) and builds
   against this repository. The times are the best of three calls, after a
   first call; the build of the programs is not counted. The Wolfram Language
   not compiled is measured once on a grid of 1/16 of the points (150 x 100,
   the same region) and scaled by 16; the launch of the subkernels is
   reported apart, since it is paid once per session. *)

(* GoLink is loaded before the rest of the file is read: otherwise GoCompile
   and the other symbols would be created in Global` while reading, and the
   arguments of GoCompile would be evaluated *)
Needs["GoLink`"];

(* the Mandelbrot set in the Wolfram Language, not compiled: tab is Table or
   ParallelTable *)
wlMandelbrot[tab_, w_, h_, iter_] := tab[
   Module[{cr = -2. + 3. (i - 1)/(w - 1), ci = -1. + 2. (j - 1)/(h - 1), zr = 0., zi = 0., k = 0, t = 0.},
    While[k < iter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
    k], {j, h}, {i, w}];

(* the names of the grid are not those of the arguments of the compiled
   functions: Module would rename them inside GoCompile and Compile *)
Module[{root, gw = 600, gh = 400, gIter = 200, args, best, gc, gcSeq, link,
   cfWVM, cfC, crGrid, ciGrid, rows, ref, compare, small, tLaunch, tSeq, tPar, wlSmall, pad},
  root = ParentDirectory[DirectoryName[$InputFileName]];
  Print["Mathematica ", $Version, ", GoLink ", $GoLinkVersion, ", ", $ProcessorCount, " cores"];
  Print["grid ", gw, " x ", gh, ", maxIter ", gIter, "\n"];
  args = {-2., 1., -1., 1., gw, gh, gIter};
  best[f_] := (f[]; Min[Table[First[AbsoluteTiming[f[]]], {3}]]);
  rows = {};

  (* GoCompile, ParallelTable and Table *)
  gc = GoCompile[{{xmin, _Real}, {xmax, _Real}, {ymin, _Real}, {ymax, _Real}, {w, _Integer}, {hh, _Integer}, {maxIter, _Integer}},
    ParallelTable[
     Module[{cr = xmin + (xmax - xmin) (i - 1)/(w - 1), ci = ymin + (ymax - ymin) (j - 1)/(hh - 1), zr = 0., zi = 0., k = 0, t = 0.},
      While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
      k], {j, hh}, {i, w}], "Name" -> "MandelbrotParallel", "GoLinkModule" -> root];
  gcSeq = GoCompile[{{xmin, _Real}, {xmax, _Real}, {ymin, _Real}, {ymax, _Real}, {w, _Integer}, {hh, _Integer}, {maxIter, _Integer}},
    Table[
     Module[{cr = xmin + (xmax - xmin) (i - 1)/(w - 1), ci = ymin + (ymax - ymin) (j - 1)/(hh - 1), zr = 0., zi = 0., k = 0, t = 0.},
      While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
      k], {j, hh}, {i, w}], "Name" -> "MandelbrotSequential", "GoLinkModule" -> root];
  If[Head[gc] =!= GoCompiledFunction || Head[gcSeq] =!= GoCompiledFunction,
   Print["GoCompile failed"]; Exit[1]];
  ref = gc @@ args;
  AppendTo[rows, {"GoCompile, ParallelTable (goroutines)", best[gc @@ args &]}];
  AppendTo[rows, {"GoCompile, Table (one core)", best[gcSeq @@ args &]}];

  (* the demo function, written in Go by hand: smooth values, one goroutine per core *)
  link = GoLinkStart[GoLinkDemoExecutable[], "DefineSymbols" -> False];
  If[Head[link] === GoLinkObject,
   AppendTo[rows, {"Go written by hand (demo Mandelbrot)", best[GoCall[link, "Mandelbrot", Sequence @@ args] &]}];
   GoLinkStop[link]];

  (* Compile: the same loop for one point, Listable on the grid *)
  crGrid = ConstantArray[Range[0, gw - 1] 3./(gw - 1) - 2., gh];
  ciGrid = Transpose[ConstantArray[Range[0, gh - 1] 2./(gh - 1) - 1., gw]];
  cfWVM = Compile[{{cr, _Real}, {ci, _Real}, {maxIter, _Integer}},
    Module[{zr = 0., zi = 0., k = 0, t = 0.},
     While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
     k], RuntimeAttributes -> {Listable}, Parallelization -> True];
  AppendTo[rows, {"Compile (WVM, Listable, parallel)", best[cfWVM[crGrid, ciGrid, gIter] &]}];
  compare = {"Compile WVM", Count[Flatten[cfWVM[crGrid, ciGrid, gIter] - ref], 0]};
  cfC = Quiet[Check[
     Compile[{{cr, _Real}, {ci, _Real}, {maxIter, _Integer}},
      Module[{zr = 0., zi = 0., k = 0, t = 0.},
       While[k < maxIter && zr^2 + zi^2 <= 4., t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
       k], RuntimeAttributes -> {Listable}, Parallelization -> True, CompilationTarget -> "C"],
     $Failed]];
  (* without a C compiler Compile goes back to the WVM without saying so: a
     function compiled to C holds a LibraryFunction *)
  If[Head[cfC] === CompiledFunction && StringContainsQ[ToString[InputForm[cfC]], "LibraryFunction"],
   AppendTo[rows, {"Compile (C, Listable, parallel)", best[cfC[crGrid, ciGrid, gIter] &]}],
   Print["Compile to C: no C compiler found, skipped\n"]];

  (* the Wolfram Language not compiled, on 1/16 of the points *)
  small = {-2., 1., -1., 1., gw/4, gh/4, gIter};
  {tSeq, wlSmall} = AbsoluteTiming[wlMandelbrot[Table, gw/4, gh/4, gIter]];
  AppendTo[rows, {"Wolfram Language, Table (one kernel), scaled x16", 16 tSeq}];
  tLaunch = First[AbsoluteTiming[Quiet[LaunchKernels[]]]];
  If[$KernelCount > 0,
   tPar = First[AbsoluteTiming[wlMandelbrot[ParallelTable, gw/4, gh/4, gIter]]];
   AppendTo[rows, {"Wolfram Language, ParallelTable (" <> ToString[$KernelCount] <> " subkernels), scaled x16", 16 tPar}],
   Print["ParallelTable: no subkernels could be launched, skipped\n"]];

  pad = Max[StringLength /@ rows[[All, 1]]] + 2;
  Scan[Print[StringPadRight[#[[1]], pad], StringPadLeft[ToString[NumberForm[1000 #[[2]], {8, 1}]], 10], " ms   ",
      StringPadLeft[ToString[NumberForm[#[[2]]/rows[[1, 2]], {6, 1}]], 8], " x"] &, rows];
  If[$KernelCount > 0, Print["\nlaunch of the subkernels (once per session): ", ToString[NumberForm[tLaunch, {4, 1}]], " s"]];
  Print["points equal to Compile: ", compare[[2]], " of ", gw gh];
  Print["points of the Wolfram Language not compiled equal to GoCompile (small grid): ",
   Count[Flatten[wlSmall - gc @@ small], 0], " of ", gw gh/16];
  CloseKernels[];
  GoLinkStop /@ {gc, gcSeq};
  ]
