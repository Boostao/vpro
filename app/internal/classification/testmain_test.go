package classification

import (
	"os"
	"testing"

	"github.com/boostao/vpro/app/internal/vprocore/vprotest"
)

func TestMain(m *testing.M) {
	vprotest.CapDefaultSQLiteParallelism(6)
	os.Exit(m.Run())
}
