(* Genera wxf/testdata/wxf_golden.json: espressioni serializzate dal Wolfram Language,
   usate dai test Go come riferimento byte per byte. *)
cases = {
   "int_0" -> 0, "int_127" -> 127, "int_128" -> 128, "int_m128" -> -128, "int_m129" -> -129,
   "int_32767" -> 32767, "int_32768" -> 32768, "int_2p31m1" -> 2^31 - 1, "int_2p31" -> 2^31,
   "int_m2p31m1" -> -2^31 - 1, "int_2p62" -> 2^62, "int_2p63m1" -> 2^63 - 1, "int_2p63" -> 2^63,
   "int_m2p63" -> -2^63, "big_1e30" -> 10^30, "big_m1e30" -> -10^30,
   "real_0" -> 0., "real_1p5" -> 1.5, "real_pi" -> N[Pi], "real_big" -> 1.*^300, "real_small" -> 1.*^-300,
   "real_neg" -> -2.75, "bigreal_pi30" -> N[Pi, 30], "bigreal_2p5" -> 2.5`20,
   "str_empty" -> "", "str_hello" -> "hello!", "str_unicode" -> "ciao \[EGrave] \[Euro]",
   "str_long" -> StringRepeat["abcdefghij", 50],
   "sym_x" -> x, "sym_plot" -> Plot, "sym_true" -> True, "sym_null" -> Null,
   "list_empty" -> {}, "list_unpacked" -> {1, 2, 3}, "list_mixed" -> {1, 2.5, "a", x},
   "list_nested" -> {{1, 2}, {3, {4, "b"}}}, "fun_simple" -> f[x, 1], "fun_head" -> f[g][x],
   "rule_outside" -> {a -> 1, b :> 2}, "rational" -> 1/3, "complex_exact" -> 1 + 2 I,
   "complex_real" -> 1. + 2. I, "bytes" -> ByteArray[{0, 42, 192, 255}],
   "assoc_simple" -> <|"a" -> 1, "b" -> 2.5|>, "assoc_mixed" -> <|1 -> 2, "a" :> "b"|>,
   "assoc_nested" -> <|"p" -> <|"x" -> 1., "y" -> 2.|>, "l" -> {1, 2}|>, "assoc_empty" -> <||>,
   "packed_int8" -> Range[10], "packed_int16" -> Range[1000, 1010], "packed_int32" -> Range[10^6, 10^6 + 5],
   "packed_int64" -> Range[10^12, 10^12 + 3], "packed_neg" -> Developer`ToPackedArray[{-1, 0, 1}],
   "packed_real" -> N[Range[5]], "packed_matrix" -> N[{{1, 2, 3}, {4, 5, 6}}],
   "packed_complex" -> N[{1 + I, 2 - I}], "packed_rank3" -> N[Array[Plus, {2, 2, 2}]],
   "numeric_u8" -> NumericArray[{1, 2, 255}, "UnsignedInteger8"],
   "numeric_r32" -> NumericArray[{1.5, -2.5}, "Real32"],
   "numeric_i16_matrix" -> NumericArray[{{1, -2}, {3, -4}}, "Integer16"]
   };

(* base64: BaseEncode esiste solo dalla 12.1; nella 12.0 si ricava da InputForm *)
b64[ba_ByteArray] := If[Names["System`BaseEncode"] =!= {},
   Symbol["BaseEncode"][ba],
   First@StringCases[ToString[ba, InputForm], "ByteArray[\"" ~~ s___ ~~ "\"]" :> s]];

record[name_ -> expr_] := <|"name" -> name, "inputform" -> ToString[expr, InputForm],
   "wxf" -> b64[BinarySerialize[expr]]|>;

compressed = <|"name" -> "compressed_range", "inputform" -> "Range[1000]",
   "wxf" -> b64[BinarySerialize[Range[1000], PerformanceGoal -> "Size"]]|>;

out = Export[FileNameJoin[{$HomeDirectory, "wxf_golden.json"}],
   <|"version" -> $Version, "cases" -> Append[record /@ cases, compressed]|>, "JSON"];
Print["File scritto in: ", out]
