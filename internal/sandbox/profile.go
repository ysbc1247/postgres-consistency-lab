package sandbox

type Profile struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	Tenants           int64  `json:"tenants"`
	Users             int64  `json:"users"`
	Products          int64  `json:"products"`
	Orders            int64  `json:"orders"`
	HistoryRows       int64  `json:"historyRows"`
	MaxWorkers        int    `json:"maxWorkers"`
	MaxActors         int    `json:"maxActors"`
	MaxDurationSecond int    `json:"maxDurationSeconds"`
}

var profiles = []Profile{
	{
		Name:              "smoke",
		Description:       "Fast deterministic profile for correctness tests and schema exploration.",
		Tenants:           5,
		Users:             1_000,
		Products:          2_000,
		Orders:            10_000,
		HistoryRows:       100_000,
		MaxWorkers:        4,
		MaxActors:         8,
		MaxDurationSecond: 60,
	},
	{
		Name:              "local",
		Description:       "Local-safe profile for meaningful query plans, index tests, and workload pressure.",
		Tenants:           25,
		Users:             100_000,
		Products:          100_000,
		Orders:            1_000_000,
		HistoryRows:       5_000_000,
		MaxWorkers:        32,
		MaxActors:         64,
		MaxDurationSecond: 900,
	},
}

func Profiles() []Profile {
	return append([]Profile(nil), profiles...)
}

func LookupProfile(name string) (Profile, bool) {
	for _, profile := range profiles {
		if profile.Name == name {
			return profile, true
		}
	}
	return Profile{}, false
}

func (profile Profile) ExpectedRows() int64 {
	return profile.Tenants +
		profile.Users +
		profile.Products +
		profile.Products +
		profile.Orders +
		profile.Orders*2 +
		profile.Orders*4/5 +
		profile.Orders/10 +
		profile.HistoryRows/100 +
		profile.HistoryRows/2 +
		profile.HistoryRows
}
