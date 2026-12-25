package web

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reasol-edu/edu-chess/internal/match"
)

// 200 partidas a la vez: 400 personas conectadas en directo y jugando sin pararse a pensar
func TestLoad(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	_, enter := start(t)
	const pairs = 200
	var people [pairs][2]*browser
	for i := range people {
		people[i] = [2]*browser{enter("Ana"), enter("Luis")}
	}
	var mu sync.Mutex
	var took []time.Duration
	var wg sync.WaitGroup
	for i, two := range people {
		time.Sleep(2 * time.Millisecond) // macOS solo deja 128 conexiones a medio abrir
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := two[0].want(201, "POST", "games", `{"color":1,"minutes":15}`)["id"].(string)
			a, stopA := events[match.View](two[0], "games/"+id+"/events")
			defer stopA()
			two[1].want(200, "POST", "games/"+id+"/join", "")
			b, stopB := events[match.View](two[1], "games/"+id+"/events")
			defer stopB()
			see := [2]func(func(match.View) bool) match.View{a, b}
			v := a(func(v match.View) bool { return v.Legal != "" })
			for n, u := range strings.Fields("e2e4 e7e5 g1f3 b8c6 f1b5 a7a6 b5a4 g8f6 e1g1 f8e7") {
				o, _ := json.Marshal(match.Order{Do: "move", V: v.V, Move: u})
				t0 := time.Now()
				if d := two[n%2].want(200, "POST", "games/"+id+"/cmd", string(o)); d["r"] != "ok" {
					t.Error(i, u, d)
					return
				}
				v = see[1-n%2](func(v match.View) bool { return v.N == n+1 }) // hasta que lo ve el rival
				d := time.Since(t0)
				mu.Lock()
				took = append(took, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(took) != pairs*10 {
		t.Fatal(len(took), "jugadas")
	}
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	fmt.Printf("%d jugadas en %d partidas: mediana %v, 99%% %v, peor %v\n", len(took), pairs, took[len(took)/2], took[len(took)*99/100], took[len(took)-1])
}
