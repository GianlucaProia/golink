(* ::Package:: *)
(* Builds GoLink-<version>.paclet from the GoLink folder next to this file,
   installs it, and runs golink_tests.wl. Run it in a fresh kernel
   (Evaluation > Quit Kernel first). *)

dir = If[StringQ[$InputFileName] && $InputFileName =!= "",
   DirectoryName[$InputFileName], NotebookDirectory[]];
pacletDir = FileNameJoin[{dir, "GoLink"}];

If[MemberQ[$Packages, "GoLink`"],
  Print["GoLink is already loaded in this kernel: quit the kernel and run this file again."];
  Abort[]];

archive = If[Names["System`CreatePacletArchive"] =!= {},
   CreatePacletArchive[pacletDir, dir],
   PacletManager`PackPaclet[pacletDir, dir]];
Print["Archive: ", archive];

Quiet[PacletUninstall["GoLink"]];
installed = Quiet[PacletInstall[archive, ForceVersionInstall -> True]];
If[Head[installed] =!= PacletObject, installed = PacletInstall[archive]];
Print["Installed: ", installed];

Get[FileNameJoin[{dir, "golink_tests.wl"}]];
