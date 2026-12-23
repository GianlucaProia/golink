(* ::Package:: *)
(* GoLink: call Go functions from the Wolfram Language.                       *)
(* A Go program built with the golink package is started with StartProcess;   *)
(* the two sides talk over a local socket with WXF messages.                   *)
(* MIT License - see LICENSE.                                                  *)

BeginPackage["GoLink`"];

$GoLinkVersion::usage = "$GoLinkVersion is the version of the GoLink paclet.";
GoLinkStart::usage = "GoLinkStart[\"program\"] starts a Go program built with golink, defines a Wolfram Language symbol for each exported function and returns a GoLinkObject. Options: \"Transport\" (\"TCP\" or \"ZMQ\"; Automatic, the default, is \"ZMQ\" from version 15 and \"TCP\" before), \"Context\", \"DefineSymbols\", \"LogFile\" (internal log of GoLink in a file), \"LogLevel\" (minimum level of golink.Log: \"Debug\", \"Info\" (default), \"Warn\" or \"Error\") and \"PrintLog\" (what to print under the evaluating cell: True (default) prints the output of the program and the Warn and Error records, a level such as \"Info\" or \"Debug\" prints the records from that level up, False prints nothing).";
GoCall::usage = "GoCall[link, \"Function\", arg1, arg2, ...] calls an exported Go function. A final argument TimeConstraint -> t limits the call to t seconds; a final \"Timing\" -> True gives <|\"Result\" -> ..., \"GoTime\" -> ..., \"TotalTime\" -> ...|>, the time the function ran in Go and the time of the whole call (the difference is the cost of the link). Both also work with the symbols of the functions. An error of the Go function gives a Failure; if the function panicked, the Failure has the key \"Stack\": the Go functions from the panic to the exported function, with file and line.";
GoFunctions::usage = "GoFunctions[link] lists the exported Go functions with their description, argument names and types, and result types.";
GoLinkStop::usage = "GoLinkStop[link] closes the link, ends the Go program and removes the symbols it defined. It returns an Association that says how the program ended, or a Failure, with a message, if it had already ended, did not quit or ended with an error. GoLinkStop[All] stops every link.";
GoLinkStop::notlinked = "`1` is not an active link: it was already stopped.";
GoLinkStop::ended = "The Go program `1` had already ended by itself, with exit code `2`: see the standard error printed below, if any.";
GoLinkStop::noquit = "The Go program `1` ended without answering the quit request, with exit code `2`.";
GoLinkStop::killed = "The Go program `1` did not end within the time given after the quit request and was killed.";
GoLinkStop::exitcode = "The Go program `1` quit with exit code `2`.";
GoLinkObject::usage = "GoLinkObject[...] represents a running, linked Go program.";
GoLinks::usage = "GoLinks[] returns the active Go links.";
GoLinkGettingStarted::usage = "GoLinkGettingStarted[] opens the Getting Started notebook of GoLink.";
GoLinkDemoExecutable::usage = "GoLinkDemoExecutable[] returns the path of the demo Go program shipped with the paclet for this platform.";
GoStreamStart::usage = "GoStreamStart[link, \"Function\", args...] starts a Go stream function and returns a GoStreamObject. Optional trailing rules: \"MaxItems\" -> n (values kept in the Wolfram Language, default 1000), \"Buffer\" -> n (values Go keeps while waiting to be collected, default 10000), \"Handler\" -> f (called for every value).";
GoStreamData::usage = "GoStreamData[stream] gives the latest values received from the stream. Use it inside Dynamic to watch it update.";
GoStreamRead::usage = "GoStreamRead[stream] collects the values waiting in Go right away and returns the latest values. Useful inside a script, when the automatic collection has no chance to run.";
GoStreamStatus::usage = "GoStreamStatus[stream] gives the state of the stream, the number of values received and lost, and any error; if the stream function panicked, also the \"Stack\" of the panic.";
GoStreamStop::usage = "GoStreamStop[stream] stops the stream.";
GoLinkLog::usage = "GoLinkLog[link] gives the latest log records of the Go program as a Dataset: the lines it wrote on its standard output (level \"Output\") and standard error (\"Stderr\"), and the records of golink.Log (\"Debug\", \"Info\", \"Warn\", \"Error\") with their time and attributes. GoLinkLog[link, n] gives the last n.";
GoLinkLogLevel::usage = "GoLinkLogLevel[link] gives the minimum level of the records of golink.Log. GoLinkLogLevel[link, \"level\"] sets it: \"Debug\", \"Info\", \"Warn\" or \"Error\".";
GoLinkStatus::usage = "GoLinkStatus[link] describes a running Go program: uptime, Go version, system, goroutines, memory, running calls and streams, waiting log records, log and print level, transport, and \"Functions\": for each function called so far, the number of calls, errors and panics and the total, mean and longest time in Go.";
GoLinkPrintLog::usage = "GoLinkPrintLog[link] gives which log records are printed under the evaluating cell: \"Debug\", \"Info\", \"Warn\" or \"Error\" (the records from that level up, with the output of the program), or False. GoLinkPrintLog[link, setting] sets it; True is the same as \"Warn\". It only chooses among the records Go sends: records below GoLinkLogLevel are not created at all.";
GoCompileSource::usage = "GoCompileSource[{{x, _Real}, {n, _Integer}, ...}, body] translates a typed Wolfram Language function, written as for Compile, into the source of a Go program that exports it with golink. As in Compile, the body may use numbers, Booleans, vectors and matrices of numbers ({v, _Real, 1}), arithmetic, comparisons, And, Or, Not, elementary functions, Part, Length, Total, Dot, ConstantArray, Table, ParallelTable (on goroutines), Module (every variable with an initial value), If, Do, While, For and assignments. Option \"Name\" (default \"Compiled\"): the name of the Go function. Experimental.";
GoCompile::usage = "GoCompile[{{x, _Real}, {n, _Integer}, ...}, body] translates the function as GoCompileSource does, builds it with go build and starts it, and gives a GoCompiledFunction to call as f[x, n]. The same function is built once and kept. Go must be installed. Options: \"Name\" (Automatic: Compiled and the start of a hash of the function), \"GoExecutable\" (default \"go\"), \"GoLinkModule\" (a local copy of the golink module), \"CacheDirectory\" (where the programs are kept; Automatic: GOLINK_CACHE or $UserBaseDirectory/ApplicationData/GoLink/compiled), \"Rebuild\" (default False), \"Transport\". Experimental.";
GoCompileClear::usage = "GoCompileClear[] removes the programs kept by GoCompile; GoCompileClear[dir] those in dir. It gives the directory. Stop the compiled functions first: on Windows a running program cannot be removed.";
GoCompiledFunction::usage = "GoCompiledFunction[...] is a Wolfram Language function compiled into Go by GoCompile: f[args] calls it, f[\"Source\"] gives the Go source, GoLinkStop[f] stops its program.";
GoStreamObject::usage = "GoStreamObject[...] represents a stream of values produced by a Go function.";

GoLinkStart::start = "The Go program did not start correctly: `1`";
GoLinkStart::nofile = "File not found: `1`";
GoLinkStart::conn = "Could not connect to the Go program (`1`).";
GoLinkStart::shadow = "`1` has the same name as a built-in symbol: use `2` for the Go function.";
GoLinkStart::hidden = "`1` has definitions and hides the Go function `2`: use `2`, or Remove[`1`].";
GoLinkStart::printlog = "\"PrintLog\" must be True, False, \"Debug\", \"Info\", \"Warn\" or \"Error\", not `1`.";
GoLinkPrintLog::level = "The setting must be True, False, \"Debug\", \"Info\", \"Warn\" or \"Error\", not `1`.";
GoLinkStart::reqmode = "ZMQ in REQ mode: calls cannot be interrupted.";
GoCompile::nogo = "Go was not found (`1`): install it from https://go.dev/dl, or give its path with the option \"GoExecutable\".";
GoCompile::build = "go build failed:\n`1`";
GoCompileClear::busy = "`1` could not be removed completely: stop the compiled functions with GoLinkStop first.";
GoCompileSource::unsupported = "`1` cannot be translated to Go: `2`.";
GoCompileSource::name = "The \"Name\" must be a string starting with a capital letter, followed by letters and digits: `1`.";
GoLinkDemoExecutable::nodemo = "No demo program for this platform (`1`).";

Begin["`Private`"];

$GoLinkVersion = "0.12.0";
$packageDirectory = DirectoryName[$InputFileName];

$links = <||>;       (* link key -> GoLinkObject *)
$nextId = <||>;      (* link key -> next request id *)

GoLinkDemoExecutable[] := Module[{file},
  file = FileNameJoin[{ParentDirectory[$packageDirectory], "Resources", "bin", $SystemID,
     If[StringStartsQ[$SystemID, "Windows"], "golink-demo.exe", "golink-demo"]}];
  If[FileExistsQ[file], file, Message[GoLinkDemoExecutable::nodemo, $SystemID]; $Failed]];

GoLinkGettingStarted[] := With[{nb = FileNameJoin[{ParentDirectory[$packageDirectory], "Examples", "GettingStarted.nb"}]},
  If[FileExistsQ[nb], NotebookOpen[nb], $Failed]];

Options[GoLinkStart] = {"Transport" -> Automatic, "Context" -> Automatic,
   "DefineSymbols" -> True, "LogFile" -> None, "LogLevel" -> "Info", "PrintLog" -> True};

GoLinkStart[exe_String, OptionsPattern[]] := Module[
  {transport = transportFor[OptionValue["Transport"]], print = printSetting[OptionValue["PrintLog"]],
   proc, line, port, sock, mode, key, link, ctx},
  If[! FileExistsQ[exe], Message[GoLinkStart::nofile, exe]; Return[$Failed]];
  If[print === $Failed, Message[GoLinkStart::printlog, OptionValue["PrintLog"]]; Return[$Failed]];
  proc = StartProcess[Join[{exe, "-golink-transport", ToLowerCase[transport]},
     If[StringQ[OptionValue["LogFile"]], {"-golink-log", OptionValue["LogFile"]}, {}],
     If[StringQ[OptionValue["LogLevel"]], {"-golink-log-level", ToLowerCase[OptionValue["LogLevel"]]}, {}]]];
  If[FailureQ[proc], Return[proc]];
  line = ReadLine[proc];
  If[! StringQ[line] || ! StringStartsQ[line, "GOLINK READY"],
   Quiet[KillProcess[proc]];
   Message[GoLinkStart::start, line]; Return[$Failed]];
  port = ToExpression[Last[StringSplit[line]]];
  warmUpSockets[];
  {sock, mode} = connect[transport, port];
  If[sock === $Failed,
   Quiet[KillProcess[proc]];
   Message[GoLinkStart::conn, transport]; Return[$Failed]];
  If[mode === "ZMQ_REQ", Message[GoLinkStart::reqmode]];
  key = CreateUUID[];
  ctx = If[OptionValue["Context"] === Automatic, contextFor[exe], OptionValue["Context"]];
  link = GoLinkObject[<|"Key" -> key, "Executable" -> exe, "Process" -> proc,
     "Socket" -> sock, "Transport" -> transport, "Mode" -> mode, "Port" -> port,
     "Context" -> If[TrueQ[OptionValue["DefineSymbols"]], ctx, None]|>];
  $links[key] = link;
  $logs[key] = {};
  $printLevel[key] = print;
  $nextId[key] = 1;
  If[TrueQ[OptionValue["DefineSymbols"]], defineSymbols[link, ctx]];
  link
  ];

(* "golink-demo.exe" -> "GolinkDemo`" *)
contextFor[exe_] := StringJoin[Capitalize /@ StringSplit[FileBaseName[exe], Except[WordCharacter] | "_"]] <> "`";

connect["ZMQ", port_] := Catch[
   Do[
    With[{s = Quiet[SocketConnect[{"127.0.0.1", port}, m]]},
     If[Head[s] === SocketObject, Throw[{s, m}]]],
    {m, {"ZMQ_DEALER", "ZMQ_REQ"}}];
   {$Failed, None}];
(* In Wolfram Language 15.0 on Windows the first socket connection of a
   kernel crashes the kernel about once in seven times, with TCP and, more
   rarely, ZMQ. Opening and closing a listening socket first prevents it
   (0 crashes in 70 fresh kernels, against 10). Done once per kernel, only
   from version 13: 12.1 never showed the crash. *)
$socketsWarm = False;
warmUpSockets[] := If[! $socketsWarm,
   If[$VersionNumber >= 13, Quiet[Close[SocketOpen[Automatic]]]];
   $socketsWarm = True];

connect["TCP", port_] := Module[{s = Quiet[SocketConnect[{"127.0.0.1", port}, "TCP"]]},
  If[Head[s] === SocketObject, {s, "TCP"}, {$Failed, None}]];
connect[_, _] := {$Failed, None};

(* The transport for the "Transport" option. Automatic is TCP, the fastest
   for small calls in 12.1 (0.5 ms against 3 ms), except from version 15,
   where TCP sockets are slow (8 MB in 5.7 s against 0.2 s with ZMQ, same
   latency of ~11 ms) and crash the kernel more often at the first
   connection. 13 and 14 are not measured, so they keep TCP. *)
transportFor[Automatic] := If[$VersionNumber >= 15, "ZMQ", "TCP"];
transportFor[t_String] := ToUpperCase[t];
transportFor[t_] := t;

(* ---- Wolfram Language symbols for the Go functions ---- *)

defineSymbols[link_GoLinkObject, ctx_String] := Module[{fs = functionList[link], shadowed = {}, hidden = {}},
  If[! ListQ[fs], Return[$Failed]];
  Do[
   With[{name = f["Name"], usage = usageText[f]},
    If[Names["System`" <> name] =!= {}, AppendTo[shadowed, name]];
    hidden = Join[hidden, clearHiding[name, ctx]];
    ToExpression[ctx <> name, InputForm,
     Function[s,
      Unprotect[s]; ClearAll[s];
      If[TrueQ[f["Stream"]],
       s[args___] := GoStreamStart[link, name, args],
       s[args___] := GoCall[link, name, args]];
      s::usage = usage,
      HoldAll]]],
   {f, fs}];
  If[! MemberQ[$ContextPath, ctx], AppendTo[$ContextPath, ctx]];
  Scan[Message[GoLinkStart::shadow, #, ctx <> #] &, shadowed];
  Scan[Message[GoLinkStart::hidden, #[[1]], #[[2]]] &, hidden];
  ];

(* A symbol with the same name in $Context or Global` comes first in the
   search and hides the one of the Go function. Such a symbol is usually left
   by an evaluation before GoLinkStart or after GoLinkStop, and has no
   definitions: it is removed. One with definitions is the user's: it is kept,
   and returned as {symbol, Go symbol} for a message. *)
clearHiding[name_String, ctx_String] := Module[{hiding = {}},
  Scan[
   With[{full = # <> name},
     If[Names[full] =!= {},
      If[ToExpression[full, InputForm, emptySymbolQ],
       Quiet[Remove[full]],
       AppendTo[hiding, {full, ctx <> name}]]]] &,
   DeleteCases[DeleteDuplicates[{$Context, "Global`"}], ctx]];
  hiding];

SetAttributes[emptySymbolQ, HoldAll];
emptySymbolQ[s_Symbol] := OwnValues[s] === {} &&
   And @@ (#[s] === {} & /@ {DownValues, UpValues, SubValues, NValues,
       FormatValues, DefaultValues, Messages, Attributes, Options});
emptySymbolQ[_] := False;

(* the arrow between arguments and results in the usage messages; built from
   its code because \[RightArrow] is also an operator of the language *)
$arrow = FromCharacterCode[16^^2192];

(* Usage message from the function's description: names and types of the
   arguments (Sensor[period float64]), results, kind and the Doc text.
   Programs built with GoLink before 0.4.0 send no names and no description. *)
usageText[f_] := Module[{types = f["Arguments"], names = Lookup[f, "ArgumentNames", {}],
    doc = Lookup[f, "Description", ""]},
  f["Name"] <> "[" <>
   StringRiffle[If[Length[names] == Length[types] && names =!= {},
     MapThread[#1 <> " " <> #2 &, {names, types}], types], ", "] <>
   "] " <> $arrow <> " " <> StringRiffle[f["Results"], ", "] <> "   (" <>
   Which[TrueQ[f["Stream"]], "Go stream: returns a GoStreamObject",
    TrueQ[f["Cancellable"]], "Go function, interruptible",
    True, "Go function"] <> ")" <>
   If[StringQ[doc] && doc =!= "", "\n" <> doc, ""]];

(* ---- sending and receiving one message ---- *)

le32[n_Integer] := ByteArray[Reverse[IntegerDigits[n, 256, 4]]];
fromLE32[b_ByteArray] := Normal[b[[1 ;; 4]]] . {1, 256, 65536, 16777216};

(* In Mathematica 12.1 BinaryWrite on a ZMQ socket sends only the first 1024
   bytes of a message: use the internal function that writes the whole message
   when it exists. *)
zmqWrite[sock_, bytes_] := If[Names["ZeroMQLink`ZMQSocketWriteMessage"] =!= {},
   Symbol["ZeroMQLink`ZMQSocketWriteMessage"][sock, bytes],
   BinaryWrite[sock, bytes]];

send[GoLinkObject[a_], bytes_ByteArray] := Switch[a["Transport"],
   "ZMQ", zmqWrite[a["Socket"], bytes],
   "TCP", tcpWrite[a["Key"], a["Socket"], Join[le32[Length[bytes]], bytes]]];

(* In Wolfram Language 15.0 BinaryWrite on a TCP socket costs a few ms per
   call plus ~7.5 us per byte (64 KB take half a second, 8 MB hang), while
   SocketWriteMessage writes 1 MB in ~50 ms. SocketWriteMessage is
   experimental and documented for web sockets only, so it is used when it
   exists, in blocks of 1 MB, and if it ever fails the link goes back to
   BinaryWrite for good, from the block that failed. In 12.1 it does not
   exist and BinaryWrite is fast. *)
$hasSocketWrite = Names["System`SocketWriteMessage"] =!= {};
$writeBlock = 2^20;
$fastWrite = <||>;   (* link key -> False once SocketWriteMessage failed *)
tcpWrite[key_, sock_, all_ByteArray] := Module[{n = Length[all], i = 1, r},
  If[$hasSocketWrite && Lookup[$fastWrite, key, True],
   While[i <= n,
    r = Quiet[Check[Symbol["SocketWriteMessage"][sock, all[[i ;; Min[i + $writeBlock - 1, n]]]], $Failed]];
    If[r =!= Null, $fastWrite[key] = False; Break[]];   (* Null when it worked *)
    i += $writeBlock]];
  If[i <= n, BinaryWrite[sock, If[i == 1, all, all[[i ;;]]]]]];

receive[link : GoLinkObject[a_]] := Switch[a["Transport"],
   "ZMQ", SocketReadMessage[a["Socket"]],
   "TCP", receiveTCP[link]];

(* TCP is a byte stream: one read may hold the end of a message and the start
   of the next; the rest is kept in $buffer for the next read. Reads are done
   in chunks because ReadByteArray on a socket blocks in Mathematica 12.1. *)
$buffer = <||>;   (* link key -> unconsumed ByteArray, or None *)

receiveTCP[GoLinkObject[a_]] := Catch[Module[
  {key = a["Key"], sock = a["Socket"], chunks, have, n = -1, b, all},
  b = Lookup[$buffer, key, None];
  chunks = If[ByteArrayQ[b], {b}, {}];
  have = If[ByteArrayQ[b], Length[b], 0];
  If[have >= 4, n = fromLE32[b]];
  While[n < 0 || have < 4 + n,
   b = SocketReadMessage[sock];
   If[! ByteArrayQ[b], Throw[$Failed]];
   chunks = {chunks, b}; have += Length[b];
   If[n < 0 && have >= 4, n = fromLE32[Join @@ Flatten[chunks]]]];
  all = If[Length[Flatten[chunks]] == 1, First[Flatten[chunks]], Join @@ Flatten[chunks]];
  $buffer[key] = If[Length[all] > 4 + n, all[[5 + n ;;]], None];
  If[n == 0, ByteArray[{}], all[[5 ;; 4 + n]]]
  ]];

nextId[GoLinkObject[a_]] := With[{k = a["Key"]}, $nextId[k] = Lookup[$nextId, k, 1] + 1; $nextId[k] - 1];

sendCancel[link : GoLinkObject[a_], id_] :=
  If[a["Mode"] =!= "ZMQ_REQ", Quiet[send[link, BinarySerialize[<|"op" -> "cancel", "target" -> id|>]]]];

(* Sends a request and waits for the response with the same id.
   Reads are blocking (fast), but during long calls Go sends a progress message
   every 50 ms, so the kernel regains control regularly to honour aborts and
   time limits. (SocketReadyQ is not used: on Windows it costs ~16 ms.)
   Responses of calls interrupted earlier are discarded.
   WithLocalSettings runs the cleanup on every way out (response, abort,
   TimeConstrained, error): if no response arrived, Go is told to cancel. *)
request[link : GoLinkObject[_], req_Association, limit_ : Infinity] := Module[
  {id = nextId[link], t0, raw, resp, done = False},
  send[link, BinarySerialize[Append[req, "id" -> id]]];
  t0 = AbsoluteTime[];
  Internal`WithLocalSettings[
   $requestDepth++,
   Catch[
    While[True,
     raw = receive[link];
     If[! ByteArrayQ[raw],
      done = True;
      Throw[Failure["GoLinkError", <|"MessageTemplate" -> "The connection to the Go program was lost."|>]]];
     resp = BinaryDeserialize[raw];
     If[AssociationQ[resp] && KeyExistsQ[resp, "log"], takeLog[link, resp]];
     Which[
      ! AssociationQ[resp] || resp["id"] =!= id, Null,      (* stale response: discard *)
      ! TrueQ[resp["progress"]], done = True; Throw[resp],  (* final response *)
      True, Null];                                          (* progress *)
     If[limit =!= Infinity && AbsoluteTime[] - t0 > limit,
      sendCancel[link, id]; done = True;
      Throw[Failure["GoTimeout", <|"MessageTemplate" -> "Time limit of `1` s exceeded.",
          "MessageParameters" -> {limit}|>]]]
     ]],
   $requestDepth--; If[! done, sendCancel[link, id]]]
  ];

(* ---- log ----
   Go collects the lines written by the program on its standard output and
   error, and the records of golink.Log, and sends them with the next message
   ("log" -> {records}, "logLost" -> k). They are kept here, the latest
   $logSize per link. The output, and the records from the print level of the
   link up ("Warn" by default), are also printed. *)

$logs = <||>;        (* link key -> latest records *)
$logSize = 1000;     (* records kept per link *)
$printLimit = 100;   (* lines printed per message; the rest only in GoLinkLog *)
$printLevel = <||>;  (* link key -> lowest level printed, or False *)
$levelRank = <|"Debug" -> 1, "Info" -> 2, "Warn" -> 3, "Error" -> 4|>;

(* the value of "PrintLog": True -> "Warn", False -> False, a level (any case)
   -> that level; anything else -> $Failed *)
printSetting[True] = "Warn";
printSetting[False | None] = False;
printSetting[l_String] := With[{c = Capitalize[ToLowerCase[l]]}, If[KeyExistsQ[$levelRank, c], c, $Failed]];
printSetting[_] = $Failed;

(* is the record printed at print level lvl? the output always is *)
printQ[lvl_][r_] := MemberQ[{"Output", "Stderr"}, r["Level"]] ||
   Lookup[$levelRank, r["Level"], 0] >= $levelRank[lvl];

GoLinkPrintLog[GoLinkObject[a_]] := Lookup[$printLevel, a["Key"], False];
GoLinkPrintLog[GoLinkObject[a_], setting_] := With[{v = printSetting[setting]},
  If[v === $Failed, Message[GoLinkPrintLog::level, setting]; $Failed, $printLevel[a["Key"]] = v]];

takeLog[GoLinkObject[a_], resp_Association] := Module[
  {recs = resp["log"], lost = Lookup[resp, "logLost", 0], lvl = Lookup[$printLevel, a["Key"], False], all, shown},
  If[! ListQ[recs], Return[Null]];
  all = Join[Lookup[$logs, a["Key"], {}], recs];
  $logs[a["Key"]] = If[Length[all] > $logSize, Take[all, -$logSize], all];
  If[lvl =!= False,
   shown = Select[recs, printQ[lvl]];
   Scan[printRecord, Take[shown, UpTo[$printLimit]]];
   If[Length[shown] > $printLimit,
    Print[Style[ToString[Length[shown] - $printLimit] <> " more lines: see GoLinkLog", Gray]]];
   If[IntegerQ[lost] && lost > 0,
    Print[Style[ToString[lost] <> " log records dropped in Go: the program wrote faster than they were collected", Gray]]]];
  ];

(* the attributes of a record, as " key=value" (1.2 s for a Quantity) *)
attrText[r_] := StringJoin[KeyValueMap[" " <> ToString[#1] <> "=" <> TextString[#2] &,
    KeyDrop[r, {"Time", "Level", "Message"}]]];

printRecord[r_] := Switch[r["Level"],
   "Output", Print[r["Message"]],
   "Stderr", Print[Style[r["Message"], Darker[Orange]]],
   "Debug", Print[Style["Go Debug: " <> r["Message"] <> attrText[r], Gray]],
   "Info", Print[Style["Go Info: " <> r["Message"] <> attrText[r], Darker[Blue]]],
   "Warn", Print[Style["Go Warn: " <> r["Message"] <> attrText[r], Darker[Orange]]],
   "Error", Print[Style["Go Error: " <> r["Message"] <> attrText[r], Red]],
   _, Null];

(* ---- streams ----
   Stream values wait in a buffer in Go until the Wolfram Language side
   collects them ("drain") on the normal channel. A ScheduledTask collects every
   $streamInterval seconds while the kernel is free; GoStreamRead collects at
   once. (Pushing values with SocketListen loses most of them in 12.1.) *)

$streams = <||>;       (* stream key -> state *)
$streamData = <||>;    (* stream key -> latest values *)
$streamInterval = 0.2; (* seconds between automatic collections *)
$pollTask = None;
$requestDepth = 0;     (* > 0 while a request waits: the task stays out *)

streamKey[linkKey_, id_] := linkKey <> "/" <> ToString[id];
setStream[sk_, k_, v_] := ($streams[sk] = Append[$streams[sk], k -> v]);
activeQ[sk_] := MemberQ[{"Running", "Stopping"}, Lookup[Lookup[$streams, sk, <||>], "Status"]];

(* Collects the values waiting in Go for one stream. *)
pull[sk_] := Module[{st = $streams[sk], resp, r, items, d},
  If[! activeQ[sk], Return[Null]];
  resp = request[st["Link"], <|"op" -> "drain", "target" -> st["Id"]|>, 5];
  If[! (AssociationQ[resp] && TrueQ[resp["ok"]]),
   setStream[sk, "Status", "Closed"]; Return[Null]];
  r = resp["result"];
  items = r["items"];
  If[Length[items] > 0,
   d = Join[Lookup[$streamData, sk, {}], items];
   If[Length[d] > st["MaxItems"], d = Take[d, -st["MaxItems"]]];
   $streamData[sk] = d;
   setStream[sk, "Count", st["Count"] + Length[items]];
   If[st["Handler"] =!= None, Scan[Quiet[Check[st["Handler"][#], Null]] &, items]]];
  setStream[sk, "Lost", r["lost"]];
  If[StringQ[r["error"]], setStream[sk, "Error", r["error"]]];
  If[ListQ[r["stack"]], setStream[sk, "Stack", r["stack"]]];
  If[r["status"] =!= "Running" || st["Status"] =!= "Stopping", setStream[sk, "Status", r["status"]]];
  ];

pollAll[] := Module[{active},
  If[$requestDepth > 0, Return[Null]];   (* a call is in progress: try again next time *)
  active = Select[Keys[$streams], activeQ];
  Scan[pull, active];
  If[Select[Keys[$streams], activeQ] === {}, stopPolling[]]];

ensurePolling[] := If[$pollTask === None,
   $pollTask = SessionSubmit[ScheduledTask[pollAll[], $streamInterval]]];
stopPolling[] := If[$pollTask =!= None, Quiet[TaskRemove[$pollTask]]; $pollTask = None];

GoStreamStart[link : GoLinkObject[a_], name_String, args___] := Module[
  {as = {args}, opts = <|"MaxItems" -> 1000, "Handler" -> None, "Buffer" -> 10000|>, resp, id, sk},
  While[as =!= {} && MatchQ[Last[as], ("MaxItems" | "Handler" | "Buffer") -> _],
   opts[Last[as][[1]]] = Last[as][[2]]; as = Most[as]];
  resp = request[link, <|"op" -> "stream", "function" -> name, "args" -> as,
     "buffer" -> opts["Buffer"]|>, 10];
  If[! (AssociationQ[resp] && TrueQ[resp["ok"]]),
   Return[If[FailureQ[resp], resp,
     Failure["GoError", <|"MessageTemplate" -> "`Function`: `Message`",
       "MessageParameters" -> <|"Function" -> name, "Message" -> resp["error"]|>|>]]]];
  id = resp["result"];
  sk = streamKey[a["Key"], id];
  $streams[sk] = <|"Link" -> link, "Id" -> id, "Function" -> name, "Status" -> "Running",
    "Count" -> 0, "Lost" -> 0, "MaxItems" -> opts["MaxItems"], "Handler" -> opts["Handler"],
    "Error" -> None|>;
  $streamData[sk] = {};
  ensurePolling[];
  GoStreamObject[<|"Key" -> sk, "Id" -> id, "Function" -> name, "Link" -> link|>]
  ];

GoStreamData[GoStreamObject[s_]] := Lookup[$streamData, s["Key"], {}];

GoStreamRead[obj : GoStreamObject[s_]] := (pull[s["Key"]]; GoStreamData[obj]);

GoStreamStatus[GoStreamObject[s_]] := With[{st = Lookup[$streams, s["Key"], <||>]},
   Join[<|"Function" -> s["Function"], "Status" -> Lookup[st, "Status", "Unknown"],
     "Count" -> Lookup[st, "Count", 0], "Lost" -> Lookup[st, "Lost", 0],
     "Error" -> Lookup[st, "Error", None]|>,
    If[ListQ[st["Stack"]], <|"Stack" -> st["Stack"]|>, <||>]]];

GoStreamStop[GoStreamObject[s_]] := (
   If[Lookup[Lookup[$streams, s["Key"], <||>], "Status"] === "Running",
    setStream[s["Key"], "Status", "Stopping"];
    sendCancel[s["Link"], s["Id"]]];
   Null);

Format[GoStreamObject[s_Association]] :=
  "GoStreamObject[" <> s["Function"] <> ", " <> ToString[Lookup[Lookup[$streams, s["Key"], <||>], "Status", "?"]] <> "]";

(* ---- public functions ---- *)

GoCall[link_GoLinkObject, name_String, args___] := Module[
  {a = {args}, limit = Infinity, timing = False, resp, t, result},
  (* trailing options: TimeConstraint -> t, "Timing" -> True|False *)
  While[a =!= {} && MatchQ[Last[a], (TimeConstraint -> _?Positive) | ("Timing" -> True | False)],
   If[First[Last[a]] === TimeConstraint, limit = Last[a][[2]], timing = Last[a][[2]]];
   a = Most[a]];
  {t, resp} = AbsoluteTiming[request[link, <|"op" -> "call", "function" -> name, "args" -> a|>, limit]];
  result = Which[
    FailureQ[resp], resp,
    TrueQ[resp["ok"]], resp["result"],
    True, goFailure[name, resp]];
  If[timing,
   <|"Result" -> result,
    "GoTime" -> If[AssociationQ[resp] && NumberQ[resp["elapsed"]], Quantity[resp["elapsed"], "Seconds"],
      Missing["NotAvailable"]],
    "TotalTime" -> Quantity[t, "Seconds"]|>,
   result]
  ];

(* the Failure of an error response; a panic adds its stack *)
goFailure[name_, resp_] := Failure["GoError", Join[
    <|"MessageTemplate" -> "`Function`: `Message`",
     "MessageParameters" -> <|"Function" -> name, "Message" -> resp["error"]|>|>,
    If[ListQ[resp["stack"]], <|"Stack" -> resp["stack"]|>, <||>]]];

functionList[link_GoLinkObject] := Module[{resp = request[link, <|"op" -> "list"|>, 10]},
  If[AssociationQ[resp] && TrueQ[resp["ok"]], resp["result"], $Failed]];

GoFunctions[link_GoLinkObject] := With[{fs = functionList[link]},
  If[ListQ[fs], Dataset[Join[KeyTake[#, {"Name", "Description"}], #] & /@ fs], fs]];

GoLinks[] := Values[$links];

(* what Go reports, with the side of the link that only the kernel knows *)
GoLinkStatus[link : GoLinkObject[a_]] := Module[{resp = request[link, <|"op" -> "status"|>, 10], r},
  Which[
   FailureQ[resp], resp,
   TrueQ[resp["ok"]] && AssociationQ[resp["result"]],
   r = resp["result"];
   Join[
    <|"Program" -> FileNameTake[a["Executable"]], "Transport" -> a["Transport"], "Port" -> a["Port"],
     "PrintLog" -> GoLinkPrintLog[link]|>,
    KeyDrop[r, "Functions"],
    <|"Functions" -> Dataset[Lookup[r, "Functions", {}]]|>],
   True, Failure["GoError", <|"MessageTemplate" -> "`1`", "MessageParameters" -> {Lookup[resp, "error", "no status"]}|>]]];

GoLinkLog[link : GoLinkObject[a_], n_ : All] := (
   Quiet[request[link, <|"op" -> "log"|>, 5]];   (* collects the records still waiting in Go *)
   Dataset[With[{l = Lookup[$logs, a["Key"], {}]}, If[n === All, l, Take[l, -Min[n, Length[l]]]]]]);

GoLinkLogLevel[link_GoLinkObject, level_String : ""] := Module[{resp},
  resp = request[link, If[level === "", <|"op" -> "loglevel"|>, <|"op" -> "loglevel", "level" -> level|>], 5];
  Which[
   FailureQ[resp], resp,
   TrueQ[resp["ok"]], resp["result"],
   True, Failure["GoError", <|"MessageTemplate" -> "`1`", "MessageParameters" -> {resp["error"]}|>]]];

(* GoLinkStop asks the program to quit, waits for it to end (killing it after
   $stopWait seconds), closes the link and removes its symbols. It returns what
   happened: an Association when the program quit on request with exit code 0,
   otherwise a Failure with a message, also when the program had already ended
   by itself (a panic outside the calls, a fatal error, os.Exit). The Go runtime
   writes those errors on the real standard error of the process, which the
   kernel reads at the end: its last lines go in the Failure and are printed. *)
$stopWait = 2;          (* seconds given to the program to end after the quit request *)
$stderrLines = 20;      (* last lines of the standard error kept in the Failure *)

GoLinkStop[link : GoLinkObject[a_]] := Module[
  {proc = a["Process"], prog = FileNameTake[a["Executable"]], running, resp, ending, code, err, info},
  If[! KeyExistsQ[$links, a["Key"]],
   Message[GoLinkStop::notlinked, prog];
   Return[Failure["GoLinkNotActive", <|"MessageTemplate" -> GoLinkStop::notlinked, "MessageParameters" -> {prog}|>]]];
  running = processRunningQ[proc];
  resp = If[running, Quiet[request[link, <|"op" -> "quit"|>, $stopWait]], None];
  info = <|"Program" -> prog, "Transport" -> a["Transport"], "Port" -> a["Port"],
    "StreamsClosed" -> closeStreams[a["Key"]]|>;
  Quiet[Close[a["Socket"]]];
  ending = Which[
    ! running, "Ended",
    waitExit[proc, $stopWait], If[AssociationQ[resp] && TrueQ[resp["ok"]], "Quit", "Ended"],
    True, Quiet[KillProcess[proc]]; "Killed"];
  code = exitCode[proc];
  err = If[ending === "Killed", {}, stderrLines[proc]];
  info = Join[info, <|"Ending" -> ending, "ExitCode" -> code, "SymbolsRemoved" -> removeSymbols[a]|>];
  KeyDropFrom[$links, a["Key"]];
  KeyDropFrom[$nextId, a["Key"]];
  KeyDropFrom[$buffer, a["Key"]];
  KeyDropFrom[$fastWrite, a["Key"]];
  KeyDropFrom[$logs, a["Key"]];
  KeyDropFrom[$printLevel, a["Key"]];
  If[ending === "Quit" && MemberQ[{0, Missing["NotAvailable"]}, code],
   info,
   stopFailure[ending, running, Append[info, "Stderr" -> err]]]
  ];

GoLinkStop[All] := GoLinkStop /@ GoLinks[];

(* the name of the message is kept as a string: GoLinkStop::killed in a
   variable would evaluate to its text, and Message needs the name *)
stopFailure[ending_, running_, info_] := Module[{tag, name},
  {tag, name} = Which[
    ending === "Killed", {"GoLinkKilled", "killed"},
    ! running, {"GoLinkEnded", "ended"},
    ending === "Ended", {"GoLinkNoQuit", "noquit"},
    True, {"GoLinkExitCode", "exitcode"}];
  With[{n = name}, Message[MessageName[GoLinkStop, n], info["Program"], info["ExitCode"]]];
  If[info["Stderr"] =!= {},
   Print[Style["Standard error of " <> info["Program"] <> ", last lines:", Darker[Orange]]];
   Scan[Print[Style[#, Darker[Orange]]] &, info["Stderr"]]];
  Failure[tag, Join[
    <|"MessageTemplate" -> MessageName[GoLinkStop, name], "MessageParameters" -> {info["Program"], info["ExitCode"]}|>, info]]];

processRunningQ[proc_] := Quiet[ProcessStatus[proc]] === "Running";

waitExit[proc_, limit_] := Module[{t0 = AbsoluteTime[]},
  While[processRunningQ[proc] && AbsoluteTime[] - t0 < limit, Pause[0.02]];
  ! processRunningQ[proc]];

exitCode[proc_] := Module[{c = None},
  Do[c = Quiet[ProcessInformation[proc, "ExitCode"]]; If[IntegerQ[c], Break[]]; Pause[0.02], {10}];
  If[IntegerQ[c], c, Missing["NotAvailable"]]];

(* the last lines on the standard error of a program that has ended *)
stderrLines[proc_] := Module[{s = Quiet[ReadString[ProcessConnection[proc, "StandardError"], EndOfBuffer]]},
  If[! StringQ[s], Return[{}]];
  Take[#, -Min[$stderrLines, Length[#]]] &[
   Select[StringTrim[StringSplit[s, "\n"], "\r"], StringTrim[#] =!= "" &]]];

(* closes the streams of the link that are still open; gives how many *)
closeStreams[key_] := Module[{open = Select[Keys[$streams],
     StringStartsQ[#, key <> "/"] && MemberQ[{"Running", "Stopping"}, $streams[#]["Status"]] &]},
  Scan[setStream[#, "Status", "Closed"] &, open];
  If[Select[Keys[$streams], activeQ] === {}, stopPolling[]];
  Length[open]];

(* removes the context of the link's symbols; gives how many symbols *)
removeSymbols[a_] := If[StringQ[a["Context"]],
  With[{n = Length[Names[a["Context"] <> "*"]]},
   $ContextPath = DeleteCases[$ContextPath, a["Context"]];
   Quiet[Remove[Evaluate[a["Context"] <> "*"]]];
   n],
  0];

Format[GoLinkObject[a_Association]] :=
  "GoLinkObject[" <> FileNameTake[a["Executable"]] <> ", " <> a["Transport"] <>
   ", port " <> ToString[a["Port"]] <> "]";

(* GoCompile: Wolfram Language functions translated into Go *)
Get[FileNameJoin[{$packageDirectory, "GoCompile.wl"}]];

End[];
EndPackage[];
