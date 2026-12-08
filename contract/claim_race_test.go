package contract

import (
	"strings"
	"sync"
	"testing"
)

func TestTwoAgentsClaimOneTask(t *testing.T) {
	first := connectMCP(t, token(t, "agent"), modern)
	second := connectMCP(t, token(t, "agent-b"), legacy)
	args := map[string]any{"project_id": "orders", "task_id": "contract-claim-race"}
	first.must("create_task", map[string]any{
		"project_id": "orders", "task_id": args["task_id"],
		"label": "Concurrent claim", "anchors": []any{"payment"},
	})

	type result struct {
		task map[string]any
		text string
		ok   bool
	}
	var ready, finished sync.WaitGroup
	ready.Add(2)
	finished.Add(2)
	start := make(chan struct{})
	var results [2]result
	for i, agent := range []*mcp{first, second} {
		go func() {
			defer finished.Done()
			ready.Done()
			<-start
			results[i].task, results[i].text, results[i].ok = agent.call("claim_task", args)
		}()
	}
	ready.Wait()
	close(start)
	finished.Wait()
	if results[0].ok == results[1].ok {
		t.Fatalf("expected one successful claim and one conflict: %+v", results)
	}
	winner, loser := results[0], results[1]
	if loser.ok {
		winner, loser = loser, winner
	}
	owner, _ := winner.task["owner"].(string)
	if owner == "" || winner.task["status"] != "in_progress" || !strings.Contains(loser.text, owner) {
		t.Fatalf("the losing agent should learn who holds the task: winner=%+v conflict=%s", winner.task, loser.text)
	}
	task := obj(first.must("get_task", args)["task"])
	if task["owner"] != owner || task["status"] != "in_progress" {
		t.Fatalf("the persisted assignment should match the winner: %v", task)
	}
}
