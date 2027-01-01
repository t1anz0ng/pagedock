package library

import "slices"

// MergeNeeds combines two lists into a new one.
func MergeNeeds(a, b []Need) []Need {
	out := []Need{}
	for _, n := range slices.Concat(a, b) {
		i := slices.IndexFunc(out, func(o Need) bool { return o.Kind == n.Kind })
		if i < 0 {
			i = len(out)
			out = append(out, Need{Kind: n.Kind, Hosts: []string{}})
		}
		for _, h := range n.Hosts {
			if !slices.Contains(out[i].Hosts, h) {
				out[i].Hosts = append(out[i].Hosts, h)
			}
		}
		slices.Sort(out[i].Hosts)
	}
	return out
}
