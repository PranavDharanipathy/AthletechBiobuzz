package scorers

import (
	"fmt"
	"sort"
	"strings"
)

type Metric struct {
	Name string `json:"name"`
	Unit string `json:"unit,omitempty"`
	//-1 lower is better, 1 higher, 0 only shown
	Better int `json:"better"`
	//a guard may not get worse than Slack in any world, whatever the cost says
	Guard bool    `json:"guard,omitempty"`
	Slack float64 `json:"slack,omitempty"`
}

type Result struct {
	//lower is better
	Cost    float64
	Metrics map[string]float64
}

type Info struct {
	Name    string   `json:"name"`
	Help    string   `json:"help"`
	Worlds  []string `json:"worlds"`
	Metrics []Metric `json:"metrics"`
	//constants the code under test reads in this sim
	Knobs []string `json:"knobs,omitempty"`
	//constants the sim or the judge reads: moving them moves the ruler
	Judge []string `json:"judge,omitempty"`
	//Go types whose files are that world and judge, searched for more of them
	Sim []string `json:"sim,omitempty"`
}

type Scorer struct {
	Info
	//one world, one seed. Everything random comes from the seed
	Run func(world string, seed int64) (Result, error)
}

var all = map[string]Scorer{}

func Register(s Scorer) {
	if s.Name == "" || s.Run == nil || len(s.Worlds) == 0 {
		panic("scorer without a name, worlds or Run")
	}
	for _, w := range s.Worlds {
		if strings.Contains(w, ",") {
			panic("--worlds can't name " + w)
		}
	}
	if _, dup := all[s.Name]; dup {
		panic("two scorers named " + s.Name)
	}
	all[s.Name] = s
}

func Get(name string) (Scorer, error) {
	s, ok := all[name]
	if !ok {
		return s, fmt.Errorf("no scorer %q (there are: %s)", name, strings.Join(Names(), ", "))
	}
	return s, nil
}

func Names() []string {
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func Infos() []Info {
	var infos []Info
	for _, n := range Names() {
		infos = append(infos, all[n].Info)
	}
	return infos
}
