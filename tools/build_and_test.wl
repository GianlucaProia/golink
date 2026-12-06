(* ::Package:: *)
(* Builds GoLink-<version>.paclet, installs it and runs the test suite.

   It works from two places:
   - tools/ inside the repository: uses ../paclet/GoLink and
     ../tests/wl/golink_tests.wl, and writes the .paclet to ../dist/.
     The demo executables must be built first: go run ./tools/builddemo
   - the folder of GoLink-<version>-paclet-folder.zip (from GitHub Actions):
     uses GoLink/ and golink_tests.wl next to this file.

   Run it in a fresh kernel (Evaluation > Quit Kernel first). *)

Module[{dir, root, pacletDir, testFile, outDir, info, version, demo, archive, installed},
 dir = If[StringQ[$InputFileName] && $InputFileName =!= "",
   DirectoryName[$InputFileName], NotebookDirectory[]];

 (* 1. where are we? *)
 root = ParentDirectory[dir];
 Which[
  DirectoryQ[FileNameJoin[{dir, "GoLink"}]],                      (* paclet-folder zip *)
  pacletDir = FileNameJoin[{dir, "GoLink"}];
  testFile = FileNameJoin[{dir, "golink_tests.wl"}];
  outDir = dir,
  DirectoryQ[FileNameJoin[{root, "paclet", "GoLink"}]],           (* repository *)
  pacletDir = FileNameJoin[{root, "paclet", "GoLink"}];
  testFile = FileNameJoin[{root, "tests", "wl", "golink_tests.wl"}];
  outDir = FileNameJoin[{root, "dist"}],
  True,
  Print["Cannot find the GoLink paclet folder. Run this file either from tools/ in the ",
   "repository or from the folder of GoLink-<version>-paclet-folder.zip."];
  Abort[]];

 (* 2. a fresh kernel? *)
 If[MemberQ[$Packages, "GoLink`"],
  Print["GoLink is already loaded in this kernel: quit the kernel (Evaluation > Quit Kernel) ",
   "and run this file again."];
  Abort[]];

 (* 3. version and demo program *)
 info = Get[FileNameJoin[{pacletDir, "PacletInfo.m"}]];
 version = Association[List @@ info]["Version"];
 demo = FileNameJoin[{pacletDir, "Resources", "bin", $SystemID,
    If[StringStartsQ[$SystemID, "Windows"], "golink-demo.exe", "golink-demo"]}];
 If[! FileExistsQ[demo],
  Print["The demo program for ", $SystemID, " is missing:\n  ", demo, "\n",
   "In the repository, build it first with:  go run ./tools/builddemo\n",
   "Without Go, download GoLink-paclet-folder from the latest run of the CI workflow ",
   "(GitHub > Actions > CI > Artifacts) and run build_and_test.wl from there."];
  Abort[]];
 Print["GoLink ", version, " from ", pacletDir];

 (* 4. archive, install, test *)
 If[! DirectoryQ[outDir], CreateDirectory[outDir]];
 archive = If[Names["System`CreatePacletArchive"] =!= {},
   CreatePacletArchive[pacletDir, outDir],
   PacletManager`PackPaclet[pacletDir, outDir]];
 If[! StringQ[archive] || ! FileExistsQ[archive], Print["Could not create the paclet archive."]; Abort[]];
 Print["Archive: ", archive];

 Quiet[PacletUninstall["GoLink"]];
 installed = Quiet[PacletInstall[archive, ForceVersionInstall -> True]];
 If[Head[installed] =!= PacletObject, installed = PacletInstall[archive]];
 Print["Installed: ", installed];

 Get[testFile];
 ]
