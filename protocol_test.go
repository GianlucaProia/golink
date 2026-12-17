package golink

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestProtocolNamesInPaclet checks that the Wolfram Language side uses the
// same names as protocol.go and serve.go: a name changed on one side only
// would break the link without any compile error.
func TestProtocolNamesInPaclet(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("paclet", "GoLink", "Kernel", "GoLink.wl"))
	if err != nil {
		t.Fatal(err)
	}
	wl := string(src)
	// every name that GoLink.wl sends or reads, quoted as in the source
	names := []string{
		keyOp, keyID, keyFunction, keyArgs, keyTarget, keyBuffer,
		keyOK, keyResult, keyError, keyProgress, keyItems, keyLost, keyStatus,
		opCall, opCancel, opStream, opDrain, opList, opQuit,
		string(statusRunning),
		descName, descArguments, descResults, descCancellable, descStream,
		descArgumentNames, descDescription,
		flagTransport, flagLog, flagLogLevel,
		keyLog, keyLogLost, keyLevel, opLog, opLogLevel, keyStack,
		recTime, recLevel, recMessage,
		levelOutput, levelStderr, levelWarn, levelError,
		keyElapsed, opStatus,
	}
	for _, n := range names {
		if !strings.Contains(wl, strconv.Quote(n)) {
			t.Errorf("GoLink.wl does not contain %q", n)
		}
	}
	// the announcement read by GoLinkStart
	if prefix := strings.Fields(readyLine); !strings.Contains(wl, strconv.Quote(prefix[0]+" "+prefix[1])) {
		t.Errorf("GoLink.wl does not read the line %q", readyLine)
	}
}
