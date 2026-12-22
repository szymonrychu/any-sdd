package notify

import (
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestFitSkipsAnItemThatDoesNotFitAndKeepsTheRest(t *testing.T) {
	got := fit("t", "things", []string{"aa", strings.Repeat("b", 50), "cc"}, 20, false)
	if !strings.Contains(got, "aa") || !strings.Contains(got, "cc") || strings.Contains(got, "bbb") || !strings.Contains(got, "1 earlier or further things") {
		t.Fatalf("fit = %q", got)
	}
}

func TestAnAnswerOfEscapedCharactersStillFitsItsBlock(t *testing.T) {
	huge := strings.Repeat(`"&'<`, 2000)
	wc := sdd.WakeContext{
		Answered: []sdd.WakeDecision{{ID: 1 << 40, Task: "T-9999999", Question: huge, Answer: huge}},
		Open:     []sdd.WakeTask{{Ref: "T-9999999", Title: huge, Status: sdd.TaskInProgress}},
	}
	answered, open := contextBlocks(wc)
	for name, block := range map[string]string{"answered": answered, "open-tasks": open} {
		if !strings.Contains(block, "<"+name+">\n<") || strings.Contains(block, "not shown") || len(block) > maxContext/2 {
			t.Errorf("%s block is hidden or too long (%d bytes): %.200s", name, len(block), block)
		}
	}
}
