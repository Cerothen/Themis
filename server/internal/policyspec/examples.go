package policyspec

// Examples is what a new server can start with beside the starter templates
// (shared/policy/examples.yaml).
type Examples struct {
	Child struct {
		Name         string   `yaml:"name"`
		Grade        string   `yaml:"grade"`
		AvatarSymbol string   `yaml:"avatarSymbol"`
		Color        string   `yaml:"color"`
		Policies     []string `yaml:"policies"` // template ids, the first on top
		FreeTime     []string `yaml:"freeTime"` // keys of games
	} `yaml:"child"`
	Device struct {
		Name           string   `yaml:"name"`
		OS             string   `yaml:"os"`
		Manufacturer   string   `yaml:"manufacturer"`
		Model          string   `yaml:"model"`
		OSVersion      string   `yaml:"osVersion"`
		SDK            int      `yaml:"sdk"`
		Tier           string   `yaml:"tier"`
		SoftwareGroups []string `yaml:"softwareGroups"` // names from the templates
	} `yaml:"device"`
	Chores []struct {
		Name          string `yaml:"name"`
		RewardSeconds int    `yaml:"rewardSeconds"`
		Days          int    `yaml:"days"`
		Kind          string `yaml:"kind"`
	} `yaml:"chores"`
}

// LoadExamples reads the examples.
func LoadExamples() (Examples, error) {
	var e Examples
	return e, decode("examples.yaml", &e)
}
