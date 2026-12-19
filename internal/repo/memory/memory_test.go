package memory_test

import (
	"testing"

	"github.com/Wuchinator/Hw-Checking/internal/repo/memory"
	"github.com/Wuchinator/Hw-Checking/internal/repo/repotest"
	"github.com/Wuchinator/Hw-Checking/internal/usecase"
)

func TestContract(t *testing.T) {
	repotest.Run(t, func(*testing.T) usecase.ReportRepo { return memory.New() })
}
