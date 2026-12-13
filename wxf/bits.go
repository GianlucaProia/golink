package wxf

// WXF stores signed integers as their two's complement bit patterns, little
// endian. These functions convert between the two forms. They never lose
// information: decoding reinterprets the bits, and the encoder calls the
// narrowing ones only after intType has checked that the value fits.
// Static analysers such as gosec (rule G115) cannot see either fact, so the
// conversions are kept here, each with its justification.

func fromInt8(b byte) int64    { return int64(int8(b)) }   // #nosec G115 -- two's complement bit pattern
func fromInt16(u uint16) int64 { return int64(int16(u)) }  // #nosec G115 -- two's complement bit pattern
func fromInt32(u uint32) int64 { return int64(int32(u)) }  // #nosec G115 -- two's complement bit pattern
func fromInt64(u uint64) int64 { return int64(u) }         // #nosec G115 -- two's complement bit pattern
func toInt8(v int64) byte      { return byte(int8(v)) }    // #nosec G115 -- v fits in int8: checked by intType
func toInt16(v int64) uint16   { return uint16(int16(v)) } // #nosec G115 -- v fits in int16: checked by intType
func toInt32(v int64) uint32   { return uint32(int32(v)) } // #nosec G115 -- v fits in int32: checked by intType
func toInt64(v int64) uint64   { return uint64(v) }        // #nosec G115 -- two's complement bit pattern
