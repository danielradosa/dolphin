package addr

const (
	EmptyPage = "about:blank"

	OwnPrefix     = "dolphin:"
	BlankPath     = "blank"
	SettingsPath  = "settings"
	HistoryPath   = "history"
	DownloadsPath = "downloads"
	NoSearchPath  = "no-search"
	NoPagePath    = "no-page"
	BadPath       = "bad-address"
	SettingPath   = "set"

	BlankName     = OwnPrefix + BlankPath
	SettingsName  = OwnPrefix + SettingsPath
	HistoryName   = OwnPrefix + HistoryPath
	DownloadsName = OwnPrefix + DownloadsPath
)

var (
	OwnPaths  = []string{BlankPath, SettingsPath, HistoryPath, DownloadsPath, NoSearchPath, NoPagePath, BadPath}
	OpenPages = []string{BlankName, SettingsName, HistoryName, DownloadsName}
)
