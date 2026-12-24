package player

// StateHandle 当前状态
var StateHandle = command{
	cnOnly: globalNotAdapted,
	run:    page{template: "State.tmpl", scale: 1}.show(loadState),
}.handle

func loadState(q *query) (any, error) {
	data, err := q.loadPlayer()
	if err != nil {
		return nil, err
	}
	state, err := q.Skland.Statistic(q.UID)
	if err != nil {
		return nil, err
	}
	state.Avatar = data.Status.Secretary.SkinID
	return state, nil
}
