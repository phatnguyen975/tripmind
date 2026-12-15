package evaluation

// Reviewing makes the planner confirm the revision that reviewed returns.
func Reviewing(p Planner, reviewed func(current int64) int64) Planner {
	p.reviewed = reviewed
	return p
}
