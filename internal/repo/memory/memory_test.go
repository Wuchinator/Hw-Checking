package memory_test

import (
	"testing"

	"github.com/hardcheck-dev/hardcheck/internal/repo/memory"
	"github.com/hardcheck-dev/hardcheck/internal/repo/repotest"
	"github.com/hardcheck-dev/hardcheck/internal/usecase"
)

func TestContract(t *testing.T) {
	repotest.Run(t, func(*testing.T) usecase.ReportRepo { return memory.New() })
}
