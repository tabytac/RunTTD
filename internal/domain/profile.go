package domain

type Profile struct {
	Name                  string `json:"name"`
	Version               string `json:"version"`
	SavePath              string `json:"savePath"`
	ConfigFilePath        string `json:"configFilePath"`
	NoConfigSave          bool   `json:"noConfigSave"`
	ServerIpPort          string `json:"serverIpPort"`
	ServerPassword        string `json:"serverPassword"`
	ServerCompanyNumber   string `json:"serverCompanyNumber"`
	ServerCompanyPassword string `json:"serverCompanyPassword"`
	LaunchMode            string `json:"launchMode"` // "", "file", "folder", "multiplayer"
	AutoLatestFilter      string `json:"autoLatestFilter"`
	SaveSearchSubfolders  bool   `json:"saveSearchSubfolders"` // folder mode also searches subfolders; the false zero value keeps older profiles searching the top level only
	ExtraArgs             string `json:"extraArgs"`
	Client                string `json:"client"`               // "jgrpp", "vanilla", "vanilla-nightly", "custom"; empty resolves via app.EffectiveClient
	CustomExecutablePath  string `json:"customExecutablePath"` // folder holding the openttd binary; used only by the custom client
	NewGRFScanMode        string `json:"newgrfScanMode"`       // "" | "Q" | "QQ"
	ExtraArgsDisabled     bool   `json:"extraArgsDisabled"`    // true skips ExtraArgs at launch but keeps the text; the false zero value keeps older profiles applying them
}
